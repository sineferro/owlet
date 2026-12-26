// SPDX-License-Identifier: Apache-2.0

package mokka

import (
	"bufio"
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/NVIDIA/go-nvml/pkg/nvml"
)

// libraryVariable names the library. It is loaded in a separate process, which is this program with readerVariable set, because
// it takes the location of its files from the environment that the process starts with.
const (
	libraryVariable = "OWLET_MOKKA_LIBRARY"
	readerVariable  = "OWLET_TEST_NVML_READER"

	gpusVariable = "OWLET_GPUS"
)

func TestMain(m *testing.M) {
	if os.Getenv(readerVariable) != "" {
		if err := watchGPUs(os.Getenv(libraryVariable)); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}
	os.Exit(m.Run())
}

// gpu is what a program sees of a GPU through NVML. Text in brackets is an NVML error in place of the value.
type gpu struct {
	Handle      string
	Device      string
	Traffic     uint64
	UUID        string
	Serial      string
	Part        string
	PCI         string
	Place       string
	Temperature string
	Power       string
	Throttle    string
	Links       string
	LinkCount   uint32
	MemoryError bool
	RowsFailed  bool
}

type seen struct {
	GPUs []gpu
	Xid  uint64 // the latest one
}

func said[T any](v T, r nvml.Return) string {
	if r != nvml.SUCCESS {
		return "[" + nvml.ErrorString(r) + "]"
	}
	return fmt.Sprint(v)
}

func ask(lib nvml.Interface, i int) (g gpu) {
	d, r := lib.DeviceGetHandleByIndex(i)
	if g.Handle = said("ok", r); r != nvml.SUCCESS {
		return g
	}
	g.UUID, g.Serial, g.Part = said(d.GetUUID()), said(d.GetSerial()), said(d.GetBoardPartNumber())
	info, r := d.GetPciInfo()
	id := make([]byte, 0, len(info.BusId))
	for _, c := range info.BusId {
		if c != 0 {
			id = append(id, byte(c))
		}
	}
	g.PCI = said(string(id), r)
	major, minor, r := d.GetCudaComputeCapability()
	g.Device = said(fmt.Sprintf("%08x %08x CUDA %d.%d", info.PciDeviceId, info.PciSubSystemId, major, minor), r)
	at, r := d.GetPlatformInfo()
	guid := bytes.Clone(at.IbGuid[:8])
	slices.Reverse(guid)
	g.Place = said(fmt.Sprintf("%s slot %d tray %d module %d guid %x peer %d", bytes.TrimRight(at.ChassisSerialNumber[:], "\x00"),
		at.SlotNumber, at.TrayIndex, at.ModuleId, guid, at.PeerType), r)
	g.Temperature, g.Power = said(d.GetTemperature(nvml.TEMPERATURE_GPU)), said(d.GetPowerUsage())
	flags, r := d.GetCurrentClocksEventReasons()
	g.Throttle = said(fmt.Sprintf("%#x", flags), r)
	for l := range 2 {
		up, r := d.GetNvLinkState(l)
		g.Links += said(up, r) + " "
	}
	rx := []nvml.FieldValue{{FieldId: nvml.FI_DEV_NVLINK_THROUGHPUT_DATA_RX}}
	d.GetFieldValues(rx)
	g.Traffic = binary.NativeEndian.Uint64(rx[0].Value[:])
	count := []nvml.FieldValue{{FieldId: nvml.FI_DEV_NVLINK_LINK_COUNT}}
	d.GetFieldValues(count)
	g.LinkCount = uint32(count[0].Value[0])
	errors, _ := d.GetTotalEccErrors(nvml.MEMORY_ERROR_TYPE_UNCORRECTED, nvml.VOLATILE_ECC)
	g.MemoryError = errors > 0
	_, _, _, g.RowsFailed, _ = d.GetRemappedRows()
	return g
}

// watchGPUs prints what it sees once and after each change, until its input ends.
func watchGPUs(library string) error {
	lib := nvml.New(nvml.WithLibraryPath(library))
	if r := lib.Init(); r != nvml.SUCCESS {
		return fmt.Errorf("init: %s", nvml.ErrorString(r))
	}
	events, r := lib.EventSetCreate()
	if r != nvml.SUCCESS {
		return fmt.Errorf("events: %s", nvml.ErrorString(r))
	}
	done := make(chan struct{})
	go func() {
		bufio.NewReader(os.Stdin).ReadByte()
		close(done)
	}()
	var is seen
	last := ""
	for {
		n, r := lib.DeviceGetCount()
		if r != nvml.SUCCESS {
			return fmt.Errorf("count: %s", nvml.ErrorString(r))
		}
		is.GPUs = make([]gpu, n)
		for i := range is.GPUs {
			is.GPUs[i] = ask(lib, i)
		}
		if e, r := events.Wait(0); r == nvml.SUCCESS {
			is.Xid = e.EventData
		}
		if b, _ := json.Marshal(is); string(b) != last {
			last = string(b)
			fmt.Println(last)
		}
		select {
		case <-done:
			return nil
		// Mokka does not announce changes. It looks for one when it is asked, at most once a second.
		case <-time.After(20 * time.Millisecond):
		}
	}
}

// reader is a program that keeps running and uses NVML.
type reader struct {
	t     *testing.T
	lines *bufio.Scanner
	// complains is what Mokka should print on stderr, which is the only sign that it cannot use a file.
	complains string
}

func startReader(t *testing.T, library, dir string) *reader {
	// The time limit for everything that this process should see. A change takes about a second, so this is ample.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(t.Context()), time.Minute)
	c := exec.CommandContext(ctx, os.Args[0])
	c.Env = append(os.Environ(), readerVariable+"=1", libraryVariable+"="+library,
		"MOCK_NVML_CONFIG="+filepath.Join(dir, "config.yaml"))
	var complaints bytes.Buffer
	c.Stderr = &complaints
	in, err := c.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	out, err := c.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := c.Start(); err != nil {
		t.Fatal(err)
	}
	r := &reader{t: t, lines: bufio.NewScanner(out)}
	t.Cleanup(func() {
		in.Close()
		for r.lines.Scan() {
		}
		if err := c.Wait(); err != nil {
			t.Error("the reader:", err)
		}
		cancel()
		if says := complaints.String(); !strings.Contains(says, r.complains) || r.complains == "" && says != "" {
			t.Errorf("Mokka says %q, and not %q", says, r.complains)
		}
	})
	return r
}

// sees waits until the program sees exactly this.
func (r *reader) sees(what string, want seen) {
	r.t.Helper()
	b, _ := json.Marshal(want)
	last := ""
	for r.lines.Scan() {
		if last = r.lines.Text(); last == string(b) {
			return
		}
	}
	r.t.Fatalf("%s: it does not see\n%s\nbut last\n%s", what, b, last)
}

func mokkaLibrary(t *testing.T) string {
	library := os.Getenv(libraryVariable)
	if library == "" {
		t.Skip(libraryVariable, "names no library of Mokka's")
	}
	return library
}

// Without a usable config there are no GPUs, instead of some that do not exist.
func TestLibraryWithoutConfig(t *testing.T) {
	library := mokkaLibrary(t)
	for name, text := range map[string]string{"missing": "", "empty": "\n", "refused": "version: [\n"} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			if text != "" {
				os.WriteFile(filepath.Join(dir, "config.yaml"), []byte(text), 0o600)
			}
			r := startReader(t, library, dir)
			r.complains = "Failed to load YAML config"
			r.sees("no GPU", seen{GPUs: []gpu{}})
		})
	}
}

// Mokka's original library looks for its config in these places, but owlet's must not.
func TestLibraryPassesOverAnotherConfig(t *testing.T) {
	built, err := os.ReadFile(mokkaLibrary(t))
	if err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	library := filepath.Join(root, "usr/lib64/libnvidia-ml.so.1")
	os.MkdirAll(filepath.Dir(library), 0o700)
	os.MkdirAll(filepath.Join(root, "config"), 0o700)
	os.WriteFile(library, built, 0o700)
	files, err := load(t).Files(machine(t, `{}`))
	if err != nil {
		t.Fatal(err)
	}
	os.WriteFile(filepath.Join(root, "config/config.yaml"), files.Config, 0o600)
	if _, err := os.Stat("/run/owlet/mokka/config.yaml"); err == nil {
		t.Skip("this computer has a config of owlet's")
	}
	c := exec.CommandContext(t.Context(), os.Args[0])
	c.Env = append(os.Environ(), readerVariable+"=1", libraryVariable+"="+library, "MOCK_NVML_CONFIG=")
	if out, err := c.Output(); err != nil || string(out) != `{"GPUs":[],"Xid":0}`+"\n" {
		t.Errorf("a program sees %s, %v", out, err)
	}
}

func TestLibrary(t *testing.T) {
	library := mokkaLibrary(t)
	file, dir := filepath.Join(t.TempDir(), "state.json"), t.TempDir()
	now := machine(t, `{}`)
	write := func() {
		if err := now.Write(file); err != nil {
			t.Fatal(err)
		}
	}
	set := func(key, value string) { now[key] = value; write() }
	gone := func(key string) { delete(now, key); write() }
	// One cable is out from the start, and a program has to see that at once.
	set("gpu1-nvlink0.link-width", "0")
	ctx, cancel := context.WithCancel(t.Context())
	ended := make(chan error, 1)
	gpus := loadFrom(t, fileOf(t, strings.Replace(withAll(t), `dark": lost`, `dark": memory-error`, 1)))
	next := replaced(t, dir, nil)
	go func() {
		ended <- Keep(ctx, file, gpus, dir, func(what string) { t.Log(what) }, func() error { return nil })
	}()
	defer func() {
		cancel()
		if err := <-ended; err != nil {
			t.Error(err)
		}
	}()
	next() // overrides.yaml
	next() // config.yaml

	const up, down = "1 ", "0 "
	const device = "294110de 204610de CUDA 10.0" // as in the GPU file
	is := seen{GPUs: []gpu{{
		Handle: "ok", Device: device,
		UUID: "GPU-10000000-2000-3000-4000-500000000001", Serial: "EXAMPLE-GPU-0001", Part: "900-00000-0000-000",
		PCI: "00000000:01:00.0", Place: "EXAMPLE-RACK-01 slot 11 tray 0 module 1 guid 1000000000000001 peer 1",
		Temperature: "36", Power: "145500", Throttle: "0x0", Links: up + up, LinkCount: 2,
	}, {
		Handle: "ok", Device: device,
		UUID: "GPU-10000000-2000-3000-4000-500000000002", Serial: "EXAMPLE-GPU-0002-29-CHARACTER",
		Part: "900-00000-0000-001",
		PCI:  "00000000:0A:00.0", Place: "EXAMPLE-RACK-01 slot 11 tray 0 module 2 guid 1000000000000002 peer 1",
		Temperature: "37", Power: "150000", Throttle: "0x0", Links: down + up, LinkCount: 2,
	}}}
	stays := startReader(t, library, dir)
	stays.sees("the start, with a cable out", is)

	one := &is.GPUs[1]
	set("gpu1-nvlink0.link-width", "4")
	one.Links = up + up
	stays.sees("the cable back in", is)
	set("gpu1-nvlink1.link-width", "0")
	one.Links = up + down
	stays.sees("another out", is)
	set("gpu1-nvlink1.link-width", "4")
	one.Links = up + up
	stays.sees("and in", is)

	set("q:gpu1.temp0", "86")
	one.Temperature, one.Throttle = "86", "0x20"
	stays.sees("above the most that it runs at", is)
	set("q:gpu1.temp0", "97")
	one.Temperature, one.Throttle = "97", "0x68"
	stays.sees("above the slowdown", is)
	set("q:gpu1.temp0", "37")
	one.Temperature, one.Throttle = "37", "0x0"
	stays.sees("cool again", is)
	gone("q:gpu1.temp0")
	gone("q:gpu1.power0")
	one.Temperature, one.Power = "[ERROR_NOT_SUPPORTED]", "[ERROR_NOT_SUPPORTED]"
	stays.sees("no reading of either", is)
	set("q:gpu1.temp0", "37")
	one.Temperature = "37"
	set("q:gpu1.power0", "612.25")
	one.Power = "612250"
	stays.sees("more power", is)

	well := *one
	set("gpu1.health", "critical")
	one.MemoryError, one.RowsFailed, is.Xid = true, true, 95
	stays.sees("critical, with no cause", is)
	set("gpu1.health", "ok")
	*one = well
	stays.sees("well again, with no error left", is)
	set("f:gpu1.absent", "")
	*one, is.Xid = gpu{Handle: "[ERROR_GPU_IS_LOST]"}, 79
	stays.sees("out", is)
	startReader(t, library, dir).sees("out at the start", is)
	gone("f:gpu1.absent")
	*one = well
	stays.sees("back in", is)

	set("gpu1.power", "powering-on")
	*one = gpu{Handle: "[ERROR_GPU_IS_LOST]"}
	stays.sees("on its way to have power", is)
	set("gpu1.power", "on")
	*one = well
	stays.sees("with power", is)
	set("f:gpu1.dark", "")
	one.MemoryError, one.RowsFailed, is.Xid = true, true, 95
	stays.sees("a fault that is a memory error", is)
	gone("f:gpu1.dark")
	*one = well
	stays.sees("without the fault", is)

	gone("gpu1-nvlink0.link-width")
	gone("gpu1-nvlink1.link-width")
	one.Links = down + down
	stays.sees("links that nothing is known of", is)
	is.Xid = 0
	later := startReader(t, library, dir)
	later.sees("no link that is known at the start", is)
	set("gpu1-nvlink0.link-width", "4")
	one.Links = up + down
	later.sees("one that is known, and up", is)

	for _, key := range []string{"q:tray.slot", "q:tray.index", "q:tray.serial", "q:gpu1.module", "q:gpu1.fabric-guid"} {
		gone(key)
	}
	one.Place = "[ERROR_NOT_SUPPORTED]"
	is.GPUs[0].Place = " slot 0 tray 0 module 1 guid 1000000000000001 peer 1"
	startReader(t, library, dir).sees("no place that is known", is)
	gone("q:gpu0.pci-address")
	is.GPUs[0].PCI = "00000000:00:00.0"
	startReader(t, library, dir).sees("the address that Mokka makes up", is)
}
