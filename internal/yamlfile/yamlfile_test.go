// SPDX-License-Identifier: Apache-2.0

package yamlfile

import (
	"errors"
	"io"
	"slices"
	"strings"
	"testing"
	"testing/iotest"
)

var (
	errForm = errors.New("not a tank")
	tanks   = Head{"zoo/v1", "Tank"}
)

type tank struct {
	APIVersion string          `yaml:"apiVersion" json:"apiVersion"`
	Kind       string          `yaml:"kind" json:"kind"`
	Litres     int             `yaml:"litres" json:"litres"`
	Small      uint8           `yaml:"small" json:"small"`
	Names      []string        `yaml:"names" json:"names"`
	Fish       map[string]fish `yaml:"fish" json:"fish"`
}

type fish struct {
	Fins *int `yaml:"fins" json:"fins"`
	Fed  bool `yaml:"fed" json:"fed"`
}

const headText = "apiVersion: zoo/v1\nkind: Tank\n"

func readTank(text string, most int) (*tank, error) {
	v := &tank{Litres: 7}
	return v, Read(strings.NewReader(text), most, tanks, errForm, v)
}

func TestRead(t *testing.T) {
	v, err := readTank(headText+"fish: {a: {fins: 3}}\nnames: [x]\n", 100)
	if err != nil || v.Litres != 7 || *v.Fish["a"].Fins != 3 || v.Names[0] != "x" {
		t.Errorf("%+v, %v", v, err)
	}
	if _, err := readTank(headText+"one: &a {fed: true}", len(headText)+18); !errors.Is(err, ErrBytes) {
		t.Error(err)
	}
	v, err = readTank(headText+"names: ['false', \"true\", '5', a5]\n", 100)
	if err != nil || !slices.Equal(v.Names, []string{"false", "true", "5", "a5"}) {
		t.Errorf("%+v, %v", v, err)
	}
	broken := errors.New("broken")
	if err := Read(iotest.ErrReader(broken), 9, tanks, errForm, new(tank)); err != broken {
		t.Error(err)
	}
}

func TestRefused(t *testing.T) {
	const head = "the valid keys are "
	for _, c := range []struct {
		text string
		kind error
		says string
	}{
		{"", ErrEmpty, "holds no document"},
		{"# a word\n", ErrEmpty, "holds no document"},
		{headText + "---\n{", ErrDocuments, "holds more than one document"},
		{headText + "litres: [\n", ErrSyntax, "is not YAML: line "},
		{"zz: 1\n", ErrVersion, "has an unknown version: /apiVersion: missing, expected zoo/v1"},
		{"apiVersion:\n", ErrVersion, "has an unknown version: /apiVersion: missing, expected zoo/v1"},
		{"kind: Lion\nzz: 1\napiVersion: zoo/v2\n", ErrVersion,
			`has an unknown version: line 3: /apiVersion: "zoo/v2", expected zoo/v1`},
		{"apiVersion: [a]\n", ErrVersion, "has an unknown version: line 1: /apiVersion: a list, expected zoo/v1"},
		{"apiVersion: zoo/v1\nzz: 1\n", ErrKind, "has the wrong kind: /kind: missing, expected Tank"},
		{"apiVersion: zoo/v1\nzz: 1\nkind: Lion\n", ErrKind, `has the wrong kind: line 3: /kind: "Lion", expected Tank`},
		{"- a\n", ErrType, "has a value of the wrong type: line 1: a list, expected a mapping of keys to values"},
		{headText + "zz: 1\n", ErrUnknown,
			"has an unknown field: line 3: /zz: " + head + "apiVersion, fish, kind, litres, names, small"},
		{headText + "fish:\n  a/b:\n    fans: 1\n", ErrUnknown,
			"has an unknown field: line 5: /fish/a~1b/fans: " + head + "fed, fins"},
		{headText + "litres: 1\nlitres: 2\n", ErrTwice, "has a duplicate key: line 4: /litres: it is on line 3 too"},
		{headText + "fish: {a: {}, a: {}}\n", ErrTwice, "has a duplicate key: line 3: /fish/a: it is on line 3 too"},
		{headText + "litres: many\n", ErrType,
			"has a value of the wrong type: line 3: /litres: text, expected a whole number that is not too large"},
		{headText + "small: 256\n", ErrType, "line 3: /small: a number, expected a whole number that is not too large"},
		{headText + "names:\n- a\n- {b: c}\n", ErrType, "line 5: /names/1: a mapping, expected text"},
		{headText + "names: a\n", ErrType, "line 3: /names: text, expected a list"},
		{headText + "fish: [a]\n", ErrType, "line 3: /fish: a list, expected a mapping of keys to values"},
		{headText + "fish: {a: {fed: 3}}\n", ErrType, "line 3: /fish/a/fed: a number, expected true or false"},
		{headText + "names: [a, false]\n", ErrType, "line 3: /names/1: false must be in quotes to be text"},
		{headText + "names: [&a true, *a]\n", ErrType, "line 3: /names/0: true must be in quotes to be text"},
		{headText + "litres: 1.5\n", ErrType, "line 3: /litres: a number, expected a whole number that is not too large"},
		{headText + "small: 1.0\n", ErrType, "line 3: /small: a number, expected a whole number that is not too large"},
		{headText + "fish: {a: {fins: 1e1}}\n", ErrType, "line 3: /fish/a/fins: a number, expected a whole number"},
	} {
		_, err := readTank(c.text, 1000)
		if !errors.Is(err, c.kind) || !errors.Is(err, errForm) || !strings.Contains(err.Error(), c.says) {
			t.Errorf("%q: %v, want %s", c.text, err, c.says)
		}
	}
}

func TestAt(t *testing.T) {
	_, err := readTank("", 1)
	for want, err := range map[string]error{"a.yaml holds no document": err, "a.yaml: EOF": io.EOF,
		"a.yaml: b.yaml holds no document": At("b.yaml", err)} {
		if got := At("a.yaml", err); got.Error() != want {
			t.Errorf("%v, want %s", got, want)
		}
	}
}

func FuzzRead(f *testing.F) {
	for _, text := range []string{"", headText, headText + "fish: {a: {fins: x}}", headText + "fish: &a {<<: *a, b: *a}",
		headText + "names: [&a b, *a]", "a: *b", headText + "? [a]\n: b"} {
		f.Add(text)
	}
	f.Fuzz(func(t *testing.T, text string) {
		_, err := readTank(text, 1<<16)
		if err != nil && (!errors.Is(err, errForm) || strings.Contains(err.Error(), "yamlfile.")) {
			t.Error(err)
		}
	})
}
