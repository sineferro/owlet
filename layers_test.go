// SPDX-License-Identifier: Apache-2.0

package main

import (
	"go/parser"
	"go/token"
	"io/fs"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
)

const module = "github.com/sineferro/owlet"

// layers lists what each package may import from this module, from the lowest layer up, and which imports give it access to the
// outside. docs/architecture.md explains why.
var layers = map[string][]string{
	"internal/state":     {},
	"internal/mokka":     {"internal/state", "internal/yamlfile"},
	"internal/inventory": {"os/exec"},
	"internal/program":   {},
	"internal/yamlfile":  {},
	"internal/reference": {}, // only for tests
	"internal/command":   {"internal/state", "internal/mokka", "internal/inventory", "internal/program"},
	".":                  {"internal/command", "internal/program"},
}

// guarded are the packages outside this module that a layer may import only if its entry names them.
var guarded = []string{"net/http", "os/exec"}

// crossing returns the rule that an import breaks, or "".
func crossing(from, imported string) string {
	own, inside := strings.CutPrefix(imported, module+"/")
	if !inside {
		i := slices.IndexFunc(guarded, func(g string) bool { return imported == g || strings.HasPrefix(imported, g+"/") })
		if i < 0 {
			return ""
		}
		own = guarded[i]
	}
	if may, known := layers[from]; !known {
		return from + " is in no layer"
	} else if !slices.Contains(may, own) {
		return from + " may not import " + own
	}
	return ""
}

func TestLayers(t *testing.T) {
	seen := map[string]bool{}
	err := filepath.WalkDir(".", func(file string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		// The last two are not in git: build results, and the files that docs/guides/try.md creates.
		aside := strings.HasPrefix(d.Name(), ".") || slices.Contains([]string{"testdata", "local", "run"}, d.Name())
		if d.IsDir() && file != "." && aside {
			return filepath.SkipDir
		}
		if d.IsDir() || !strings.HasSuffix(file, ".go") || strings.HasSuffix(file, "_test.go") {
			return nil
		}
		from := path.Dir(file)
		seen[from] = true
		parsed, err := parser.ParseFile(token.NewFileSet(), file, nil, parser.ImportsOnly)
		if err != nil {
			return err
		}
		for _, i := range parsed.Imports {
			imported, err := strconv.Unquote(i.Path.Value)
			if err != nil {
				return err
			}
			if broken := crossing(from, imported); broken != "" {
				t.Errorf("%s: %s", file, broken)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	for name := range seen {
		if _, known := layers[name]; !known {
			t.Errorf("%s has code and no layer", name)
		}
	}
	for name := range layers {
		if !seen[name] {
			t.Errorf("%s has a layer and no code", name)
		}
	}
}

func TestCrossing(t *testing.T) {
	for _, c := range []struct{ from, imported, want string }{
		{"internal/state", module + "/internal/mokka", "internal/state may not import internal/mokka"},
		{"internal/mokka", "net/http/httptest", "internal/mokka may not import net/http"},
		{"internal/mokka", module + "/internal/reference", "internal/mokka may not import internal/reference"},
		{"internal/new", module + "/internal/state", "internal/new is in no layer"},
		{"internal/command", "net/http", "internal/command may not import net/http"},
		{"internal/command", "os/exec", "internal/command may not import os/exec"},
		{"internal/inventory", "os/exec", ""},
		{"internal/command", "net", ""},
		{"internal/state", "os", ""},
	} {
		if got := crossing(c.from, c.imported); got != c.want {
			t.Errorf("crossing(%q, %q) = %q, want %q", c.from, c.imported, got, c.want)
		}
	}
}
