// SPDX-License-Identifier: Apache-2.0

package mokka

import (
	"errors"
	"fmt"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/sineferro/owlet/internal/state"
)

// The constants below are everything that this program assumes about the values of the state. A value that cannot be read now,
// such as one of a part without power, is missing, but the serial number stays when a part is removed. A fault has a key for as
// long as it lasts, whatever its value. Health and power states are words.
const (
	healthOK       = "ok"
	healthWarning  = "warning"
	healthCritical = "critical"

	powerOff    = "off"
	poweringOn  = "powering-on"
	powerOn     = "on"
	poweringOff = "powering-off"
)

// ErrValue is an invalid UUID, PCI address or fabric GUID, or one that two GPUs share.
var ErrValue = errors.New("invalid value")

// reading reads the facts about one GPU and collects what is wrong with them. errs is for the values that identify a GPU. amiss
// is for everything that is shown nevertheless: values that count as unknown, by key, and what Mokka makes up.
type reading struct {
	m     state.Machine
	gpu   string
	errs  []error
	amiss map[string]string
}

func (r *reading) wrong(key, why string) {
	r.errs = append(r.errs, fmt.Errorf("%w: %s %s", ErrValue, keyOf(r.gpu, key), why))
}

func (r *reading) unusable(key, why string) {
	r.amiss[keyOf(r.gpu, key)] = why + ", so it is reported as unknown"
}

func (r *reading) has(key string) bool {
	_, is := r.m[keyOf(r.gpu, key)]
	return is
}

// value returns a value, or "" if there is none, or if the GPU file has no key for that fact.
func (r *reading) value(key string) string {
	if key == "" {
		return ""
	}
	return r.m[keyOf(r.gpu, key)]
}

// name returns a text that fits into an NVML buffer of size room, including the null byte at the end.
func (r *reading) name(key string, room int) string {
	s := r.value(key)
	if strings.ContainsFunc(s, func(c rune) bool { return c < ' ' || c > '~' }) {
		r.unusable(key, "has characters that are not printable ASCII")
		return ""
	}
	if len(s) >= room {
		r.unusable(key, fmt.Sprintf("is longer than %d characters", room-1))
		return ""
	}
	return s
}

// form returns the part of a value that a pattern captures, in lower case.
func (r *reading) form(key string, pattern *regexp.Regexp, what string) string {
	s := strings.ToLower(r.value(key))
	if s == "" {
		return ""
	}
	m := pattern.FindStringSubmatch(s)
	if m == nil {
		r.wrong(key, "is not "+what)
		return ""
	}
	return m[1]
}

func (r *reading) small(key string) *uint8 {
	s := r.value(key)
	if s == "" {
		return nil
	}
	n, err := strconv.ParseUint(s, 10, 8)
	if err != nil {
		r.unusable(key, "is not a number from 0 to 255")
		return nil
	}
	small := uint8(n)
	return &small
}

// measured returns a number, and whether there is one. NVML uses whole numbers from 0 on. With a scale of 1000 they are
// thousandths.
func (r *reading) measured(key string, scale float64) (int32, bool) {
	s := r.value(key)
	if s == "" {
		return 0, false
	}
	f, err := strconv.ParseFloat(s, 64)
	f = math.Round(f * scale)
	if err != nil || !(f >= 0 && f <= math.MaxInt32) {
		r.unusable(key, "is not a number that NVML can show")
		return 0, false
	}
	return int32(f), true
}

// word returns one of the given words, or "" if the value is unknown.
func (r *reading) word(key, what string, words ...string) string {
	s := r.value(key)
	if s != "" && !slices.Contains(words, s) {
		r.unusable(key, "is not a "+what)
		return ""
	}
	return s
}
