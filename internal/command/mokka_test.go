// SPDX-License-Identifier: Apache-2.0

package command

import (
	"bytes"
	"context"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestMokka(t *testing.T) {
	file, dir := filepath.Join(t.TempDir(), "state.json"), t.TempDir()
	os.WriteFile(file, []byte(`{"q:gpu0.uuid":"first"}`), 0o600)
	example, err := os.ReadFile("../mokka/testdata/gpus.yaml")
	if err != nil {
		t.Fatal(err)
	}
	gpus := filepath.Join(t.TempDir(), "gpus.yaml")
	os.WriteFile(gpus, bytes.Replace(example, []byte("\nkeys:\n"), []byte("\nkeys:\n  uuid: \"q:{gpu}.uuid\"\n"), 1), 0o600)
	args := []string{"mokka", "--gpus", gpus, "--state", file, "--dir", dir}
	var says bytes.Buffer
	code := run(t.Context(), args, io.Discard, &says)
	if code != unreadable || !strings.Contains(says.String(), "q:gpu0.uuid") {
		t.Errorf("an identity that no GPU can have: %d, %s", code, &says)
	}
	if all, _ := os.ReadDir(dir); len(all) != 0 {
		t.Error("it left", all)
	}

	os.WriteFile(file, []byte(`{"gpu0.health":"ok"}`), 0o600)
	heard := systemd(t)
	// It is already told to stop, so it ends as soon as it has written the first state.
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	says.Reset()
	got := run(ctx, args, io.Discard, &says)
	if got != 0 || !strings.HasPrefix(says.String(), "owlet: the simulator sends nothing about gpu1: check") ||
		!strings.Contains(says.String(), "\nowlet: gpu0's PCI address is not known") {
		t.Errorf("it gave %d, %s", got, &says)
	}
	if got := heard(); got != "READY=1." {
		t.Errorf("it says %q", got)
	}
	for _, name := range []string{"config.yaml", "overrides.yaml"} {
		if _, err := os.Stat(filepath.Join(dir, name)); err != nil {
			t.Error("it is ready, and", err)
		}
	}
}
