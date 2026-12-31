// SPDX-License-Identifier: Apache-2.0

package mokka

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/sineferro/owlet/internal/state"
)

// These types cover only the parts of Mokka's formats that owlet writes. Mokka's own types depend on the NVML client, which needs
// cgo, and only the patch in third-party adds a field for a link that is down. The tests read the output with Mokka's own code.

type device struct {
	Index      int    `json:"index"`
	UUID       uuid   `json:"uuid,omitempty"`
	Serial     string `json:"serial,omitempty"`
	PartNumber string `json:"board_part_number,omitempty"`
	PCI        *pci   `json:"pci,omitempty"`
}

// uuid and guid hold the bare digits. They are written with the prefix that Mokka expects.
type (
	uuid string
	guid string
)

func (u uuid) MarshalText() ([]byte, error) { return []byte("GPU-" + u), nil }
func (g guid) MarshalText() ([]byte, error) { return []byte("0x" + g), nil }

type pci struct {
	BusID string `json:"bus_id"`
}

type place struct {
	ChassisSerial string `json:"chassis_serial_number,omitempty"`
	Slot          *uint8 `json:"slot_number,omitempty"`
	TrayIndex     *uint8 `json:"tray_index,omitempty"`
	Module        *uint8 `json:"module_id,omitempty"`
	FabricGUID    guid   `json:"gpu_fabric_guid,omitempty"`
}

type deviceLinks struct {
	Index int `json:"index"`
	// Links is written even if it is empty: without a list, Mokka gives the GPU every link, and shows them as up.
	Links []deviceLink `json:"links"`
}

type deviceLink struct {
	Link             int    `json:"link"`
	RemoteDeviceType string `json:"remote_device_type,omitempty"`
	RemotePCIBusID   string `json:"remote_pci_bus_id,omitempty"`
}

type overrides struct {
	Version int                 `json:"version"`
	Devices map[string]override `json:"devices"`
}

// override is the current state of a GPU. A null clears the previous value, so that a repaired GPU is healthy again, and a GPU
// with an unknown temperature or place shows none. Mokka would otherwise report 0.
type override struct {
	Place    *place   `json:"platform"`
	Thermal  *thermal `json:"thermal"`
	Power    *power   `json:"power"`
	Throttle throttle `json:"clocks_throttle_reasons"`
	LinkDown []int    `json:"nvlink_down"`
	Failure  *failure `json:"failure"`
}

type thermal struct {
	Temperature int32 `json:"temperature_gpu_c"`
}

type power struct {
	Draw int32 `json:"current_draw_mw"`
}

type throttle struct {
	Software        bool `json:"sw_thermal_slowdown"`
	Hardware        bool `json:"hw_slowdown"`
	HardwareThermal bool `json:"hw_thermal_slowdown"`
}

type failure struct {
	Mode string `json:"mode"`
	Xid  xid    `json:"xid"`
}

type xid struct {
	Code int `json:"code"`
}

const (
	lost        = "lost"
	memoryError = "memory-error"
)

// The size of the text buffers in NVML, including the null byte at the end.
const (
	serialRoom        = 30 // NVML_DEVICE_SERIAL_BUFFER_SIZE
	partNumberRoom    = 80 // NVML_DEVICE_PART_NUMBER_BUFFER_SIZE
	chassisSerialRoom = 16 // nvmlPlatformInfo_t's chassisSerialNumber
)

// failures are the ways in which a failed GPU can be shown.
var failures = map[string]*failure{
	lost:        {Mode: "lost", Xid: xid{79}},
	memoryError: {Mode: "ecc_uncorrectable", Xid: xid{95}},
}

var (
	uuidForm = regexp.MustCompile(`^(?:gpu-)?([0-9a-f]{8}(?:-[0-9a-f]{4}){3}-[0-9a-f]{12})$`)
	pciForm  = regexp.MustCompile(`^(?:0000)?([0-9a-f]{4}:[0-9a-f]{2}:[01][0-9a-f]\.[0-7])$`)
	guidForm = regexp.MustCompile(`^(?:0x)?([0-9a-f]{1,16})$`)
)

// Files holds the content of Mokka's files for one state of a machine. It is JSON, which is also valid YAML.
type Files struct {
	Config, Overrides []byte
	// Amiss explains what is shown although the state does not provide it properly, by key or by GPU.
	Amiss map[string]string
	// Mistakes lists the errors in the GPU file that the state reveals.
	Mistakes []string
}

// Files creates the content of Mokka's files for a machine. If Mokka cannot use a file, it only prints a line on stderr, and then
// shows no GPUs or healthy ones. So whatever Mokka would refuse is an error here.
func (g *GPUs) Files(m state.Machine) (Files, error) {
	devices := make([]device, len(g.Names))
	links := make([]deviceLinks, len(g.Names))
	live := overrides{Version: 1, Devices: map[string]override{}}
	amiss := map[string]string{}
	var errs []error
	for i, gpu := range g.Names {
		r := &reading{m: m, gpu: gpu, amiss: amiss}
		devices[i] = g.device(r, i)
		links[i], live.Devices[strconv.Itoa(i)] = g.links(i), g.override(r)
		errs = append(errs, r.errs...)
	}
	if err := errors.Join(append(errs, g.unique(devices, live))...); err != nil {
		return Files{}, err
	}
	all, nvlink := open(g.base), open(g.nvlink)
	nvlink["device_links"] = links
	all["devices"], all["nvlink"] = devices, nvlink
	config, err := json.Marshal(all)
	if err != nil {
		return Files{}, err
	}
	b, err := json.Marshal(live)
	return Files{config, b, amiss, g.mistakes(m, live)}, err
}

// mistakes finds names and keys that the state should have, but does not. tyto leaves out what it cannot read, such as the
// temperature of a part without power, and what a platform does not have, such as a serial number. So a key counts as wrong only
// if the state has other readings of the same GPU, and only readings and links are checked.
func (g *GPUs) mistakes(m state.Machine, live overrides) (all []string) {
	var unsent []string
	for i, gpu := range g.Names {
		has := func(key string) bool { _, is := m[keyOf(gpu, key)]; return is }
		named := func(key string) bool { return strings.Contains(key, gpu) }
		if !slices.ContainsFunc(slices.Collect(maps.Keys(m)), named) {
			all = append(all, "the simulator sends nothing about "+gpu+": check the name in the GPU file")
			continue
		}
		wanted := []string{g.Keys.Temperature, g.Keys.Power, g.Keys.Module}
		if live.Devices[strconv.Itoa(i)].Failure == failures[lost] || !slices.ContainsFunc(wanted, has) {
			continue
		}
		wanted = append(wanted, g.Keys.Slot, g.Keys.TrayIndex)
		for _, l := range g.Links {
			wanted = append(wanted, l.WidthKey)
		}
		for _, key := range wanted {
			if key != "" && !has(key) {
				unsent = append(unsent, keyOf(gpu, key))
			}
		}
	}
	if slices.Sort(unsent); len(unsent) > 0 {
		all = append(all, "the simulator does not send "+strings.Join(slices.Compact(unsent), ", ")+
			": check the spelling in the GPU file")
	}
	return all
}

// open returns a copy of an object, to which more members can be added.
func open(object map[string]json.RawMessage) map[string]any {
	all := map[string]any{}
	for name, value := range object {
		all[name] = value
	}
	return all
}

func (g *GPUs) device(r *reading, i int) device {
	d := device{Index: i, Serial: r.name(g.Keys.SerialNumber, serialRoom),
		PartNumber: r.name(g.Keys.PartNumber, partNumberRoom)}
	if id := r.form(g.Keys.UUID, uuidForm, "a UUID"); id != "" {
		d.UUID = uuid(id)
	} else {
		r.amiss[r.gpu+"'s UUID"] = "is not known, so Mokka makes up a different one for each program"
	}
	if address := r.form(g.Keys.PCIAddress, pciForm, "a PCI address"); address != "" {
		d.PCI = &pci{address}
	} else {
		r.amiss[r.gpu+"'s PCI address"] = "is not known, so Mokka shows " + madeUp(i)
	}
	return d
}

// madeUp returns the PCI address that Mokka makes up for the GPU at an index.
func madeUp(i int) string { return fmt.Sprintf("0000:%02x:00.0", i) }

func (g *GPUs) place(r *reading) *place {
	at := place{ChassisSerial: r.name(g.Keys.ChassisSerialNumber, chassisSerialRoom), Slot: r.small(g.Keys.Slot),
		TrayIndex: r.small(g.Keys.TrayIndex), Module: r.small(g.Keys.Module)}
	if id := r.form(g.Keys.FabricGUID, guidForm, "a GUID of 64 bits in hexadecimal"); id != "" {
		at.FabricGUID = guid(id)
	}
	if at == (place{}) {
		return nil
	}
	return &at
}

// links lists every link of a GPU, even those with an unknown state: a program reads the list only once, and they may come up
// later.
func (g *GPUs) links(i int) deviceLinks {
	all := deviceLinks{Index: i, Links: []deviceLink{}}
	for n, l := range g.Links {
		all.Links = append(all.Links, deviceLink{n, l.RemoteDeviceType, l.RemotePCIAddress})
	}
	return all
}

func (g *GPUs) override(r *reading) override {
	o := override{Place: g.place(r), LinkDown: []int{}, Failure: g.failure(r)}
	if t, ok := r.measured(g.Keys.Temperature, 1); ok {
		o.Thermal = &thermal{t}
		limits := g.known.Defaults.Thermal
		o.Throttle.Hardware = limits.Slowdown > 0 && t >= limits.Slowdown
		o.Throttle.Software = o.Throttle.Hardware || limits.MaxOperating > 0 && t > limits.MaxOperating
		o.Throttle.HardwareThermal = o.Throttle.Hardware
	}
	if w, ok := r.measured(g.Keys.Power, 1000); ok {
		o.Power = &power{w}
	}
	for n, l := range g.Links {
		if width, ok := r.measured(l.WidthKey, 1); !ok || width == 0 {
			o.LinkDown = append(o.LinkDown, n)
		}
	}
	return o
}

func (g *GPUs) failure(r *reading) *failure {
	health := r.word(g.Keys.Health, "health", healthOK, healthWarning, healthCritical) // NVML cannot express a warning
	powered := r.word(g.Keys.PowerState, "power state", powerOff, poweringOn, powerOn, poweringOff)
	shows := map[string]bool{}
	for key, as := range g.Faults {
		shows[as] = shows[as] || r.has(key)
	}
	switch {
	case shows[lost], powered != "" && powered != powerOn:
		return failures[lost]
	case shows[memoryError], health == healthCritical: // "critical" does not say what is wrong, so this is a stand-in
		return failures[memoryError]
	}
	return nil
}

// unique refuses GPUs that Mokka could not tell apart.
func (g *GPUs) unique(devices []device, live overrides) error {
	has := map[string]string{}
	var errs []error
	claim := func(who, what, value, shown string) {
		if other := has[what+value]; other != "" && value != "" {
			errs = append(errs, fmt.Errorf("%w: %s and %s have the same %s %s", ErrValue, other, who, what, shown))
		}
		has[what+value] = who
	}
	for _, s := range g.known.NVLink.Switches {
		at := strings.ToLower(s.BDF)
		claim("a switch", "PCI address", at, at)
	}
	for i, d := range devices {
		gpu := g.Names[i]
		if d.UUID != "" {
			// Mokka uses the fourth group for the numbers of GPU instances.
			claim(gpu, "UUID (ignoring its fourth group)", string(d.UUID[:19]+d.UUID[23:]), "GPU-"+string(d.UUID))
		}
		if d.PCI != nil {
			claim(gpu, "PCI address", d.PCI.BusID, d.PCI.BusID)
		} else {
			claim(gpu+" (whose address is made up)", "PCI address", madeUp(i), madeUp(i))
		}
		if at := live.Devices[strconv.Itoa(i)].Place; at != nil && at.FabricGUID != "" {
			claim(gpu, "fabric GUID", fmt.Sprintf("%016s", at.FabricGUID), "0x"+string(at.FabricGUID))
		}
	}
	return errors.Join(errs...)
}
