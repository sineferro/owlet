// SPDX-License-Identifier: Apache-2.0

package inventory

import (
	"context"
	"errors"
	"io"
	"io/fs"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"

	"github.com/sineferro/libhootl/testing/await"
)

// serial is what no message may hold: the stand-ins print it.
const serial = "QB7Y2231904"

// server is a directory with stand-ins for the tools, one for the results, and one for what the stand-ins use.
type server struct{ bin, out, aside string }

// newServer has a stand-in for each tool that prints its own name and the serial number.
func newServer(t *testing.T) server {
	s := server{t.TempDir(), t.TempDir(), t.TempDir()}
	for _, tool := range []string{"dmidecode", "lspci", "lshw", "find"} {
		s.tool(t, tool, "echo "+tool+" "+serial)
	}
	s.tool(t, "dmidecode", "echo Handle "+serial)
	return s
}

func (s server) tool(t *testing.T, name, does string) {
	t.Helper()
	script := "#!/bin/sh\nPATH=/usr/bin:/bin\naside='" + s.aside + "' out='" + s.out + "'\n" + does + "\n"
	if err := os.WriteFile(filepath.Join(s.bin, name), []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
}

// fifo makes a pipe with a name for a stand-in.
func (s server) fifo(t *testing.T, name string) string {
	t.Helper()
	path := filepath.Join(s.aside, name)
	if err := syscall.Mkfifo(path, 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

// ended returns a channel for the end of all processes that have the pipe "alive" open.
func (s server) ended(t *testing.T) <-chan error {
	t.Helper()
	alive, ended := s.fifo(t, "alive"), make(chan error, 1)
	go func() {
		_, err := os.ReadFile(alive)
		ended <- err
	}()
	return ended
}

// settings are for the result "host", with warnings that go to said, and no time limit.
func (s server) settings(said *strings.Builder) Settings {
	return Settings{Dir: filepath.Join(s.out, "host"), Tools: []string{s.bin}, Limit: context.WithCancel,
		Warn: func(what string) { said.WriteString(what + "\n") }}
}

// contents returns the files below a directory with their text, and the directories, which end in a slash.
func contents(t *testing.T, dir string) map[string]string {
	t.Helper()
	all := map[string]string{}
	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil || path == dir {
			return err
		}
		name := strings.TrimPrefix(path, dir+"/")
		if d.IsDir() {
			all[name+"/"] = ""
			return nil
		}
		text, err := os.ReadFile(path)
		all[name] = string(text)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return all
}

func same(t *testing.T, dir string, want map[string]string) {
	t.Helper()
	if got := contents(t, dir); !maps.Equal(got, want) {
		for name, text := range got {
			got[name] = text[:min(len(text), 200)]
		}
		t.Errorf("there is %q, want %q", got, want)
	}
}

// whole is what the stand-ins of newServer give, in a directory.
func whole(dir string) map[string]string {
	return map[string]string{dir + "/": "", dir + "/dmidecode": "Handle " + serial + "\n",
		dir + "/lspci-vvv": "lspci " + serial + "\n",
		dir + "/lshw.json": "lshw " + serial + "\n", dir + "/sys-devices": "find " + serial + "\n"}
}

// The files and the commands are those that roost's guide gives for `roost capture sanitize`.
func TestTheNamesAndCommands(t *testing.T) {
	t.Setenv("CANARY", "of the user")
	t.Setenv("LC_ALL", "de_DE.UTF-8")
	s := newServer(t)
	for _, tool := range []string{"dmidecode", "lspci", "lshw", "find"} {
		s.tool(t, tool, `echo "Handle ${0##*/} $*"; tr '\0' '\n' < /proc/$$/environ | sort; pwd; cat`)
	}
	var said strings.Builder
	if err := Take(t.Context(), s.settings(&said)); err != nil || said.Len() > 0 {
		t.Fatal(err, said.String())
	}
	rest := "\nLC_ALL=C\nPATH=" + s.bin + "\n/\n" // cat ends at once, because there is no input
	same(t, s.out, map[string]string{"host/": "", "host/dmidecode": "Handle dmidecode " + rest,
		"host/lspci-vvv": "Handle lspci -D -nn -vvv" + rest, "host/lshw.json": "Handle lshw -json" + rest,
		"host/sys-devices": "Handle find /sys/devices" + rest})
}

func TestAToolThatFailsDoesNotStopTheOthers(t *testing.T) {
	for _, c := range []struct{ name, does, says string }{
		{"missing", "", "lshw is not in "},
		{"not executable", "", "lshw is not in "},
		{"for another computer", "", "lshw could not be started: exec format error\n"},
		{"failing", "echo " + serial + "; echo " + serial + " >&2; exit 1", "lshw ended with exit status 1"},
		{"killed", "echo " + serial + "; kill -KILL $$", "lshw ended with signal: killed"},
		{"silent", "echo " + serial + " >&2", "lshw listed nothing"},
		{"blank", "echo; echo ' '; echo " + serial + " >&2", "lshw listed nothing"},
		{"endless", "exec yes " + serial, "lshw printed more than 16 MiB"},
	} {
		t.Run(c.name, func(t *testing.T) {
			s := newServer(t)
			s.tool(t, "lshw", c.does)
			lshw := filepath.Join(s.bin, "lshw")
			switch c.name {
			case "missing":
				os.Remove(lshw)
			case "not executable":
				os.Chmod(lshw, 0o600)
			case "for another computer":
				os.WriteFile(lshw, []byte("\x7fELF"), 0o700)
			}
			var said strings.Builder
			if err := Take(t.Context(), s.settings(&said)); !errors.Is(err, ErrSome) || strings.Contains(err.Error(), serial) {
				t.Error(err)
			}
			if !strings.HasPrefix(said.String(), "no lshw.json: "+c.says) || strings.Contains(said.String(), serial) {
				t.Errorf("it said %q", said.String())
			}
			want := whole("host")
			delete(want, "host/lshw.json")
			want["host/missing.txt"] = said.String()
			same(t, s.out, want)
		})
	}
}

// find ends with 1 when something is unplugged while it looks, and what it lists is then still of use.
func TestAListingWithAGapIsKept(t *testing.T) {
	s := newServer(t)
	s.tool(t, "find", "echo find "+serial+"; exit 1")
	var said strings.Builder
	if err := Take(t.Context(), s.settings(&said)); !errors.Is(err, ErrSome) {
		t.Error(err)
	}
	if !strings.HasPrefix(said.String(), "sys-devices may lack something: find ended with exit status 1") {
		t.Errorf("it said %q", said.String())
	}
	want := whole("host")
	want["host/missing.txt"] = said.String()
	same(t, s.out, want)

	s = newServer(t)
	s.tool(t, "find", "echo find "+serial+"; kill -KILL $$")
	if err := Take(t.Context(), s.settings(&said)); !errors.Is(err, ErrSome) {
		t.Error(err)
	}
	if _, there := contents(t, s.out)["host/sys-devices"]; there {
		t.Error("a listing that was cut off is kept")
	}
}

func TestTheSizeLimits(t *testing.T) {
	s := newServer(t)
	print := func(n string) string { return "yes | head -c " + n }
	s.tool(t, "dmidecode", "echo Handle x; "+print("16777207"))
	s.tool(t, "lspci", print("16777217"))
	s.tool(t, "find", print("16777217"))
	var said strings.Builder
	if err := Take(t.Context(), s.settings(&said)); !errors.Is(err, ErrSome) {
		t.Error(err)
	}
	all := contents(t, s.out)
	_, there := all["host/lspci-vvv"]
	if there || len(all["host/dmidecode"]) != 1<<24 || len(all["host/sys-devices"]) != 1<<24+1 {
		t.Errorf("there is %v, and it said %q", slices.Sorted(maps.Keys(all)), said.String())
	}
}

// dmidecode says what it found of the tables before it lists them, and that one is broken only on stderr.
func TestWhatDmidecodeSays(t *testing.T) {
	const head = "echo '# dmidecode 3.6'; echo 'Getting SMBIOS data from sysfs.'; "
	for _, c := range []struct{ name, does, says, file string }{
		{"no table", head + "echo '# No SMBIOS nor DMI entry point found, sorry.'", "no dmidecode: dmidecode listed nothing", ""},
		{"an entry point only", head + "echo 'SMBIOS 3.3 present.'; echo ' Handle " + serial + "' >&2",
			"no dmidecode: dmidecode listed nothing", ""},
		{"a warning", "echo a; echo Handle " + serial + "; echo " + serial + " >&2",
			"dmidecode may lack something: dmidecode wrote on stderr", "a\nHandle " + serial + "\n"},
		{"more warnings than a pipe holds", "yes " + serial + " | head -c 1000000 >&2; echo Handle x",
			"dmidecode may lack something: dmidecode wrote on stderr", "Handle x\n"},
	} {
		t.Run(c.name, func(t *testing.T) {
			s := newServer(t)
			s.tool(t, "dmidecode", c.does)
			var said strings.Builder
			if err := Take(t.Context(), s.settings(&said)); !errors.Is(err, ErrSome) {
				t.Error(err)
			}
			if said.String() != c.says+"\n" {
				t.Errorf("it said %q", said.String())
			}
			want := whole("host")
			want["host/dmidecode"], want["host/missing.txt"] = c.file, said.String()
			if c.file == "" {
				delete(want, "host/dmidecode")
			}
			same(t, s.out, want)
		})
	}
}

// lspci also warns on servers that lack nothing. lshw, as root and without a terminal, has nothing to say there.
func TestWhoseWarningsCount(t *testing.T) {
	s := newServer(t)
	for _, tool := range []string{"lspci", "lshw", "find"} {
		s.tool(t, tool, "echo "+tool+" "+serial+"; echo "+serial+" >&2")
	}
	var said strings.Builder
	if err := Take(t.Context(), s.settings(&said)); !errors.Is(err, ErrSome) {
		t.Error(err)
	}
	if said.String() != "lshw.json may lack something: lshw wrote on stderr\n" {
		t.Errorf("it said %q", said.String())
	}
	want := whole("host")
	want["host/missing.txt"] = said.String()
	same(t, s.out, want)
}

// until is a time limit that is over for the tool that writes to a pipe.
func until(started string) func(context.Context) (context.Context, context.CancelFunc) {
	end := make(chan context.CancelFunc, 1)
	go func() {
		os.ReadFile(started)
		(<-end)()
	}()
	return func(ctx context.Context) (context.Context, context.CancelFunc) {
		ctx, cancel := context.WithCancel(ctx)
		select {
		case <-end:
		default:
		}
		end <- cancel
		return ctx, cancel
	}
}

// A tool that has more to do when its time is up is ended with all that it started.
func TestAToolThatHangs(t *testing.T) {
	for name, hangs := range map[string]string{
		"while it prints":     `echo started > "$aside/started"; read x < "$aside/never"`,
		"after it has closed": `exec >&-; echo started > "$aside/started"; read x < "$aside/never"`,
		"in a child":          `(read x < "$aside/never") & echo started > "$aside/started"; wait`,
	} {
		t.Run(name, func(t *testing.T) {
			s := newServer(t)
			started, ended := s.fifo(t, "started"), s.ended(t)
			s.fifo(t, "never")
			s.tool(t, "lspci", `exec 9> "$aside/alive"; echo `+serial+"; "+hangs)
			var said strings.Builder
			set := s.settings(&said)
			set.Limit = until(started)
			if err := Take(t.Context(), set); !errors.Is(err, ErrSome) {
				t.Error(err)
			}
			if said.String() != "no lspci-vvv: lspci did not end in time\n" {
				t.Errorf("it said %q", said.String())
			}
			if err := await.Within(t, ended, "the end of all that the tool started"); err != nil {
				t.Error(err)
			}
			want := whole("host")
			delete(want, "host/lspci-vvv")
			want["host/missing.txt"] = said.String()
			same(t, s.out, want)
		})
	}
}

// What left the tool's group cannot be ended with it, and may hold its output open for ever.
func TestAChildInASessionOfItsOwn(t *testing.T) {
	for _, c := range []struct{ tool, file, holds string }{
		{"lspci", "lspci-vvv", "2>&-"},
		{"dmidecode", "dmidecode", ">&-"}, // it holds stderr
	} {
		t.Run(c.tool, func(t *testing.T) {
			s := newServer(t)
			started, never := s.fifo(t, "started"), s.fifo(t, "never")
			s.fifo(t, "ended")
			// The child waits until the tool has ended.
			s.tool(t, c.tool, "echo Handle; export aside; "+
				`setsid sh -c 'read x < "$aside/ended"; echo > "$aside/started"; read x < "$aside/never"' `+c.holds+
				` & exec 8> "$aside/ended"`)
			var said strings.Builder
			set := s.settings(&said)
			set.Limit = until(started)
			if err := Take(t.Context(), set); !errors.Is(err, ErrSome) {
				t.Error(err)
			}
			if said.String() != "no "+c.file+": "+c.tool+" did not end in time\n" {
				t.Errorf("it said %q", said.String())
			}
			os.WriteFile(never, nil, 0) // lets the child go
		})
	}
}

// Nothing of a tool runs on once it has ended, or has printed too much.
func TestNothingOfAToolIsLeft(t *testing.T) {
	for _, c := range []struct{ name, does, says string }{
		{"too much, and then it waits", `yes | head -c 16777217; read x < "$aside/never"`,
			"no lspci-vvv: lspci printed more than 16 MiB\n"},
		{"a child of one that succeeds", `(read x < "$aside/never") > /dev/null & echo lspci`, ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			s := newServer(t)
			ended := s.ended(t)
			s.fifo(t, "never")
			s.tool(t, "lspci", `exec 9> "$aside/alive"; `+c.does)
			var said strings.Builder
			if err := Take(t.Context(), s.settings(&said)); errors.Is(err, ErrSome) != (c.says != "") {
				t.Error(err)
			}
			if said.String() != c.says {
				t.Errorf("it said %q", said.String())
			}
			if err := await.Within(t, ended, "the end of all that the tool started"); err != nil {
				t.Error(err)
			}
		})
	}
}

func TestOnlyTheOwnerCanReadIt(t *testing.T) {
	for _, mask := range []int{0, 0o777} {
		s := newServer(t)
		seen := filepath.Join(s.aside, "seen")
		os.WriteFile(seen, nil, 0o600)
		// The last tool looks at what is there while a run is at work.
		s.tool(t, "find", `echo x; stat -c %a "$out"/.host.* "$out"/.host.*/* > "$aside/seen"`)
		os.Remove(filepath.Join(s.bin, "lshw"))
		var said strings.Builder
		before := syscall.Umask(mask)
		err := Take(t.Context(), s.settings(&said))
		syscall.Umask(before)
		if !errors.Is(err, ErrSome) {
			t.Error(err)
		}
		if got, _ := os.ReadFile(seen); string(got) != "700\n600\n600\n600\n" {
			t.Errorf("umask %o: the modes were %q", mask, got)
		}
		err = filepath.WalkDir(filepath.Join(s.out, "host"), func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			info, err := d.Info()
			want := map[bool]fs.FileMode{true: fs.ModeDir | 0o700, false: 0o600}[d.IsDir()]
			if err == nil && info.Mode() != want {
				t.Errorf("umask %o: %s is %v", mask, path, info.Mode())
			}
			return err
		})
		if err != nil {
			t.Error(err)
		}
	}
}

func TestWhatIsThereIsNotWrittenOver(t *testing.T) {
	s := newServer(t)
	s.tool(t, "dmidecode", `echo ran > "$aside/ran"`)
	var said strings.Builder
	set := s.settings(&said)
	os.Mkdir(set.Dir, 0o755)
	os.WriteFile(filepath.Join(set.Dir, "notes"), []byte("mine"), 0o600)
	if err := Take(t.Context(), set); !errors.Is(err, ErrTaken) {
		t.Error(err)
	}
	same(t, s.out, map[string]string{"host/": "", "host/notes": "mine"})
	set.Dir = filepath.Join(set.Dir, "notes")
	if err := Take(t.Context(), set); err == nil {
		t.Error("a file was taken for a directory")
	}
	same(t, s.out, map[string]string{"host/": "", "host/notes": "mine"})
	if len(contents(t, s.aside)) > 0 {
		t.Error("a tool ran")
	}
}

// A result is a directory itself. A link to one would be replaced, or lead to another place.
func TestALinkIsRefused(t *testing.T) {
	for _, name := range []string{"host", "host.previous"} {
		s := newServer(t)
		s.tool(t, "dmidecode", `echo ran > "$aside/ran"`)
		var said strings.Builder
		set := s.settings(&said)
		set.Rotate = true
		os.Mkdir(filepath.Join(s.out, "real"), 0o700)
		os.Symlink("real", filepath.Join(s.out, name))
		_, file := errors.AsType[*fs.PathError](Take(t.Context(), set))
		if !file || len(contents(t, s.aside)) > 0 {
			t.Errorf("%s: it was not refused before the tools ran", name)
		}
		if to, err := os.Readlink(filepath.Join(s.out, name)); to != "real" {
			t.Error(name, err)
		}
	}
}

func TestAnEmptyDirectoryIsFilled(t *testing.T) {
	s := newServer(t)
	var said strings.Builder
	os.Mkdir(filepath.Join(s.out, "host"), 0o755)
	if err := Take(t.Context(), s.settings(&said)); err != nil {
		t.Error(err)
	}
	same(t, s.out, whole("host"))
	if info, err := os.Stat(filepath.Join(s.out, "host")); err != nil || info.Mode().Perm() != 0o700 {
		t.Error(info, err)
	}
}

func TestNothingLeavesNothing(t *testing.T) {
	s := newServer(t)
	for _, tool := range []string{"dmidecode", "lspci", "lshw", "find"} {
		s.tool(t, tool, "exit 1")
	}
	var said strings.Builder
	if err := Take(t.Context(), s.settings(&said)); !errors.Is(err, ErrNothing) {
		t.Error(err)
	}
	if got := strings.Count(said.String(), "\n"); got != 4 {
		t.Errorf("it said %q", said.String())
	}
	same(t, s.out, map[string]string{})
}

func TestRotation(t *testing.T) {
	s := newServer(t)
	var said strings.Builder
	set := s.settings(&said)
	set.Rotate = true
	take := func(serial string) {
		t.Helper()
		s.tool(t, "dmidecode", "echo Handle "+serial)
		if err := Take(t.Context(), set); err != nil {
			t.Fatal(err)
		}
	}
	as := func(dir, serial string) map[string]string {
		all := whole(dir)
		all[dir+"/dmidecode"] = "Handle " + serial + "\n"
		return all
	}
	both := func(newest, before string) map[string]string {
		all := as("host", newest)
		maps.Copy(all, as("host.previous", before))
		return all
	}
	take("first")
	same(t, s.out, as("host", "first"))
	take("second")
	same(t, s.out, both("second", "first"))
	take("third")
	same(t, s.out, both("third", "second"))

	tools := set.Tools
	set.Tools = []string{s.aside}
	if err := Take(t.Context(), set); !errors.Is(err, ErrNothing) {
		t.Error(err)
	}
	same(t, s.out, both("third", "second"))
	set.Tools = tools

	// What no run made is neither moved nor removed.
	for _, dir := range []string{"host", "host.previous"} {
		mine := filepath.Join(s.out, dir, "notes")
		os.WriteFile(mine, []byte("mine"), 0o600)
		if err := Take(t.Context(), set); !errors.Is(err, ErrTaken) {
			t.Error(dir, err)
		}
		want := both("third", "second")
		want[dir+"/notes"] = "mine"
		same(t, s.out, want)
		os.Remove(mine)
	}
	odd := filepath.Join(s.out, "host.previous", "lshw.json")
	os.Remove(odd)
	os.MkdirAll(filepath.Join(odd, "mine"), 0o700)
	if err := Take(t.Context(), set); !errors.Is(err, ErrTaken) {
		t.Error("a directory with the name of a file:", err)
	}
	if _, err := os.Stat(filepath.Join(odd, "mine")); err != nil {
		t.Error(err)
	}
}

func TestRotationKeepsTheLastWholeOne(t *testing.T) {
	s := newServer(t)
	var said strings.Builder
	set := s.settings(&said)
	set.Rotate = true
	for _, c := range []struct{ serial, lshw, latest, previous string }{
		{"1", "exit 1", "1", ""},
		{"2", "exit 1", "2", "1"},
		{"3", "echo lshw", "3", "2"},
		{"4", "exit 1", "4", "3"},
		{"5", "exit 1", "5", "3"},
		{"6", "echo lshw", "6", "3"},
		{"7", "echo lshw", "7", "6"},
	} {
		s.tool(t, "dmidecode", "echo Handle "+c.serial)
		s.tool(t, "lshw", c.lshw)
		if err := Take(t.Context(), set); errors.Is(err, ErrSome) != (c.lshw == "exit 1") {
			t.Error(c.serial, err)
		}
		all := contents(t, s.out)
		latest, previous := all["host/dmidecode"], all["host.previous/dmidecode"]
		if latest != "Handle "+c.latest+"\n" || strings.TrimPrefix(strings.TrimSpace(previous), "Handle ") != c.previous {
			t.Errorf("after %s there are %q and %q", c.serial, latest, previous)
		}
		if left := unfinished(t, s); len(left) > 0 {
			t.Errorf("after %s there is %q", c.serial, left)
		}
	}
}

func TestASignalLeavesNothing(t *testing.T) {
	s := newServer(t)
	started := s.fifo(t, "started")
	s.fifo(t, "never")
	s.tool(t, "find", `echo x; echo started > "$aside/started"; read x < "$aside/never"`)
	ctx, cancel := context.WithCancel(t.Context())
	go func() {
		os.ReadFile(started)
		cancel()
	}()
	var said strings.Builder
	if err := Take(ctx, s.settings(&said)); !errors.Is(err, context.Canceled) || said.Len() > 0 {
		t.Error(err, said.String())
	}
	same(t, s.out, map[string]string{})
}

// child has this test program take an inventory of a server in a process of its own, which can be killed. With small, that one
// can write no file of more than 4 KiB.
const (
	child = "OWLET_TEST_INVENTORY"
	small = "OWLET_TEST_SMALL_FILES"
)

func TestMain(m *testing.M) {
	if at := os.Getenv(child); at != "" {
		if os.Getenv(small) != "" {
			if err := syscall.Setrlimit(syscall.RLIMIT_FSIZE, &syscall.Rlimit{Cur: 4096, Max: 4096}); err != nil {
				panic(err)
			}
		}
		var said strings.Builder
		dirs := strings.Split(at, ":")
		if err := Take(context.Background(), (server{bin: dirs[0], out: dirs[1]}).settings(&said)); err != nil {
			io.WriteString(os.Stderr, err.Error()+"\n")
			os.Exit(1)
		}
		os.Exit(0)
	}
	os.Exit(m.Run())
}

// unfinished returns the directories that runs at work, or killed, have beside the result.
func unfinished(t *testing.T, s server) []string {
	t.Helper()
	all, err := filepath.Glob(filepath.Join(s.out, ".host.unfinished-*"))
	if err != nil {
		t.Fatal(err)
	}
	return all
}

// startChild takes an inventory of a server in another process.
func startChild(t *testing.T, s server, env ...string) (*exec.Cmd, *strings.Builder) {
	t.Helper()
	cmd, said := exec.CommandContext(t.Context(), os.Args[0]), &strings.Builder{}
	cmd.Env = append(append(os.Environ(), child+"="+s.bin+":"+s.out), env...)
	cmd.Stderr = said
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	return cmd, said
}

// A disk that is full fails a write in the same way.
func TestAFileThatCannotBeWritten(t *testing.T) {
	s := newServer(t)
	s.tool(t, "lspci", "yes | head -c 8192")
	cmd, said := startChild(t, s, small+"=1")
	if err := cmd.Wait(); err == nil || !strings.Contains(said.String(), syscall.EFBIG.Error()) {
		t.Error(err, said)
	}
	same(t, s.out, map[string]string{})
}

func TestARunThatIsKilled(t *testing.T) {
	s := newServer(t)
	started, ended := s.fifo(t, "started"), s.ended(t)
	s.fifo(t, "never")
	s.tool(t, "find", `exec 9> "$aside/alive"; echo x; echo started > "$aside/started"; read x < "$aside/never"`)
	cmd, _ := startChild(t, s)
	os.ReadFile(started)
	s.tool(t, "find", "echo find "+serial)

	// Another run leaves alone what one at work has, and what that one is about to write.
	var said strings.Builder
	other := s.settings(&said)
	if err := Take(t.Context(), other); !errors.Is(err, ErrBusy) {
		t.Error(err)
	}
	if left := unfinished(t, s); len(left) != 1 || len(contents(t, s.out)) != 5 {
		t.Errorf("while a run is at work there is %q", left)
	}

	cmd.Process.Kill()
	cmd.Wait()
	if err := await.Within(t, ended, "the end of the tool of a killed run"); err != nil {
		t.Error(err)
	}
	if left := unfinished(t, s); len(left) != 1 || len(contents(t, s.out)) != 5 {
		t.Errorf("a killed run left %q", left)
	}
	if err := Take(t.Context(), other); err != nil {
		t.Error(err)
	}
	same(t, s.out, whole("host"))
}

// Only a directory of a killed run for the same result is removed.
func TestWhatOnlyLooksLikeAKilledRun(t *testing.T) {
	s := newServer(t)
	for _, dir := range []string{".host.unfinished-1", ".other.unfinished-1", ".host"} {
		os.Mkdir(filepath.Join(s.out, dir), 0o700)
	}
	os.WriteFile(filepath.Join(s.out, ".host.unfinished-2"), []byte("a file"), 0o600)
	var said strings.Builder
	if err := Take(t.Context(), s.settings(&said)); err != nil {
		t.Error(err)
	}
	want := whole("host")
	want[".other.unfinished-1/"], want[".host/"], want[".host.unfinished-2"] = "", "", "a file"
	same(t, s.out, want)
}

// What another program puts there while a run is at work is not written over.
func TestAResultThatAppearsMeanwhile(t *testing.T) {
	s := newServer(t)
	s.tool(t, "find", `echo x; mkdir "$out/host"; echo mine > "$out/host/notes"`)
	var said strings.Builder
	if err := Take(t.Context(), s.settings(&said)); !errors.Is(err, ErrTaken) {
		t.Error(err)
	}
	same(t, s.out, map[string]string{"host/": "", "host/notes": "mine\n"})
	// The same at the very last moment.
	if err := place(s.bin, filepath.Join(s.out, "host")); !errors.Is(err, ErrTaken) {
		t.Error(err)
	}
	same(t, s.out, map[string]string{"host/": "", "host/notes": "mine\n"})
}
