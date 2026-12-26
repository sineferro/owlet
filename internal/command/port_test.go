// SPDX-License-Identifier: Apache-2.0

package command

import (
	"cmp"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"testing/synctest"
	"time"
)

func TestWaitPort(t *testing.T) {
	pci := func(t *testing.T, modalias string) string {
		dir := t.TempDir()
		os.Mkdir(filepath.Join(dir, "0000:00:01.0"), 0o700)
		os.WriteFile(filepath.Join(dir, "0000:00:01.0", "modalias"), []byte(modalias+"\n"), 0o600)
		return dir
	}
	const serial, network = "pci:v00001AF4d00001043sv0sd0bc07sc80i00", "pci:v00001AF4d00001041sv0sd0bc02sc00i00"
	const olderSerial = "pci:v00001AF4d00001003sv00001AF4sd00000003bc07sc80i00"
	for _, c := range []struct {
		name  string
		pci   string
		comes time.Duration // 0 means never
		took  time.Duration
		err   error
		file  string
	}{
		{name: "no PCI", pci: "", took: 0, err: fs.ErrNotExist},
		{name: "no serial controller", pci: network, comes: time.Second, took: 0, err: fs.ErrNotExist},
		{name: "a port later than its controller", pci: serial, comes: time.Second, took: time.Second},
		{name: "the same of an older controller", pci: olderSerial, comes: time.Second, took: time.Second},
		{name: "a controller without the port", pci: serial, took: 5 * time.Second, err: fs.ErrNotExist},
		{name: "a port that cannot be there", pci: serial, file: "file/port", took: 0, err: syscall.ENOTDIR},
	} {
		t.Run(c.name, func(t *testing.T) {
			dir := t.TempDir()
			os.WriteFile(filepath.Join(dir, "file"), nil, 0o600)
			port, devices := filepath.Join(dir, cmp.Or(c.file, "port")), filepath.Join(t.TempDir(), "none")
			if c.pci != "" {
				devices = pci(t, c.pci)
			}
			synctest.Test(t, func(t *testing.T) {
				if c.comes != 0 {
					time.AfterFunc(c.comes, func() { os.WriteFile(port, nil, 0o600) })
				}
				began := time.Now()
				err := waitPort(t.Context(), port, devices)
				if !errors.Is(err, c.err) || time.Since(began).Round(time.Second) != c.took {
					t.Errorf("%v after %v", err, time.Since(began))
				}
				time.Sleep(c.comes)
			})
		})
	}
}

// The udev rule that starts owlet when the port appears has to look for the same port.
func TestTheUdevRuleHasThePort(t *testing.T) {
	rule, err := os.ReadFile("../../packaging/60-owlet.rules")
	if want := `ATTR{name}=="` + filepath.Base(statePort) + `"`; err != nil || !strings.Contains(string(rule), want) {
		t.Errorf("it does not have %s: %v\n%s", want, err, rule)
	}
}
