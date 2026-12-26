// SPDX-License-Identifier: Apache-2.0

package yamlfile

import (
	"encoding/json"
	"strings"
	"testing"
)

// A value that is left for other code to read is returned as JSON, whatever keys it has.
func TestOfJSON(t *testing.T) {
	var v struct {
		APIVersion string          `json:"apiVersion"`
		Kind       string          `json:"kind"`
		Theirs     json.RawMessage `json:"theirs"`
		Wide       int             `json:"wide"`
	}
	err := Read(strings.NewReader(headText+"theirs: {a: [1]}\nwide: 2\n"), 100, tanks, errForm, &v)
	if err != nil || string(v.Theirs) != `{"a":[1]}` || v.Wide != 2 {
		t.Errorf("%+v, %v", v, err)
	}
	err = Read(strings.NewReader(headText+"theirs: {a: [1]}\nwide: x\n"), 100, tanks, errForm, &v)
	if want := "line 4: /wide: text, expected a whole number"; err == nil || !strings.Contains(err.Error(), want) {
		t.Errorf("%v, want %s", err, want)
	}
}

// Mokka's decoder writes 0x1f as 31, and reads on as true.
func TestNumbersInQuotes(t *testing.T) {
	for value, ok := range map[string]bool{"5": false, "1.50": false, "0x1f": false, "on": false, `"0x1f"`: true, "'on'": true} {
		v, err := readTank(headText+"names: ["+value+"]\n", 100)
		if (err == nil) != ok || ok && v.Names[0] != strings.Trim(value, `"'`) {
			t.Errorf("%s: %q, %v", value, v.Names, err)
		}
	}
}
