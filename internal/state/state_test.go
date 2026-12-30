// SPDX-License-Identifier: Apache-2.0

package state

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"
	"testing/iotest"

	"github.com/sineferro/libhootl/files/wholefile"
)

// given returns what ReadPort makes of a port: each machine as JSON, and the error at the end.
func given(t *testing.T, port string) (got []string, err error) {
	t.Helper()
	err = ReadPort(strings.NewReader(port), func(m Machine) error {
		b, err := json.Marshal(m)
		got = append(got, string(b))
		return err
	})
	return got, err
}

func TestReadPort(t *testing.T) {
	for _, c := range []struct {
		name, port string
		want       []string
	}{
		{"the state, and what is another", `{"format":1,"all":{"q:card1.temp0":"40.7","card1.power":"on"}}
{"format":1,"set":{"q:card1.temp0":"41.2"}}
{"format":1,"set":{"f:card1.absent":"","q:card1.temp0":null,"never.there":null}}
`, []string{`{"card1.power":"on","q:card1.temp0":"40.7"}`, `{"card1.power":"on","q:card1.temp0":"41.2"}`,
			`{"card1.power":"on","f:card1.absent":""}`}},
		{"a later whole state has nothing of the one before", `{"format":1,"all":{"a":"1","b":"2"}}` + "\n\n" +
			`{"format":1,"all":{"b":"3"}}` + "\n", []string{`{"a":"1","b":"2"}`, `{"b":"3"}`}},
		{"a machine of which nothing is known", `{"format":1,"all":{}}` + "\n", []string{`{}`}},
		{"nothing before the state, but what another reader left", `q:card1.temp0":"41.2"}}
{"format":1,"set":{"a":"1"}}
"}

{"format":1,"all":{"b":"2"}}
`, []string{`{"b":"2"}`}},
		{"members and keys that are not known", `{"format":1,"later":[1]}
{"format":1,"all":{"x:new kind":"y"},"later":{"a":2}}
{"format":1,"later":"z"}
`, []string{`{"x:new kind":"y"}`}},
		{"facts beside the state", `{"format":1,"all":{"a":"1"},"facts":{"card1.pci-address":"0000:41:00.0","b":"2"}}
{"format":1,"set":{"a":"3"}}
{"format":1,"facts":{"b":null}}
{"format":1,"all":{"a":"4"},"facts":{}}
`, []string{`{"a":"1","b":"2","card1.pci-address":"0000:41:00.0"}`, `{"a":"3","b":"2","card1.pci-address":"0000:41:00.0"}`,
			`{"a":"3","card1.pci-address":"0000:41:00.0"}`, `{"a":"4"}`}},
		{"a line that the end cuts short", `{"format":1,"all":{"a":"1"}}` + "\n" + `{"format":1,"set":{"a":"2"}}`,
			[]string{`{"a":"1"}`}},
	} {
		t.Run(c.name, func(t *testing.T) {
			got, err := given(t, c.port)
			if err != nil || !slices.Equal(got, c.want) {
				t.Errorf("%v, got\n%s\nwant\n%s", err, strings.Join(got, "\n"), strings.Join(c.want, "\n"))
			}
		})
	}
}

func TestReadPortRefuses(t *testing.T) {
	const all = `{"format":1,"all":{"a":"1"}}` + "\n"
	for _, c := range []struct {
		name, port string
		want       error
	}{
		{"another format at the start", `{"format":2,"all":["a"]}` + "\n", ErrFormat},
		{"another format later", all + `{"format":2}` + "\n", ErrFormat},
		{"a line that is no JSON", all + "hello\n", ErrPort},
		{"a line without a format", all + `{"set":{"a":"3"}}` + "\n", ErrPort},
		{"a value that is no text", all + `{"format":1,"set":{"a":3}}` + "\n", ErrPort},
		{"a fact that is no text", all + `{"format":1,"facts":{"a":3}}` + "\n", ErrPort},
		{"a line without end", strings.Repeat(" ", maxLine+1), ErrPort},
		{"a format below any other", `{"format":-1,"all":{"a":"1"}}` + "\n", ErrFormat},
		{"a first state without a format", `{"all":{"a":"1"}}` + "\n", ErrPort},
		{"a format that is no number", `{"format":"1","all":{"a":"1"}}` + "\n", ErrPort},
		{"a format that is no number, later", all + `{"format":1.5}` + "\n", ErrPort},
		{"a first state with a value that is no text", `{"format":1,"all":{"a":"1","b":2}}` + "\n", ErrPort},
		{"a later state with a value that is no text", all + `{"format":1,"all":{"b":"1","c":2}}` + "\n", ErrPort},
		{"a state that is larger than its line",
			`{"format":1,"all":{"a":"` + strings.Repeat("\xff", maxLine/2) + `"}}` + "\n", ErrPort},
	} {
		t.Run(c.name, func(t *testing.T) {
			got, err := given(t, c.port)
			if !errors.Is(err, c.want) || len(got) != strings.Count(c.port, all) {
				t.Errorf("%.200q, %v", got, err)
			}
		})
	}
	// An error describes a line in owlet's own words and never quotes it.
	_, err := given(t, all+`{"format":1,"set":{"a secret":3}}`+"\n")
	if want := ErrPort.Error() + ": a line has a value of the wrong type"; err == nil || err.Error() != want {
		t.Errorf("%v, want %s", err, want)
	}
	// Each line is short, but together they keep adding keys. A value that is replaced counts only once.
	long := strings.Repeat("x", maxLine/4)
	set := func(key string) string { return `{"format":1,"set":{"` + key + `":"` + long + `"}}` + "\n" }
	got, err := given(t, all+set("b")+set("c")+set("b")+set("c")+set("d")+set("e")+set("f"))
	if !errors.Is(err, ErrPort) || len(got) != 6 {
		t.Errorf("a state without end: %d of 6, %v", len(got), err)
	}
	keys := func(first string) string { return `{"format":1,"set":{"` + first + long + `":""}}` + "\n" }
	if got, err := given(t, all+keys("b")+keys("c")+keys("d")+keys("e")); !errors.Is(err, ErrPort) || len(got) != 4 {
		t.Errorf("keys without end: %d of 4, %v", len(got), err)
	}
	broken := errors.New("broken")
	if err := ReadPort(iotest.ErrReader(broken), nil); !errors.Is(err, broken) {
		t.Error("a port that cannot be read gives", err)
	}
	full := errors.New("full")
	if err := ReadPort(strings.NewReader(all), func(Machine) error { return full }); !errors.Is(err, full) {
		t.Error(err)
	}
}

func TestWrite(t *testing.T) {
	defer syscall.Umask(syscall.Umask(0o077))
	path := filepath.Join(t.TempDir(), "state.json")
	os.WriteFile(wholefile.Temp(path), []byte("of a writer that was killed"), 0o600)
	if err := (Machine{"a": "1"}).Write(path); err != nil {
		t.Fatal(err)
	}
	before, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer before.Close()
	if err := (Machine{"b": "2"}).Write(path); err != nil {
		t.Fatal(err)
	}
	var old bytes.Buffer
	old.ReadFrom(before)
	now, _ := os.ReadFile(path)
	if old.String() != "{\"a\":\"1\"}\n" || string(now) != "{\"b\":\"2\"}\n" {
		t.Errorf("a reader from before has %q, the file %q", &old, now)
	}
	if info, _ := os.Stat(path); info.Mode() != 0o644 {
		t.Error(info.Mode())
	}
	if all, _ := os.ReadDir(filepath.Dir(path)); len(all) != 1 {
		t.Error("it left", all)
	}
}

// If a file cannot be replaced, the temporary one is removed, so that it does not take up space.
func TestReplaceLeavesNothing(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "state.json")
	os.MkdirAll(filepath.Join(path, "in the way"), 0o700)
	if err := Replace(path, []byte("1")); err == nil {
		t.Error("it took the place of a directory")
	}
	if all, _ := os.ReadDir(dir); len(all) != 1 {
		t.Error("it left", all)
	}
}

// A limit on the size of files fails a write like a full disk does. What was there stays.
func TestReplaceThatIsCutShort(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")
	if err := Replace(path, []byte("1")); err != nil {
		t.Fatal(err)
	}
	var before syscall.Rlimit
	if err := syscall.Getrlimit(syscall.RLIMIT_FSIZE, &before); err != nil {
		t.Fatal(err)
	}
	if err := syscall.Setrlimit(syscall.RLIMIT_FSIZE, &syscall.Rlimit{Cur: 4096, Max: before.Max}); err != nil {
		t.Fatal(err)
	}
	err := Replace(path, make([]byte, 8192))
	if err := syscall.Setrlimit(syscall.RLIMIT_FSIZE, &before); err != nil {
		t.Fatal(err)
	}
	if now, _ := os.ReadFile(path); !errors.Is(err, syscall.EFBIG) || string(now) != "1" {
		t.Errorf("%v, and the file has %d bytes", err, len(now))
	}
}

// Whatever the port sends, there is either an error, or a machine that can be written and is within the size limit.
func FuzzReadPort(f *testing.F) {
	f.Add(`{"format":1,"all":{"a":"1"}}` + "\n" + `{"format":1,"set":{"a":null}}` + "\n")
	f.Add(`{"format":1,"all":{"a":null}}` + "\n" + "a\n" + `{"format":1,"all":{"a":{"b":[1,null]}}}` + "\n")
	f.Add("null\n")
	f.Fuzz(func(t *testing.T, port string) {
		_ = ReadPort(strings.NewReader(port), func(m Machine) error {
			b, err := json.Marshal(m)
			if err != nil || m == nil || m.size() > 3*len(port) { // each byte that is not valid UTF-8 becomes three
				t.Errorf("%q, %v", b, err)
			}
			return nil
		})
	})
}
