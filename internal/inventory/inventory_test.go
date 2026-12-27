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
	return map[string]string{dir + "/": "", dir + "/dmidecode": "dmidecode " + serial + "\n",
		dir + "/lspci-vvv": "lspci " + serial + "\n",
		dir + "/lshw.json": "lshw " + serial + "\n", dir + "/sys-devices": "find " + serial + "\n"}
}

// The files and the commands are those that roost's guide gives for `roost capture sanitize`.
func TestTheNamesAndCommands(t *testing.T) {
	t.Setenv("CANARY", "of the user")
	t.Setenv("LC_ALL", "de_DE.UTF-8")
	s := newServer(t)
	for _, tool := range []string{"dmidecode", "lspci", "lshw", "find"} {
		s.tool(t, tool, `echo "${0##*/} $*"; tr '\0' '\n' < /proc/$$/environ | sort; pwd; cat`)
	}
	var said strings.Builder
	if err := Take(t.Context(), s.settings(&said)); err != nil || said.Len() > 0 {
		t.Fatal(err, said.String())
	}
	rest := "\nLC_ALL=C\nPATH=" + s.bin + "\n/\n" // cat ends at once, because there is no input
	same(t, s.out, map[string]string{"host/": "", "host/dmidecode": "dmidecode " + rest,
		"host/lspci-vvv": "lspci -D -nn -vvv" + rest, "host/lshw.json": "lshw -json" + rest,
		"host/sys-devices": "find /sys/devices" + rest})
}

func TestAToolThatFailsDoesNotStopTheOthers(t *testing.T) {
	for _, c := range []struct{ name, does, says string }{
		{"missing", "", "lshw is not in "},
		{"failing", "echo " + serial + "; echo " + serial + " >&2; exit 1", "lshw ended with exit status 1"},
		{"killed", "echo " + serial + "; kill -KILL $$", "lshw ended with signal: killed"},
		{"silent", "echo " + serial + " >&2", "lshw listed nothing"},
		{"with nothing but comments", "echo '# lshw'; echo '# No table: " + serial + "'; echo", "lshw listed nothing"},
		{"endless", "exec yes " + serial, "lshw printed more than 16 MiB"},
	} {
		t.Run(c.name, func(t *testing.T) {
			s := newServer(t)
			s.tool(t, "lshw", c.does)
			if c.does == "" {
				os.Remove(filepath.Join(s.bin, "lshw"))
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
	s.tool(t, "dmidecode", print("16777216"))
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

// A tool that has more to do when its time is up is ended with all that it started.
func TestAToolThatHangs(t *testing.T) {
	for name, hangs := range map[string]string{
		"while it prints":     `echo started > "$aside/started"; read x < "$aside/never"`,
		"after it has closed": `exec >&-; echo started > "$aside/started"; read x < "$aside/never"`,
		"in a child":          `(read x < "$aside/never") & echo started > "$aside/started"`,
	} {
		t.Run(name, func(t *testing.T) {
			s := newServer(t)
			started, alive := s.fifo(t, "started"), s.fifo(t, "alive")
			s.fifo(t, "never")
			s.tool(t, "lspci", `exec 9> "$aside/alive"; echo `+serial+"; "+hangs)
			gone := make(chan error, 1)
			go func() {
				_, err := os.ReadFile(alive) // ends when no process has it open
				gone <- err
			}()
			var said strings.Builder
			set, end := s.settings(&said), make(chan context.CancelFunc, 1)
			set.Limit = func(ctx context.Context) (context.Context, context.CancelFunc) {
				ctx, cancel := context.WithCancel(ctx)
				select {
				case <-end:
				default:
				}
				end <- cancel
				return ctx, cancel
			}
			go func() {
				os.ReadFile(started)
				(<-end)()
			}()
			if err := Take(t.Context(), set); !errors.Is(err, ErrSome) {
				t.Error(err)
			}
			if said.String() != "no lspci-vvv: lspci did not end in time\n" {
				t.Errorf("it said %q", said.String())
			}
			if err := <-gone; err != nil {
				t.Error(err)
			}
			want := whole("host")
			delete(want, "host/lspci-vvv")
			want["host/missing.txt"] = said.String()
			same(t, s.out, want)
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
		s.tool(t, "dmidecode", "echo "+serial)
		if err := Take(t.Context(), set); err != nil {
			t.Fatal(err)
		}
	}
	as := func(dir, serial string) map[string]string {
		all := whole(dir)
		all[dir+"/dmidecode"] = serial + "\n"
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

// child has this test program take an inventory of a server in a process of its own, which can be killed.
const child = "OWLET_TEST_INVENTORY"

func TestMain(m *testing.M) {
	if at := os.Getenv(child); at != "" {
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

func TestARunThatIsKilled(t *testing.T) {
	s := newServer(t)
	started, never := s.fifo(t, "started"), s.fifo(t, "never")
	s.tool(t, "find", `echo x; echo started > "$aside/started"; read x < "$aside/never"`)
	cmd := exec.CommandContext(t.Context(), os.Args[0])
	cmd.Env = append(os.Environ(), child+"="+s.bin+":"+s.out)
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	os.ReadFile(started)
	s.tool(t, "find", "echo find "+serial)

	// Another run leaves alone what one at work has.
	var said strings.Builder
	other := s.settings(&said)
	if err := Take(t.Context(), other); err != nil {
		t.Error(err)
	}
	if left := unfinished(t, s); len(left) != 1 {
		t.Errorf("while a run is at work there is %q", left)
	}
	os.RemoveAll(other.Dir)

	cmd.Process.Kill()
	cmd.Wait()
	if left := unfinished(t, s); len(left) != 1 || len(contents(t, s.out)) != 5 {
		t.Errorf("a killed run left %q", left)
	}
	if err := Take(t.Context(), other); err != nil {
		t.Error(err)
	}
	same(t, s.out, whole("host"))
	os.WriteFile(never, nil, 0) // lets the stand-in go, which outlived the run
}

// Two runs for one directory: the later one to end does not write over the other's result.
func TestAResultThatAppearsMeanwhile(t *testing.T) {
	s := newServer(t)
	s.tool(t, "find", `echo x; mkdir "$out/host"; echo mine > "$out/host/notes"`)
	var said strings.Builder
	if err := Take(t.Context(), s.settings(&said)); !errors.Is(err, ErrTaken) {
		t.Error(err)
	}
	same(t, s.out, map[string]string{"host/": "", "host/notes": "mine\n"})
}
