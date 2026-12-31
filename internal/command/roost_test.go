// SPDX-License-Identifier: Apache-2.0

package command

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/sineferro/libhootl/cli/exitcode"
	"github.com/sineferro/libhootl/cli/program"
)

// listings are what the tools print of a server that does not exist. roost must hide each of hidden, and keep each of kept: it
// also hides what it cannot read, so a file in a form that it does not know would come out with nothing left in it.
var listings = []struct {
	tool, file, prints string
	hidden, kept       []string
}{
	{"dmidecode", "dmidecode", `# dmidecode 3.6
Getting SMBIOS data from sysfs.
SMBIOS 3.5.0 present.

Handle 0x0001, DMI type 1, 27 bytes
System Information
	Manufacturer: Invented Servers
	Product Name: INV-2000
	Serial Number: KW5T8830216
	UUID: 9c41d7e2-05ab-4f36-8b1d-7e60c2a94f18
`, []string{"KW5T8830216", "9c41d7e2"}, []string{"System Information", "Manufacturer: Invented Servers", "INV-2000"}},
	{"lspci", "lspci-vvv", `0000:01:00.0 Ethernet controller [0200]: Invented Networks Adapter [1234:4321] (rev 01)
	Subsystem: Invented Networks Adapter [1234:4322]
	Control: I/O- Mem+ BusMaster+ SpecCycle- MemWINV- VGASnoop- ParErr- Stepping- SERR- FastB2B- DisINTx+
	Capabilities: [48] Vital Product Data
		Product Name: INA-100
		Read-only fields:
			[PN] Part number: INA-100-1P
			[SN] Serial number: HJ3R6671954
		End
	Capabilities: [140 v1] Device Serial Number 00-00-5e-ff-ff-a7-c4-d9
`, []string{"HJ3R6671954", "a7-c4-d9"}, []string{"0000:01:00.0 Ethernet controller [0200]", "[PN] Part number: INA-100-1P"}},
	{"lshw", "lshw.json", `{
  "id" : "quagga-07",
  "class" : "system",
  "product" : "INV-2000",
  "vendor" : "Invented Servers",
  "serial" : "KW5T8830216",
  "children" : [
    {
      "id" : "network",
      "class" : "network",
      "businfo" : "pci@0000:01:00.0",
      "logicalname" : "enx00005ea7c4d9",
      "serial" : "00:00:5e:a7:c4:d9"
    }
  ]
}
`, []string{"KW5T8830216", "quagga", "a7:c4:d9", "a7c4d9"}, []string{`"Invented Servers"`, `"pci@0000:01:00.0"`}},
	{"find", "sys-devices", `/sys/devices
/sys/devices/pci0000:00
/sys/devices/pci0000:00/0000:00:01.0
/sys/devices/pci0000:00/0000:00:01.0/0000:01:00.0
/sys/devices/pci0000:00/0000:00:01.0/0000:01:00.0/net/enx00005ea7c4d9
`, []string{"a7c4d9"}, []string{"/sys/devices/pci0000:00/0000:00:01.0/0000:01:00.0/net/enx00005e"}},
}

// scripts/check-roost.sh runs it with a roost that it has built.
func TestRoostTakesAnInventory(t *testing.T) {
	roost := os.Getenv("OWLET_ROOST")
	if roost == "" {
		t.Skip("OWLET_ROOST names no program of roost's")
	}
	for _, c := range []struct {
		name, without string
		code          exitcode.Code
	}{{"whole", "", 0}, {"incomplete", "lshw", 10}} {
		t.Run(c.name, func(t *testing.T) {
			bin, prints, out := t.TempDir(), t.TempDir(), t.TempDir()
			for _, l := range listings {
				if l.tool == c.without {
					continue
				}
				os.WriteFile(filepath.Join(prints, l.tool), []byte(l.prints), 0o600)
				os.WriteFile(filepath.Join(bin, l.tool), []byte("#!/bin/sh\nexec /bin/cat "+prints+"/"+l.tool+"\n"), 0o700)
			}
			raw, clean, report := out+"/raw", out+"/clean", out+"/report.json"
			var said bytes.Buffer
			root := program.New(name, "", "", inventoryOf(0, []string{bin}))
			if code := program.Run(t.Context(), root, []string{"inventory", "--out", raw}, &said, &said); code != c.code {
				t.Fatalf("owlet: %d, not %d: %s", code, c.code, &said)
			}
			cmd := exec.CommandContext(t.Context(), roost, "capture", "sanitize", "--in", raw, "--out", clean, "--report", report)
			told, err := cmd.CombinedOutput()
			if err != nil {
				t.Fatalf("roost: %v: %s", err, told)
			}

			// roost passes over a file whose name it does not know, and says so only in its report.
			took, saved := files(t, clean), files(t, raw)
			saved = slices.DeleteFunc(saved, func(file string) bool { return file == "missing.txt" })
			if !slices.Equal(took, saved) {
				t.Errorf("of the files %q roost took %q", saved, took)
			}
			all := string(told) + textOf(t, report)
			for _, file := range took {
				all += textOf(t, clean+"/"+file)
			}
			all = strings.ToLower(all)
			for _, l := range listings {
				if l.tool == c.without {
					continue
				}
				before := strings.ToLower(textOf(t, raw+"/"+l.file))
				for _, id := range l.hidden {
					if id = strings.ToLower(id); !strings.Contains(before, id) || strings.Contains(all, id) {
						t.Errorf("%s: %q is not in the inventory, or is still there after roost", l.file, id)
					}
				}
				if !slices.Contains(took, l.file) {
					continue
				}
				after := textOf(t, clean+"/"+l.file)
				for _, text := range l.kept {
					if !strings.Contains(after, text) {
						t.Errorf("%s: roost did not keep %q, so it did not understand the file:\n%s", l.file, text, after)
					}
				}
			}
		})
	}
}

// files returns the names in a directory, sorted.
func files(t *testing.T, dir string) (all []string) {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		all = append(all, e.Name())
	}
	return all
}

func textOf(t *testing.T, file string) string {
	t.Helper()
	text, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	return string(text)
}
