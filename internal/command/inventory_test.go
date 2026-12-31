// SPDX-License-Identifier: Apache-2.0

package command

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"testing/synctest"
	"time"

	"github.com/sineferro/libhootl/cli/exitcode"
	"github.com/sineferro/libhootl/cli/program"
)

// No test may run the command of New as root: it would list the computer that the tests run on.
func TestInventoryExitCodes(t *testing.T) {
	const serial = "QB7Y2231904"
	bin, broken, out := t.TempDir(), t.TempDir(), t.TempDir()
	for _, tool := range []string{"dmidecode", "lspci", "lshw", "find"} {
		os.WriteFile(filepath.Join(bin, tool), []byte("#!/bin/sh\necho Handle "+serial+"\n"), 0o700)
		if tool != "lshw" {
			os.WriteFile(filepath.Join(broken, tool), []byte("#!/bin/sh\necho Handle "+serial+"\necho "+serial+" >&2\n"), 0o700)
		}
	}
	for _, c := range []struct {
		name, tools, args string
		uid               int
		code              exitcode.Code
		stdout, stderr    string
	}{
		{"a user", bin, "--out " + out + "/a", 1000, 2, "", "owlet inventory: it must run as root: "},
		{"no --out", bin, "", 0, 2, "", `required flag(s) "out" not set`},
		{"no such place", bin, "--out " + out + "/no/a", 0, 2, "", out + "/no"},
		{"all", bin, "--out " + out + "/a", 0, 0, out + "/a holds serial numbers", ""},
		{"again", bin, "--out " + out + "/a", 0, 4, "", out + "/a: it is not empty"},
		{"rotated", bin, "--rotate --out " + out + "/a", 0, 0, "--in " + out + "/a ", ""},
		{"some", broken, "--out " + out + "/b", 0, 10, out + "/b holds serial numbers",
			"\nowlet: no lshw.json: lshw is not in " + broken + "\nowlet inventory: incomplete: 2 of 4 "},
		{"nothing", out, "--out " + out + "/c", 0, 11, "", "\nowlet inventory: nothing could be listed"},
	} {
		var stdout, stderr bytes.Buffer
		root := program.New(name, "", "", inventoryOf(c.uid, []string{c.tools}))
		code := program.Run(t.Context(), root, append([]string{"inventory"}, strings.Fields(c.args)...), &stdout, &stderr)
		lines := strings.Count(stdout.String(), "\n")
		if code != c.code || !strings.Contains(stdout.String(), c.stdout) || !strings.Contains(stderr.String(), c.stderr) ||
			(c.stdout == "") != (lines == 0) || lines > 1 || (c.stderr == "") != (stderr.Len() == 0) {
			t.Errorf("%s: %d\n%s%s", c.name, code, &stdout, &stderr)
		}
		if strings.Contains(stdout.String()+stderr.String(), serial) {
			t.Errorf("%s: it prints what a tool printed", c.name)
		}
	}
	if _, err := os.Stat(out + "/a.previous"); err != nil {
		t.Error(err)
	}
}

func TestInventoryWhileAnotherRuns(t *testing.T) {
	bin, out := t.TempDir(), t.TempDir()
	at, err := os.Open(out)
	if err != nil {
		t.Fatal(err)
	}
	defer at.Close()
	if err := syscall.Flock(int(at.Fd()), syscall.LOCK_EX); err != nil {
		t.Fatal(err)
	}
	var said bytes.Buffer
	root := program.New(name, "", "", inventoryOf(0, []string{bin}))
	if code := program.Run(t.Context(), root, []string{"inventory", "--out", out + "/a"}, &said, &said); code != 4 ||
		said.String() != "owlet inventory: "+out+": another inventory is being taken there\n" {
		t.Errorf("%d: %s", code, &said)
	}
}

func TestInventoryStopped(t *testing.T) {
	bin, out := t.TempDir(), t.TempDir()
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	var said bytes.Buffer
	root := program.New(name, "", "", inventoryOf(0, []string{bin}))
	if code := program.Run(ctx, root, []string{"inventory", "--out", out + "/a"}, &said, &said); code != 11 ||
		said.String() != "owlet inventory: stopped by a signal\n" {
		t.Errorf("%d: %s", code, &said)
	}
}

func TestTheTimeOfATool(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		began := time.Now()
		ctx, cancel := toolLimit(t.Context())
		defer cancel()
		<-ctx.Done()
		if took := time.Since(began); took != 5*time.Minute || !errors.Is(ctx.Err(), context.DeadlineExceeded) {
			t.Error(took, ctx.Err())
		}
	})
}
