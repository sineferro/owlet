// SPDX-License-Identifier: Apache-2.0

// Package mokka shows the GPUs of a machine through Mokka, NVIDIA's mock of its library NVML. Mokka's library reads config.yaml
// once, to learn which GPUs there are, and rereads overrides.yaml, next to it, for what has changed.
package mokka

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"reflect"
	"slices"
	"strconv"
	"strings"

	"github.com/sineferro/owlet/internal/yamlfile"
)

// maxGPUs is the most that Mokka's library supports. It silently ignores any more.
const maxGPUs = 8

// maxLinks is the most links that NVML supports for each GPU, and maxLinksWide the most from driver wideDriver on.
const (
	maxLinks     = 18
	maxLinksWide = 36
	wideDriver   = 615
)

const maxBytes = 1 << 20 // of the GPU file

const (
	apiVersion = "owlet/v0"
	kind       = "GPUs"
)

// GPUs is the content of the GPU file.
type GPUs struct {
	// The version of the file's format: owlet/v0. Required.
	APIVersion string `json:"apiVersion"`
	// The kind of file: GPUs. Required.
	Kind string `json:"kind"`
	// The names of the GPUs in the state's keys, in the order in which NVML lists them. There can be 1 to 8. Required.
	Names []string `json:"gpus"`
	// Where the state has each fact about a GPU: {gpu} stands for its name. A key without {gpu} is a fact that all GPUs share.
	Keys keys `json:"keys"`
	// For each key of a fault, what a GPU shows while the state has that key: `lost` or `memory-error`.
	Faults map[string]string `json:"faults"`
	// The NVLinks of each GPU, in the order of their numbers, starting at 0. There can be 18, or 36 with a driver from 615 on.
	Links []link `json:"links"`
	// Everything else about the GPUs, in the format of Mokka's config.yaml. Its version and
	// system.driver_version are required. Facts that come from the state must not be here.
	Mokka json.RawMessage `json:"mokka"`

	// The block mokka, and its member nvlink, undecoded: a float64 cannot hold all of their numbers.
	base   map[string]json.RawMessage
	nvlink map[string]json.RawMessage
	known  known
}

type keys struct {
	// The key of the UUID.
	UUID string `json:"uuid"`
	// The key of the serial number.
	SerialNumber string `json:"serialNumber"`
	// The key of the part number.
	PartNumber string `json:"partNumber"`
	// The key of the PCI address.
	PCIAddress string `json:"pciAddress"`
	// The key of the GPU's module number.
	Module string `json:"module"`
	// The key of the GPU's GUID in the NVLink fabric.
	FabricGUID string `json:"fabricGUID"`
	// The key of the tray's slot.
	Slot string `json:"slot"`
	// The key of the tray's index.
	TrayIndex string `json:"trayIndex"`
	// The key of the chassis' serial number.
	ChassisSerialNumber string `json:"chassisSerialNumber"`
	// The key of the temperature in degrees C.
	Temperature string `json:"temperature"`
	// The key of the power in W.
	Power string `json:"power"`
	// The key of the power state: on, off, powering-on or powering-off. A GPU that is not on shows as lost.
	PowerState string `json:"powerState"`
	// The key of the health: ok, warning or critical.
	Health string `json:"health"`
}

type link struct {
	// The key of the number of lanes that the link has now. At 0 the link is down. Required.
	WidthKey string `json:"widthKey"`
	// The kind of device at the other end, in Mokka's words, such as switch.
	RemoteDeviceType string `json:"remoteDeviceType"`
	// The PCI address of that device.
	RemotePCIAddress string `json:"remotePCIAddress"`
}

// known holds the parts of Mokka's block that owlet reads: the limits, and members that must not be there because they come from
// the state.
type known struct {
	Version string `json:"version"`
	System  struct {
		DriverVersion string `json:"driver_version"`
		NumDevices    any    `json:"num_devices"`
	} `json:"system"`
	Defaults struct {
		Serial         any `json:"serial"`
		PartNumber     any `json:"board_part_number"`
		Failure        any `json:"failure"`
		DynamicMetrics any `json:"dynamic_metrics"`
		Thermal        struct {
			Temperature  any   `json:"temperature_gpu_c"`
			MaxOperating int32 `json:"max_operating_c"`
			Slowdown     int32 `json:"slowdown_threshold_c"`
		} `json:"thermal"`
		Power struct {
			Draw any `json:"current_draw_mw"`
		} `json:"power"`
		Platform struct {
			ChassisSerial any `json:"chassis_serial_number"`
			Slot          any `json:"slot_number"`
			TrayIndex     any `json:"tray_index"`
			Module        any `json:"module_id"`
		} `json:"platform"`
	} `json:"device_defaults"`
	Devices any `json:"devices"`
	NVLink  struct {
		LinksPerGPU any `json:"links_per_gpu"`
		Links       any `json:"links"`
		DeviceLinks any `json:"device_links"`
		Defaults    struct {
			State any `json:"state"`
		} `json:"defaults"`
		Switches []struct {
			BDF string `json:"bdf"`
		} `json:"switches"`
	} `json:"nvlink"`
}

var errGPUs = errors.New("not a valid GPU file")

// Load reads the GPU file.
func Load(path string) (*GPUs, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	g := &GPUs{}
	if err := yamlfile.Read(f, maxBytes, yamlfile.Head{Version: apiVersion, Kind: kind}, errGPUs, g); err != nil {
		return nil, yamlfile.At(path, err)
	}
	if err := g.check(); err != nil {
		return nil, fmt.Errorf("%s: %w: %w", path, errGPUs, err)
	}
	return g, nil
}

func (g *GPUs) check() error {
	if n := len(g.Names); n == 0 || n > maxGPUs {
		return fmt.Errorf("gpus: there are %d, but Mokka supports 1 to %d", n, maxGPUs)
	}
	for i, name := range g.Names {
		if name == "" {
			return errors.New("gpus: a name is empty")
		}
		if slices.Contains(g.Names[:i], name) {
			return fmt.Errorf("gpus: %s is listed twice", name)
		}
	}
	for field, key := range reflect.ValueOf(g.Keys).Fields() {
		if key := key.String(); braces(key) {
			return fmt.Errorf("keys.%s: %s has braces other than {gpu}", field.Tag.Get("json"), key)
		}
	}
	for key, as := range g.Faults {
		if key == "" {
			return errors.New("faults: a key is empty")
		}
		if braces(key) {
			return fmt.Errorf("faults: %s has braces other than {gpu}", key)
		}
		if _, ok := failures[as]; !ok {
			return fmt.Errorf("faults: %s: %q is neither lost nor memory-error", key, as)
		}
	}
	for i, l := range g.Links {
		if l.WidthKey == "" {
			return fmt.Errorf("links: link %d: widthKey is required", i)
		}
		if braces(l.WidthKey) {
			return fmt.Errorf("links: link %d: %s has braces other than {gpu}", i, l.WidthKey)
		}
		if at := l.RemotePCIAddress; at != "" && !pciForm.MatchString(strings.ToLower(at)) {
			return fmt.Errorf("links: link %d: %s is not a PCI address", i, at)
		}
	}
	if g.Mokka == nil {
		return errors.New("mokka: missing")
	}
	if err := errors.Join(json.Unmarshal(g.Mokka, &g.base), json.Unmarshal(g.Mokka, &g.known)); err != nil {
		if e, is := errors.AsType[*json.UnmarshalTypeError](err); is { // its own message names Go types
			return fmt.Errorf("mokka: %s cannot be a JSON %s", cmp.Or(e.Field, "it"), e.Value)
		}
		return fmt.Errorf("mokka: %w", err)
	}
	if nvlink := g.base["nvlink"]; nvlink != nil {
		if err := json.Unmarshal(nvlink, &g.nvlink); err != nil {
			return fmt.Errorf("mokka: nvlink: %w", err)
		}
	}
	k := &g.known
	// Without these, Mokka refuses the whole file and shows no GPUs.
	if k.Version == "" || k.System.DriverVersion == "" {
		return errors.New("mokka: version and system.driver_version are required")
	}
	most := maxLinks
	number, _, _ := strings.Cut(k.System.DriverVersion, ".")
	if driver, err := strconv.Atoi(number); err == nil && driver >= wideDriver {
		most = maxLinksWide
	}
	if n := len(g.Links); n > most {
		return fmt.Errorf("links: there are %d, but NVML has at most %d with driver %s", n, most, k.System.DriverVersion)
	}
	switches := map[string]bool{}
	for _, s := range k.NVLink.Switches {
		at := strings.ToLower(s.BDF)
		if switches[at] {
			return fmt.Errorf("mokka: nvlink.switches: %s is listed twice", at)
		}
		switches[at] = true
	}
	if k.NVLink.LinksPerGPU != nil {
		return errors.New("mokka: nvlink.links_per_gpu must not be set, because links has their number")
	}
	for _, not := range []struct {
		name string
		is   any
	}{
		{"system.num_devices", k.System.NumDevices},
		{"devices", k.Devices},
		{"device_defaults.serial", k.Defaults.Serial},
		{"device_defaults.board_part_number", k.Defaults.PartNumber},
		{"device_defaults.failure", k.Defaults.Failure},
		{"device_defaults.dynamic_metrics", k.Defaults.DynamicMetrics},
		{"device_defaults.thermal.temperature_gpu_c", k.Defaults.Thermal.Temperature},
		{"device_defaults.power.current_draw_mw", k.Defaults.Power.Draw},
		{"device_defaults.platform.chassis_serial_number", k.Defaults.Platform.ChassisSerial},
		{"device_defaults.platform.slot_number", k.Defaults.Platform.Slot},
		{"device_defaults.platform.tray_index", k.Defaults.Platform.TrayIndex},
		{"device_defaults.platform.module_id", k.Defaults.Platform.Module},
		{"nvlink.defaults.state", k.NVLink.Defaults.State},
		{"nvlink.links", k.NVLink.Links},
		{"nvlink.device_links", k.NVLink.DeviceLinks},
	} {
		if not.is != nil {
			return fmt.Errorf("mokka: %s must not be set, because it comes from the state", not.name)
		}
	}
	return nil
}

// braces reports whether a key has a brace that is not part of {gpu}, which means that the placeholder is misspelt.
func braces(key string) bool { return strings.ContainsAny(keyOf("", key), "{}") }

// keyOf returns a key of the GPU file for one GPU.
func keyOf(gpu, key string) string { return strings.ReplaceAll(key, "{gpu}", gpu) }
