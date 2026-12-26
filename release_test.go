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
		"-ldflags", "-X "+module+"/internal/program.stamped="+version, "-o", bin, ".")
	build.Env = append(os.Environ(), "CGO_ENABLED=0", "GOFLAGS=-mod=readonly", "GOWORK=off")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	// The check reads the list from the directory that it runs in, so a directory with a shorter list can replace the source.
	const list = "scripts/release-modules.txt"
	has, err := os.ReadFile(list)
	if err != nil {
		t.Fatal(err)
	}
	short := t.TempDir()
	os.Mkdir(filepath.Join(short, "scripts"), 0o700)
	os.WriteFile(filepath.Join(short, list), []byte(strings.Replace(string(has), "github.com/spf13/cobra\n", "", 1)), 0o600)
	script, err := filepath.Abs("scripts/check-release-binary.sh")
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct{ name, dir, version, says string }{
		{"as it is", ".", version, ""},
		{"another version", ".", "v0.0.0-3c2b1a0", "does not hold the version"},
		{"a module that is not listed", short, version, "\ngithub.com/spf13/cobra\n"},
	} {
		cmd := exec.CommandContext(t.Context(), script, bin, c.version)
		cmd.Dir = c.dir
		out, err := cmd.CombinedOutput()
		if (err == nil) != (c.says == "") || !strings.Contains(string(out), c.says) {
			t.Errorf("%s: %v\n%s", c.name, err, out)
		}
	}
}
