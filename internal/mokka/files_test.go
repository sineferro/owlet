// SPDX-License-Identifier: Apache-2.0

package mokka

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/NVIDIA/k8s-test-infra/pkg/gpu/mocknvml/engine"
	"sigs.k8s.io/yaml"

	"github.com/sineferro/owlet/internal/state"
)

const example = "testdata/gpus.yaml"

// withAll returns the example with a key for every fact that a GPU can have. tyto has no names for some of them, so the test
// makes them up.
func withAll(t testing.TB) string {
	t.Helper()
	b, err := os.ReadFile(example)
	if err != nil {
		t.Fatal(err)
	}
	return strings.Replace(string(b), "\nkeys:\n", `
keys:
  uuid: "q:{gpu}.uuid"
  partNumber: "q:{gpu}.part-number"
  pciAddress: "q:{gpu}.pci-address"
  fabricGUID: "q:{gpu}.fabric-guid"
`, 1)
}

// tray is the whole state of the example's machine when everything is well.
const tray = `{
	"q:gpu0.uuid": "10000000-2000-3000-4000-500000000001", "q:gpu1.uuid": "10000000-2000-3000-4000-500000000002",
	"q:gpu0.serial": "EXAMPLE-GPU-0001", "q:gpu1.serial": "EXAMPLE-GPU-0002-29-CHARACTER",
	"q:gpu0.part-number": "900-00000-0000-000", "q:gpu1.part-number": "900-00000-0000-001",
	"q:gpu0.pci-address": "0000:01:00.0", "q:gpu1.pci-address": "00000000:0A:00.0",
	"q:gpu0.module": "1", "q:gpu1.module": "2",
	"q:gpu0.fabric-guid": "1000000000000001", "q:gpu1.fabric-guid": "0x1000000000000002",
	"q:tray.slot": "11", "q:tray.index": "0", "q:tray.serial": "EXAMPLE-RACK-01",
	"q:gpu0.temp0": "36", "q:gpu1.temp0": "37", "q:gpu0.power0": "145.5", "q:gpu1.power0": "150",
	"gpu0.health": "ok", "gpu1.health": "ok", "gpu0.power": "on", "gpu1.power": "on",
	"gpu0-nvlink0.link-width": "4", "gpu0-nvlink1.link-width": "4",
	"gpu1-nvlink0.link-width": "4", "gpu1-nvlink1.link-width": "4",
	"q:fan0.speed": "9000"}`

func load(t testing.TB) *GPUs {
	t.Helper()
	return loadFrom(t, fileOf(t, withAll(t)))
}

func fileOf(t testing.TB, text string) (path string) {
	t.Helper()
	path = filepath.Join(t.TempDir(), "gpus.yaml")
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func loadFrom(t testing.TB, path string) *GPUs {
	t.Helper()
	p, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

// changed writes a copy of the complete example in which one text is replaced by another.
func changed(t testing.TB, old, now string) (path string) {
	t.Helper()
	good := withAll(t)
	text := strings.Replace(good, old, now, 1)
	if text == good {
		t.Fatalf("%q is not in the example", old)
	}
	return fileOf(t, text)
}

// machine returns the tray with some changes. A null removes a key.
func machine(t testing.TB, changes string) state.Machine {
	var m state.Machine
	var set map[string]*string
	if err := errors.Join(json.Unmarshal([]byte(tray), &m), json.Unmarshal([]byte(changes), &set)); err != nil {
		t.Fatal(err)
	}
	for key, value := range set {
		if delete(m, key); value != nil {
			m[key] = *value
		}
	}
	return m
}

// written holds the parts of the files that come from the state, as Mokka's own code reads them.
type written struct {
	Devices []json.RawMessage
	NVLink  struct {
		DeviceLinks []json.RawMessage `json:"device_links"`
	}
	Now map[string]json.RawMessage
}

func files(t testing.TB, m state.Machine) (w written) {
	t.Helper()
	got, err := load(t).Files(m)
	if err := errors.Join(err, mokkaTakes(got)); err != nil {
		t.Fatal(err)
	}
	now := struct{ Devices *map[string]json.RawMessage }{&w.Now}
	if err := errors.Join(json.Unmarshal(got.Config, &w), json.Unmarshal(got.Overrides, &now)); err != nil {
		t.Fatal(err)
	}
	return w
}

// mokkaTakes reads the files with the code of Mokka's library, but refuses fields that the library would ignore.
func mokkaTakes(files Files) error {
	var c engine.YAMLConfig
	if err := yaml.UnmarshalStrict(files.Config, &c); err != nil {
		return fmt.Errorf("config.yaml: %w", err)
	}
	if err := engine.ValidateConfig(&c); err != nil {
		return fmt.Errorf("config.yaml: %w", err)
	}
	if says := engine.BuildNodeFabric(&engine.Config{NumDevices: len(c.Devices), YAMLConfig: &c}).Validate(); len(says) > 0 {
		return fmt.Errorf("config.yaml: %s", strings.Join(says, "\n"))
	}
	o, err := engine.ParseConfigOverride(files.Overrides)
	if err != nil {
		return fmt.Errorf("overrides.yaml: %w", err)
	}
	for i := range c.Devices {
		is := o.DeviceConfigOverride(i)
		delete(is, "nvlink_down") // only the patched Mokka knows it
		if _, err := engine.MergeDeviceConfig((&engine.Config{YAMLConfig: &c}).GetDeviceConfig(i), is); err != nil {
			return fmt.Errorf("overrides.yaml: GPU %d: %w", i, err)
		}
	}
	return nil
}

// TestGPUs checks the file that gpusVariable names, or else the example.
func TestGPUs(t *testing.T) {
	path := os.Getenv(gpusVariable)
	if path == "" {
		path = example
	}
	if err := takesGPUs(t, path); err != nil {
		t.Errorf("%s: Mokka does not take it: %v", path, err)
	}
}

func takesGPUs(t *testing.T, path string) error {
	got, err := loadFrom(t, path).Files(state.Machine{})
	return errors.Join(err, mokkaTakes(got))
}

// Owlet itself does not notice any of these mistakes.
func TestGPUsMistakes(t *testing.T) {
	for _, c := range []struct{ old, now, says string }{
		{"total_bytes: 199715979264", "total_bytes: big", "total_bytes"},
		{"    brand:", "    board_id: 0x100\n    brand:", "board_id"},
		{"    brand:", "    brnad:", `"brnad"`},
		{"bandwidth_per_link_mbps:", "bandwidth_per_links_mbps:", `"bandwidth_per_links_mbps"`},
	} {
		if err := takesGPUs(t, changed(t, c.old, c.now)); err == nil || !strings.Contains(err.Error(), c.says) {
			t.Errorf("%q: %v", c.now, err)
		}
	}
}

func TestIdentities(t *testing.T) {
	w := files(t, machine(t, `{}`))
	same(t, w.Devices[0], `{"index":0,"uuid":"GPU-10000000-2000-3000-4000-500000000001","serial":"EXAMPLE-GPU-0001",
		"board_part_number":"900-00000-0000-000","pci":{"bus_id":"0000:01:00.0"}}`)
	same(t, w.Devices[1], `{"index":1,"uuid":"GPU-10000000-2000-3000-4000-500000000002","serial":"EXAMPLE-GPU-0002-29-CHARACTER",
		"board_part_number":"900-00000-0000-001","pci":{"bus_id":"0000:0a:00.0"}}`)
	var now struct {
		Place json.RawMessage `json:"platform"`
	}
	json.Unmarshal(w.Now["1"], &now)
	same(t, now.Place, `{"module_id":2,"slot_number":11,"tray_index":0,"chassis_serial_number":"EXAMPLE-RACK-01",
		"gpu_fabric_guid":"0x1000000000000002"}`)
	same(t, w.NVLink.DeviceLinks[1], `{"index":1,"links":[
		{"link":0,"remote_device_type":"switch","remote_pci_bus_id":"0000:c1:00.0"},
		{"link":1,"remote_device_type":"switch","remote_pci_bus_id":"0000:c2:00.0"}]}`)
}

func same(t *testing.T, got json.RawMessage, want string) {
	t.Helper()
	var g, w any
	if err := errors.Join(json.Unmarshal(got, &g), json.Unmarshal([]byte(want), &w)); err != nil {
		t.Fatal(err)
	}
	a, _ := json.Marshal(g)
	b, _ := json.Marshal(w)
	if string(a) != string(b) {
		t.Errorf("got\n%s\nwant\n%s", a, b)
	}
}

// The files leave out whatever the state does not provide, except for the links. Those are listed as down, so that a program
// which starts now sees them come up later.
func TestNothingIsMadeUp(t *testing.T) {
	w := files(t, state.Machine{})
	same(t, w.Devices[0], `{"index":0}`)
	same(t, w.NVLink.DeviceLinks[0], `{"index":0,"links":[
		{"link":0,"remote_device_type":"switch","remote_pci_bus_id":"0000:c1:00.0"},
		{"link":1,"remote_device_type":"switch","remote_pci_bus_id":"0000:c2:00.0"}]}`)
	same(t, w.Now["0"], `{"platform":null,"thermal":null,"power":null,"failure":null,"nvlink_down":[0,1],
		"clocks_throttle_reasons":{"sw_thermal_slowdown":false,"hw_slowdown":false,"hw_thermal_slowdown":false}}`)
}

func TestNow(t *testing.T) {
	const cool = `"clocks_throttle_reasons":{"sw_thermal_slowdown":false,"hw_slowdown":false,"hw_thermal_slowdown":false}`
	const at = `"platform":{"module_id":1,"slot_number":11,"tray_index":0,"chassis_serial_number":"EXAMPLE-RACK-01",` +
		`"gpu_fabric_guid":"0x1000000000000001"},`
	const well = at + `"thermal":{"temperature_gpu_c":36},"power":{"current_draw_mw":145500},` + cool + `,"nvlink_down":[]`
	const off = `"failure":{"mode":"lost","xid":{"code":79}}`
	const memory = `"failure":{"mode":"ecc_uncorrectable","xid":{"code":95}}`
	hot := func(degrees, flags string) string {
		return `{` + at + `"thermal":{"temperature_gpu_c":` + degrees + `},"clocks_throttle_reasons":{` + flags + `},
			"power":{"current_draw_mw":145500},"nvlink_down":[],"failure":null}`
	}
	for _, c := range []struct{ name, changes, want string }{
		{"all is well", `{}`, `{` + well + `,"failure":null}`},
		{"a link is down", `{"gpu0-nvlink1.link-width":"0"}`,
			`{` + strings.Replace(well, `[]`, `[1]`, 1) + `,"failure":null}`},
		{"a link of another GPU is down", `{"gpu1-nvlink1.link-width":"0"}`, `{` + well + `,"failure":null}`},
		{"at the most that it runs at", `{"q:gpu0.temp0":"85"}`,
			hot(`85`, `"sw_thermal_slowdown":false,"hw_slowdown":false,"hw_thermal_slowdown":false`)},
		{"above it, rounded", `{"q:gpu0.temp0":"85.6"}`,
			hot(`86`, `"sw_thermal_slowdown":true,"hw_slowdown":false,"hw_thermal_slowdown":false`)},
		{"at the slowdown", `{"q:gpu0.temp0":"90"}`,
			hot(`90`, `"sw_thermal_slowdown":true,"hw_slowdown":true,"hw_thermal_slowdown":true`)},
		{"out", `{"f:gpu0.absent":""}`, `{` + well + `,` + off + `}`},
		{"without power", `{"gpu0.power":"off"}`, `{` + well + `,` + off + `}`},
		{"on its way to have power", `{"gpu0.power":"powering-on"}`, `{` + well + `,` + off + `}`},
		{"out, and critical", `{"f:gpu0.absent":"","gpu0.health":"critical"}`, `{` + well + `,` + off + `}`},
		{"critical without a cause", `{"gpu0.health":"critical"}`, `{` + well + `,` + memory + `}`},
		{"a warning", `{"gpu0.health":"warning"}`, `{` + well + `,"failure":null}`},
		{"another GPU's fault", `{"f:gpu1.absent":"","gpu1.health":"critical","gpu1.power":"off"}`,
			`{` + well + `,"failure":null}`},
	} {
		t.Run(c.name, func(t *testing.T) { same(t, files(t, machine(t, c.changes)).Now["0"], c.want) })
	}
}

// The GPU file says which fault is a memory error.
func TestMemoryFault(t *testing.T) {
	p := loadFrom(t, changed(t, `dark": lost`, `dark": memory-error`))
	for changes, want := range map[string]string{
		`{"f:gpu1.dark":""}`: "ecc_uncorrectable", `{"f:gpu1.dark":"","f:gpu1.absent":""}`: "lost"} {
		got, err := p.Files(machine(t, changes))
		if err != nil || strings.Count(string(got.Overrides), `"mode":"`+want+`"`) != 1 {
			t.Errorf("%s: %s, %v", changes, got.Overrides, err)
		}
	}
}

// The block for Mokka is passed on unchanged, including numbers that a float64 cannot hold.
func TestMokkasBlockAsItIs(t *testing.T) {
	const wide = "9007199254740993"
	path := changed(t, "total_bytes: 199715979264", "total_bytes: "+wide)
	if got, err := loadFrom(t, path).Files(state.Machine{}); err != nil || !strings.Contains(string(got.Config), wide) {
		t.Errorf("%s, %v", got.Config, err)
	}
}

func TestEightGPUsWithoutNVLink(t *testing.T) {
	b, err := os.ReadFile(example)
	if err != nil {
		t.Fatal(err)
	}
	text, _, _ := strings.Cut(strings.Replace(string(b), "[gpu0, gpu1]", "[a, b, c, d, e, f, g, h]", 1), "  nvlink:\n")
	p := loadFrom(t, fileOf(t, text))
	p.Links = nil
	got, err := p.Files(state.Machine{})
	err = errors.Join(err, mokkaTakes(got))
	if err != nil || !strings.Contains(string(got.Config), `{"index":7,"links":[]}`) {
		t.Errorf("%s, %v", got.Config, err)
	}
}

// A fact without a key is unknown, even if the state has an empty key.
func TestEmptyKey(t *testing.T) {
	p := loadFrom(t, example)
	p.Keys.UUID = ""
	got, err := p.Files(state.Machine{"": "5"})
	want, _ := p.Files(state.Machine{})
	if err != nil || string(got.Config) != string(want.Config) || string(got.Overrides) != string(want.Overrides) {
		t.Errorf("%v\n%s\n%s", err, got.Config, got.Overrides)
	}
}

// If Mokka finds no list of links for a GPU, it shows all of them, and as up.
func TestNoLinks(t *testing.T) {
	p := load(t)
	p.Links = nil
	if got, err := p.Files(state.Machine{}); err != nil || !strings.Contains(string(got.Config), `{"index":0,"links":[]}`) {
		t.Errorf("%s, %v", got.Config, err)
	}
}

// A limit that is missing from the file does not count as 0.
func TestNoLimits(t *testing.T) {
	const none = `"clocks_throttle_reasons":{"sw_thermal_slowdown":false,"hw_slowdown":false,"hw_thermal_slowdown":false}`
	path := changed(t, "max_operating_c: 85, slowdown_threshold_c: 90, ", "")
	got, err := loadFrom(t, path).Files(machine(t, `{"q:gpu0.temp0":"90","q:gpu1.temp0":"90"}`))
	if err != nil || strings.Count(string(got.Overrides), none) != 2 {
		t.Errorf("%s, %v", got.Overrides, err)
	}
	// A GPU that has reached its slowdown limit is above its operating limit too, whatever the file says about that one.
	const both = `"clocks_throttle_reasons":{"sw_thermal_slowdown":true,"hw_slowdown":true,"hw_thermal_slowdown":true}`
	got, err = loadFrom(t, changed(t, "max_operating_c: 85, ", "")).Files(machine(t, `{"q:gpu0.temp0":"90"}`))
	if err != nil || strings.Count(string(got.Overrides), both) != 1 {
		t.Errorf("%s, %v", got.Overrides, err)
	}
}

// An unusable value counts as unknown, and does not affect any other.
func TestUnusable(t *testing.T) {
	for _, c := range []struct{ key, value string }{
		{"q:gpu0.temp0", `-1`},
		{"q:gpu0.temp0", `NaN`},
		{"q:gpu0.temp0", `40,7`},
		{"q:gpu0.power0", `2147484`},
		{"gpu0-nvlink0.link-width", `wide`},
		{"gpu0.health", `Critical`},
		{"gpu0.power", `145.5`},
		{"q:gpu0.serial", `S\u00e9rie`},
		{"q:gpu0.serial", strings.Repeat("1", 30)},
		{"q:gpu0.part-number", strings.Repeat("1", 80)},
		{"q:gpu0.part-number", `a\u0000`},
		{"q:tray.serial", strings.Repeat("1", 16)},
		{"q:tray.serial", `\u007f`},
		{"q:gpu0.module", `256`},
		{"q:tray.slot", `-1`},
		{"q:tray.index", `1.5`},
	} {
		p := load(t)
		got, err := p.Files(machine(t, `{"`+c.key+`":"`+c.value+`"}`))
		same, _ := p.Files(machine(t, `{"`+c.key+`":null}`))
		if err != nil || string(got.Config) != string(same.Config) || string(got.Overrides) != string(same.Overrides) {
			t.Errorf("%s: %s: %v\n%s\n%s", c.key, c.value, err, got.Config, got.Overrides)
		}
		if len(got.Amiss) != 1 || got.Amiss[c.key] == "" || len(same.Amiss) != 0 {
			t.Errorf("%s: %s: it says %q, and of none %q", c.key, c.value, got.Amiss, same.Amiss)
		}
	}
}

// What tyto leaves out for good reason is not reported as a mistake.
func TestMistakes(t *testing.T) {
	const keys = "the simulator does not send %s: check the spelling in the GPU file"
	const gpu9 = "the simulator sends nothing about gpu9: check the name in the GPU file"
	for _, c := range []struct{ old, now, changes, want string }{
		{"", "", `{}`, ""},
		{`{gpu}.temp0"`, `{gpu}.temp9"`, `{}`, fmt.Sprintf(keys, "q:gpu0.temp9, q:gpu1.temp9")},
		{`nvlink1.link-width"`, `nvlink7.link-width"`, `{}`,
			fmt.Sprintf(keys, "gpu0-nvlink7.link-width, gpu1-nvlink7.link-width")},
		{`"q:tray.slot"`, `"q:rack.slot"`, `{}`, fmt.Sprintf(keys, "q:rack.slot")},
		{"[gpu0, gpu1]", "[gpu0, gpu9]", `{"q:gpu0.pci-address":null}`, gpu9},
		{`  module: "q:{gpu}.module"`, "", `{}`, ""},
		// This GPU is not powered separately, and has no serial number or health.
		{"", "", `{"gpu1.power":null,"q:gpu1.serial":null,"gpu1.health":null}`, ""},
		// This GPU cannot be read, although its links and its tray can.
		{"", "", `{"q:gpu1.temp0":null,"q:gpu1.power0":null,"q:gpu1.module":null}`, ""},
		{"", "", `{"q:gpu1.temp0":null,"f:gpu1.absent":""}`, ""},
		{"", "", `{"q:gpu1.temp0":""}`, ""},
	} {
		got, err := loadFrom(t, fileOf(t, strings.Replace(withAll(t), c.old, c.now, 1))).Files(machine(t, c.changes))
		if err != nil || strings.Join(got.Mistakes, "\n") != c.want {
			t.Errorf("%s, %s: %q, %v", c.now, c.changes, got.Mistakes, err)
		}
	}
}

// An empty measurement is unknown too, and no reason to complain.
func TestEmptyMeasurement(t *testing.T) {
	got, err := load(t).Files(machine(t, `{"q:gpu0.temp0":"","gpu0.health":"","gpu0.power":""}`))
	if err != nil || len(got.Amiss) != 0 || !strings.Contains(string(got.Overrides), `"thermal":null`) {
		t.Errorf("%s, %q, %v", got.Overrides, got.Amiss, err)
	}
}

// A GPU without a UUID or an address is still shown, but never at the address of another one.
func TestMadeUp(t *testing.T) {
	got, err := load(t).Files(machine(t, `{"q:gpu0.pci-address":null,"q:gpu1.uuid":null}`))
	is := string(got.Config)
	if err != nil || !strings.Contains(is, `"index":0,"uuid"`) || !strings.Contains(is, `"index":1,"serial"`) {
		t.Errorf("%s, %v", got.Config, err)
	}
	if len(got.Amiss) != 2 || got.Amiss["gpu0's PCI address"] == "" || got.Amiss["gpu1's UUID"] == "" {
		t.Errorf("it says %q", got.Amiss)
	}
	for i := range maxGPUs {
		if want := engine.BaseDevicePCIBusID(i); madeUp(i) != want {
			t.Errorf("GPU %d has %s, and not %s", i, want, madeUp(i))
		}
	}
	for _, clash := range []string{
		`{"q:gpu0.pci-address":null,"q:gpu1.pci-address":"0000:00:00.0"}`,
		`{"q:gpu0.pci-address":"0000:01:00.0","q:gpu1.pci-address":null}`,
	} {
		if _, err := load(t).Files(machine(t, clash)); !errors.Is(err, ErrValue) || !strings.Contains(err.Error(), "gpu0") {
			t.Errorf("%s: %v", clash, err)
		}
	}
}

// If Mokka would refuse a UUID, an address or a GUID, or show it as another, the error names the key.
func TestRefused(t *testing.T) {
	for _, c := range []struct{ changes, says string }{
		{`{"q:gpu0.uuid":"gpu"}`, "q:gpu0.uuid"},
		{`{"q:gpu0.uuid":"10000000-2000-3000-4000-500000000002"}`, "fourth group) GPU-10000000-2000-3000-4000-500000000002"},
		{`{"q:gpu0.uuid":"10000000-2000-3000-4999-500000000002"}`, "UUID"},
		{`{"q:gpu0.pci-address":"1"}`, "q:gpu0.pci-address"},
		{`{"q:gpu0.pci-address":"0000:0a:00.0"}`, "PCI address"},
		{`{"q:gpu0.pci-address":"0000:C1:00.0"}`, "PCI address"},
		{`{"q:gpu0.fabric-guid":"10000000000000001"}`, "q:gpu0.fabric-guid"},
		{`{"q:gpu0.fabric-guid":"1","q:gpu1.fabric-guid":"01"}`, "fabric GUID"},
	} {
		got, err := load(t).Files(machine(t, c.changes))
		if !errors.Is(err, ErrValue) || !strings.Contains(err.Error(), c.says) || got.Config != nil || got.Overrides != nil {
			t.Errorf("%s: %v", c.changes, err)
		}
	}
}

// Mokka supports as many links as the driver does, and silently ignores any more.
func TestTooManyLinks(t *testing.T) {
	const one = "  - {widthKey: \"{gpu}-nvlink0.link-width\", remoteDeviceType: switch, remotePCIAddress: \"0000:c1:00.0\"}\n"
	for driver, most := range map[string]int{"580.65.06": 18, "614.99.01": 18, "615.10": 36, "1000.1": 36} {
		config := &engine.Config{YAMLConfig: &engine.YAMLConfig{System: engine.SystemConfig{DriverVersion: driver}}}
		if has := engine.BuildNodeFabric(config).LinkBound(); has != most {
			t.Errorf("Mokka has room for %d links with the driver %s, and not for %d", has, driver, most)
		}
		for n, says := range map[int]string{most: "", most + 1: fmt.Sprintf("links: there are %d", most+1)} {
			text := strings.Replace(withAll(t), "580.65.06", driver, 1)
			text = strings.Replace(text, one, strings.Repeat(one, n-1), 1)
			_, err := Load(fileOf(t, text))
			if (err == nil) != (says == "") || err != nil && !strings.Contains(err.Error(), says) {
				t.Errorf("%d links with the driver %s: %v", n, driver, err)
			}
		}
	}
}

// People may write the address of a switch in capitals.
func TestSwitchInUpperCase(t *testing.T) {
	p := loadFrom(t, changed(t, `{bdf: "0000:c1:00.0"}`, `{bdf: "0000:C1:00.0"}`))
	if _, err := p.Files(machine(t, `{"q:gpu0.pci-address":"0000:c1:00.0"}`)); !errors.Is(err, ErrValue) {
		t.Error(err)
	}
}

func TestLoadWithoutMokka(t *testing.T) {
	text, _, _ := strings.Cut(withAll(t), "\nmokka:\n")
	path := fileOf(t, text+"\n")
	if _, err := Load(path); !errors.Is(err, errGPUs) || err.Error() != path+": not a valid GPU file: mokka: missing" {
		t.Error(err)
	}
}

func TestLoadRefuses(t *testing.T) {
	for _, c := range []struct{ old, now, says string }{
		{"apiVersion: owlet/v0\n", "", "/apiVersion: missing, expected owlet/v0"},
		{"apiVersion: owlet/v0\n", "apiVersion: owlet/v1\nof: another version\n",
			`/apiVersion: "owlet/v1", expected owlet/v0`},
		{"kind: GPUs\n", "", "/kind: missing, expected GPUs"},
		{"kind: GPUs\n", "kind: Machine\n", `/kind: "Machine", expected GPUs`},
		{"gpus: [gpu0, gpu1]", "gpus: []", "gpus: there are 0"},
		{"gpus: [gpu0, gpu1]", "gpus: [a, b, c, d, e, f, g, h, i]", "gpus: there are 9"},
		{"# The names", "gpus: [gpu0]\n---\n# The names", "more than one document"},
		{"  uuid:", "  uid:", "/keys/uid: the valid keys are "},
		{`absent": lost`, `absent": gone`, `"gone"`},
		{`version: "1.0"`, `version: ""`, "version"},
		{`driver_version: "580.65.06", `, "", "driver_version"},
		{"max_operating_c: 85", "max_operating_c: hot", "device_defaults.thermal.max_operating_c cannot be a JSON string"},
		{"gpus: [gpu0, gpu1]", "gpus: [gpu0, gpu0]", "gpu0 is listed twice"},
		{"gpus: [gpu0, gpu1]", `gpus: [gpu0, ""]`, "a name is empty"},
		{"max_operating_c: 85", "max_operating_c: 85.5", "device_defaults.thermal.max_operating_c cannot be"},
		{"slowdown_threshold_c: 90", "slowdown_threshold_c: 90.5", "device_defaults.thermal.slowdown_threshold_c cannot be"},
		{"platform: {", "platform: {slot_number: 1, ", "device_defaults.platform.slot_number"},
		{"platform: {", "platform: {tray_index: 1, ", "device_defaults.platform.tray_index"},
		{"platform: {", "platform: {module_id: 1, ", "device_defaults.platform.module_id"},
		{"platform: {", "platform: {chassis_serial_number: x, ", "device_defaults.platform.chassis_serial_number"},
		{"{duty_cycle: 1e-30}", "{state: inactive}", "nvlink.defaults.state"},
		{`temperature: "q:{gpu}.temp0"`, "temperature: 40", "/keys/temperature: 40 must be in quotes to be text"},
		{"gpus: [gpu0, gpu1]", "gpus: [on, gpu1]", "/gpus/0: on must be in quotes to be text"},
		{`temperature: "q:{gpu}.temp0"`, `temperature: "q:{GPU}.temp0"`, "keys.temperature: q:{GPU}.temp0 has braces"},
		{`"f:{gpu}.absent"`, `"f:{GPU}.absent"`, "faults: f:{GPU}.absent has braces other than {gpu}"},
		{`"f:{gpu}.absent"`, `""`, "faults: a key is empty"},
		{`{widthKey: "{gpu}-nvlink0`, `{widthKey: "{gpu-nvlink0`, "links: link 0: {gpu-nvlink0.link-width has braces"},
		{`{widthKey: "{gpu}-nvlink0.link-width", `, "{", "links: link 0: widthKey is required"},
		{`remotePCIAddress: "0000:c1:00.0"`, `remotePCIAddress: "{gpu}-junk"`, "links: link 0: {gpu}-junk is not a PCI address"},
		{`{bdf: "0000:c2:00.0"}`, `{bdf: "0000:C1:00.0"}`, "mokka: nvlink.switches: 0000:c1:00.0 is listed twice"},
		{"    version: 5\n", "    version: 5\n    links_per_gpu: 2\n", "nvlink.links_per_gpu"},
		{"system: {", "system: {num_devices: 2, ", "system.num_devices"},
		{"  nvlink:\n", "  devices: []\n  nvlink:\n", "devices"},
		{"    name:", "    serial: x\n    name:", "device_defaults.serial"},
		{"    name:", "    board_part_number: x\n    name:", "device_defaults.board_part_number"},
		{"    name:", "    failure: {mode: lost}\n    name:", "device_defaults.failure"},
		{"    name:", "    dynamic_metrics: {}\n    name:", "device_defaults.dynamic_metrics"},
		{"thermal: {", "thermal: {temperature_gpu_c: 36, ", "temperature_gpu_c"},
		{"power: {", "power: {current_draw_mw: 1, ", "current_draw_mw"},
		{"    version: 5\n", "    version: 5\n    links: []\n", "nvlink.links"},
		{"    version: 5\n", "    version: 5\n    device_links: []\n", "nvlink.device_links"},
	} {
		if _, err := Load(changed(t, c.old, c.now)); !errors.Is(err, errGPUs) || !strings.Contains(err.Error(), c.says) {
			t.Errorf("%q: %v", c.now, err)
		}
	}
}

// For any two values in the state, either there is an error, or Mokka accepts the files.
func FuzzFiles(f *testing.F) {
	all := machine(f, `{"f:gpu0.dark":"","f:gpu0.absent":""}`)
	keys := slices.Sorted(maps.Keys(all))
	for i, key := range keys {
		f.Add(uint8(i), all[key], uint8(0), "1")
	}
	f.Add(uint8(slices.Index(keys, "q:gpu0.fabric-guid")), "0", uint8(slices.Index(keys, "q:gpu1.fabric-guid")), "0x00")
	p := load(f)
	f.Fuzz(func(t *testing.T, a uint8, x string, b uint8, y string) {
		m := machine(t, `{}`)
		m[keys[int(a)%len(keys)]] = x
		m[keys[int(b)%len(keys)]] = y
		got, err := p.Files(m)
		if err != nil {
			return
		}
		if err := mokkaTakes(got); err != nil {
			t.Errorf("%v\n%s\n%s", err, got.Config, got.Overrides)
		}
	})
}
