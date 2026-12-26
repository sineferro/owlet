// SPDX-License-Identifier: Apache-2.0

package state

import (
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/fsnotify/fsnotify"
)

// watch watches a file. It returns the machines in it, and how the watch ended.
func watch(t *testing.T, path string) (machines chan string, ended chan error, stop func()) {
	ctx, cancel := context.WithCancel(t.Context())
	machines, ended = make(chan string), make(chan error, 1)
	go func() {
		ended <- Watch(ctx, path, func(m Machine) error {
			b, err := json.Marshal(m)
			select {
			case machines <- string(b):
			case <-ctx.Done():
			}
			return err
		})
	}()
	return machines, ended, cancel
}

// next returns the next machine. The test fails if the watch ends first.
func next(t *testing.T, machines <-chan string, ended <-chan error) string {
	t.Helper()
	select {
	case m := <-machines:
		return m
	case err := <-ended:
		t.Fatal("it ended early:", err)
		return ""
	}
}

func TestWatch(t *testing.T) {
	t.Run("by a whole path", func(t *testing.T) { testWatch(t, filepath.Join(t.TempDir(), "state.json")) })
	t.Run("by a name alone", func(t *testing.T) {
		t.Chdir(t.TempDir())
		testWatch(t, "state.json")
	})
}

func testWatch(t *testing.T, path string) {
	Replace(path, []byte(`{"a":"1","f:a.absent":null}`))
	machines, ended, stop := watch(t, path)
	if got := next(t, machines, ended); got != `{"a":"1"}` {
		t.Error("at the start", got)
	}
	Replace(filepath.Join(filepath.Dir(path), "another"), []byte("not ours"))
	(Machine{"a": "2"}).Write(path)
	if got := next(t, machines, ended); got != `{"a":"2"}` {
		t.Error("at a change", got)
	}
	os.Remove(path)
	(Machine{"a": "3"}).Write(path)
	if got := next(t, machines, ended); got != `{"a":"3"}` {
		t.Error("once it is back", got)
	}
	stop()
	if err := <-ended; err != nil {
		t.Error("it was told to stop, and says", err)
	}
}

func TestWatchEnds(t *testing.T) {
	for _, c := range []struct{ name, text string }{
		{"no JSON", `{"a":`},
		{"null", `null`},
		{"a value that is no text", `{"a":1}`},
	} {
		t.Run(c.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "state.json")
			os.WriteFile(path, []byte(c.text), 0o600)
			err := Watch(t.Context(), path, func(Machine) error { return errors.New("it gave a machine") })
			if !errors.Is(err, ErrFile) {
				t.Error(err)
			}
		})
	}
	t.Run("no directory", func(t *testing.T) {
		if err := Watch(t.Context(), filepath.Join(t.TempDir(), "no", "state.json"), nil); !errors.Is(err, fs.ErrNotExist) {
			t.Error(err)
		}
	})
	for name, away := range map[string]func(dir string) error{
		"the directory goes":            os.RemoveAll,
		"the directory gets a new name": func(dir string) error { return os.Rename(dir, dir+"-old") },
	} {
		t.Run(name, func(t *testing.T) {
			dir := filepath.Join(t.TempDir(), "run")
			os.Mkdir(dir, 0o700)
			path := filepath.Join(dir, "state.json")
			(Machine{}).Write(path)
			machines, ended, _ := watch(t, path)
			next(t, machines, ended)
			if err := away(dir); err != nil {
				t.Fatal(err)
			}
			if err := <-ended; !errors.Is(err, errGone) || !errors.Is(err, fs.ErrNotExist) {
				t.Error(err)
			}
		})
	}
	t.Run("told to stop before there is a file", func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		cancel()
		if err := Watch(ctx, filepath.Join(t.TempDir(), "state.json"), nil); err != nil {
			t.Error(err)
		}
	})
	// An error of the callback is not mistaken for a file that does not exist yet.
	t.Run("what is told fails for want of a file", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "state.json")
		(Machine{}).Write(path)
		if err := Watch(t.Context(), path, func(Machine) error { return fs.ErrNotExist }); !errors.Is(err, fs.ErrNotExist) {
			t.Error(err)
		}
	})
}

// If events were lost, one may have been for this file, so it has to be read again. Any other error is returned.
func TestReplacedWhenEventsAreLost(t *testing.T) {
	// For a file in the root directory, fsnotify reports a path with two slashes.
	w := &fsnotify.Watcher{Events: make(chan fsnotify.Event, 1)}
	w.Events <- fsnotify.Event{Name: "//state.json", Op: fsnotify.Create}
	ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
	defer cancel()
	if err := replaced(ctx, w, "/state.json", "/"); err != nil {
		t.Error("at the root:", err)
	}
	broken := errors.New("broken")
	for is, want := range map[error]error{fsnotify.ErrEventOverflow: nil, broken: broken} {
		w := &fsnotify.Watcher{Errors: make(chan error, 1)}
		w.Errors <- is
		if err := replaced(t.Context(), w, "/run/state.json", "/run"); !errors.Is(err, want) {
			t.Errorf("%v: %v", is, err)
		}
	}
}

// A reader that detects changes by time and size notices every new file, whatever the clock says.
func TestReplaceIsLater(t *testing.T) {
	path := filepath.Join(t.TempDir(), "file")
	Replace(path, []byte("1"))
	ahead := time.Date(2200, 1, 1, 0, 0, 0, 0, time.UTC)
	os.Chtimes(path, ahead, ahead)
	if err := Replace(path, []byte("2")); err != nil {
		t.Fatal(err)
	}
	if info, _ := os.Stat(path); !info.ModTime().After(ahead) {
		t.Error(info.ModTime())
	}
	// These writes are faster than the ticks of the kernel's clock.
	path = filepath.Join(t.TempDir(), "file")
	last := time.Time{}
	for range 1000 {
		Replace(path, []byte("3"))
		info, err := os.Stat(path)
		if err != nil || !info.ModTime().After(last) {
			t.Fatalf("a file of %v after one of %v, %v", info.ModTime(), last, err)
		}
		last = info.ModTime()
	}
}
