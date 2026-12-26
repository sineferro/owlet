// SPDX-License-Identifier: Apache-2.0

package mokka

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/fsnotify/fsnotify"
)

// replaced starts watching a directory. It returns a function that waits for the next file to be replaced there, and returns its
// name and content. The test fails if the code that replaces the files ends early.
func replaced(t *testing.T, dir string, ended <-chan error) func() (string, string) {
	w, err := fsnotify.NewWatcher()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { w.Close() })
	if err := w.Add(dir); err != nil {
		t.Fatal(err)
	}
	return func() (string, string) {
		for {
			select {
			case e := <-w.Events:
				if e.Has(fsnotify.Create) && !strings.HasPrefix(filepath.Base(e.Name), ".") {
					b, _ := os.ReadFile(e.Name)
					return e.Name, string(b)
				}
			case err := <-w.Errors:
				t.Fatal(err)
			case err := <-ended:
				t.Fatal("it ended early:", err)
			}
		}
	}
}

// Only the first state can reveal a mistake in the file, because later a value may just be missing for a while.
func TestKeepSaysTheMistakes(t *testing.T) {
	file, ctx := filepath.Join(t.TempDir(), "state.json"), t.Context()
	if err := machine(t, `{"q:gpu1.power0":null,"q:tray.slot":null}`).Write(file); err != nil {
		t.Fatal(err)
	}
	ctx, stop := context.WithCancel(ctx)
	defer stop()
	var warnings []string
	Keep(ctx, file, load(t), t.TempDir(), func(what string) { warnings = append(warnings, what) },
		func() error { stop(); return nil })
	const want = "the simulator does not send q:gpu1.power0, q:tray.slot: check the spelling in the GPU file"
	if !slices.Equal(warnings, []string{want}) {
		t.Errorf("it says\n%s", strings.Join(warnings, "\n"))
	}
}

func TestKeep(t *testing.T) {
	file, dir := filepath.Join(t.TempDir(), "state.json"), t.TempDir()
	config, overrides := filepath.Join(dir, "config.yaml"), filepath.Join(dir, "overrides.yaml")
	os.WriteFile(config, []byte("of the last boot"), 0o600)
	os.WriteFile(overrides, []byte("of the last boot"), 0o600)
	ended := make(chan error, 1)
	next := replaced(t, dir, ended)
	set := func(changes string) {
		if err := machine(t, changes).Write(file); err != nil {
			t.Fatal(err)
		}
	}
	set(`{}`)
	var warnings []string
	warn := func(what string) { warnings = append(warnings, what) }
	told := 0
	ready := func() error {
		told++
		for _, name := range []string{config, overrides} {
			if b, _ := os.ReadFile(name); string(b) == "of the last boot" {
				t.Error("it is ready without", name)
			}
		}
		return nil
	}
	go func() { ended <- Keep(t.Context(), file, load(t), dir, warn, ready) }()
	if name, text := next(); name != overrides || !strings.Contains(text, `{"temperature_gpu_c":36}`) {
		t.Error(name, text)
	}
	if name, text := next(); name != config || !strings.Contains(text, "EXAMPLE-GPU-0001") {
		t.Error(name, text)
	}
	// Only the last of these changes a file, and only one file. A write because of the fan would show up before it.
	set(`{"q:fan0.speed":"8000"}`)
	set(`{"q:fan0.speed":"8000","q:gpu0.temp0":"50"}`)
	if name, text := next(); name != overrides || !strings.Contains(text, `{"temperature_gpu_c":50}`) {
		t.Error(name, text)
	}
	set(`{"q:gpu0.temp0":"50","q:gpu0.serial":"ANOTHER"}`)
	if name, text := next(); name != config || !strings.Contains(text, "ANOTHER") {
		t.Error(name, text)
	}
	os.Remove(config)
	set(`{"q:gpu0.temp0":"50","q:gpu0.serial":"ANOTHER","q:fan0.speed":"7000"}`)
	if name, text := next(); name != config || !strings.Contains(text, "ANOTHER") {
		t.Error("a file that is gone is not back at a change:", name, text)
	}

	for _, c := range []struct{ temp, shows string }{
		{`-1`, `"thermal":null`}, {`50`, `{"temperature_gpu_c":50}`}, {`-1`, `"thermal":null`}, {`hot`, `"thermal":null`},
	} {
		// The last two show the same temperature, so the power has to change the file.
		set(`{"q:gpu0.serial":"ANOTHER","q:gpu0.temp0":"` + c.temp + `","q:gpu0.power0":"` + strconv.Itoa(len(c.temp)) + `"}`)
		if name, text := next(); name != overrides || !strings.Contains(text, c.shows) {
			t.Error(name, text)
		}
	}

	set(`{"q:gpu0.serial":"ANOTHER","q:gpu0.temp0":"hot","q:gpu0.power0":"9","q:gpu1.uuid":null,"q:gpu1.power0":null}`)
	if name, _ := next(); name != overrides {
		t.Error(name)
	}
	if name, text := next(); name != config || !strings.Contains(text, "ANOTHER") {
		t.Error(name, text)
	}

	before, _ := os.ReadFile(overrides)
	set(`{"q:gpu0.serial":"A-THIRD","q:gpu1.uuid":"none"}`)
	if err := <-ended; err == nil || !strings.Contains(err.Error(), "q:gpu1.uuid") {
		t.Error(err)
	}
	const line = "q:gpu0.temp0 is not a number that NVML can show, so it is reported as unknown"
	const noUUID = "gpu1's UUID is not known, so Mokka makes up a different one for each program"
	if !slices.Equal(warnings, []string{line, line, noUUID}) {
		t.Errorf("a temperature was of no use two times, then a UUID was gone, and it says\n%s", strings.Join(warnings, "\n"))
	}
	if told != 1 {
		t.Errorf("it was ready %d times", told)
	}
	after, _ := os.ReadFile(overrides)
	if c, _ := os.ReadFile(config); string(after) != string(before) || !strings.Contains(string(c), "ANOTHER") {
		t.Errorf("a broken state changed the files:\n%s\n%s", c, after)
	}
}

func TestKeepCannotWrite(t *testing.T) {
	for _, name := range []string{"config.yaml", "overrides.yaml"} {
		file, dir := filepath.Join(t.TempDir(), "state.json"), t.TempDir()
		machine(t, `{}`).Write(file)
		os.MkdirAll(filepath.Join(dir, name, "in the way"), 0o700)
		// It is already told to stop, so that it always ends.
		ctx, cancel := context.WithCancel(t.Context())
		cancel()
		ready := func() error { t.Error("it is ready without", name); return nil }
		if err := Keep(ctx, file, load(t), dir, func(string) {}, ready); err == nil {
			t.Error("it says nothing of", name)
		}
	}
}
