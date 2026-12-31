// SPDX-License-Identifier: Apache-2.0

package mokka

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/sineferro/libhootl/files/yamlfile"
)

const headText = "apiVersion: " + apiVersion + "\nkind: " + kind + "\n"

func decoded(text string, v any) error {
	return decoder.Read(strings.NewReader(text), maxBytes, yamlfile.Head{Version: apiVersion, Kind: kind}, errGPUs, v)
}

// A value that is left for other code to read is returned as JSON, whatever keys it has.
func TestOfJSON(t *testing.T) {
	var v struct {
		APIVersion string          `json:"apiVersion"`
		Kind       string          `json:"kind"`
		Theirs     json.RawMessage `json:"theirs"`
		Wide       int             `json:"wide"`
	}
	err := decoded(headText+"theirs: {a: [1]}\nwide: 2\n", &v)
	if err != nil || string(v.Theirs) != `{"a":[1]}` || v.Wide != 2 {
		t.Errorf("%+v, %v", v, err)
	}
	err = decoded(headText+"theirs: {a: [1]}\nwide: x\n", &v)
	if want := "line 4: /wide: text, expected a whole number"; err == nil || !strings.Contains(err.Error(), want) {
		t.Errorf("%v, want %s", err, want)
	}
}

// Mokka's decoder writes 0x1f as 31, and reads on as true.
func TestNumbersInQuotes(t *testing.T) {
	for value, ok := range map[string]bool{"5": false, "1.50": false, "0x1f": false, "on": false, `"0x1f"`: true, "'on'": true} {
		var v GPUs
		err := decoded(headText+"gpus: ["+value+"]\n", &v)
		if (err == nil) != ok || ok && v.Names[0] != strings.Trim(value, `"'`) {
			t.Errorf("%s: %q, %v", value, v.Names, err)
		}
	}
}

// Whatever is in the file, what is wrong with it is said as such, and never in the words of the package json.
func FuzzDecoder(f *testing.F) {
	for _, text := range []string{"", headText, headText + "gpus: [a, 0x1f]", headText + "keys: &a {<<: *a, uuid: *a}",
		headText + "mokka: {a: [1]}\nnvlink: x", headText + "gpus: a",
		headText + "mokka.a: 1\n", "a: *b", headText + "? [a]\n: b"} {
		f.Add(text)
	}
	f.Fuzz(func(t *testing.T, text string) {
		err := decoded(text, &GPUs{})
		if err != nil && (!errors.Is(err, errGPUs) || strings.Contains(err.Error(), "cannot unmarshal")) {
			t.Error(err)
		}
	})
}
