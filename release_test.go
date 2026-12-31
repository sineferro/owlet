// SPDX-License-Identifier: Apache-2.0

package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// A program that is built like a release passes the release check, and the check catches the mistakes that it is there for.
func TestReleaseBinary(t *testing.T) {
	const version = "v0.0.0-0a1b2c3"
	bin := filepath.Join(t.TempDir(), "owlet")
	build := exec.CommandContext(t.Context(), "go", "build", "-trimpath",
		"-ldflags", "-X main.stamped="+version, "-o", bin, ".")
	build.Env = append(os.Environ(), "CGO_ENABLED=0", "GOFLAGS=-mod=readonly", "GOWORK=off")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	const list = "scripts/release-modules.txt"
	has, err := os.ReadFile(list)
	if err != nil {
		t.Fatal(err)
	}
	other := func(name, text string) string {
		file := filepath.Join(t.TempDir(), name)
		if err := os.WriteFile(file, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
		return file
	}
	short := other("short", strings.Replace(string(has), "github.com/spf13/cobra\n", "", 1))
	long := other("long", string(has)+"example.org/gone\n")
	for _, c := range []struct{ name, list, version, says string }{
		{"as it is", list, version, ""},
		{"another version", list, "v0.0.0-3c2b1a0", "does not hold the version"},
		{"a module that is not listed", short, version, "links github.com/spf13/cobra, which " + short + " does not list"},
		{"a line that is stale", long, version, long + " lists example.org/gone, which " + bin + " does not link"},
	} {
		out, err := exec.CommandContext(t.Context(), "go", "tool", "release", "check", "--modules", c.list, bin, c.version).
			CombinedOutput()
		if (err == nil) != (c.says == "") || !strings.Contains(string(out), c.says) {
			t.Errorf("%s: %v\n%s", c.name, err, out)
		}
	}
}
