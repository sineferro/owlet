// SPDX-License-Identifier: Apache-2.0

package main

import (
	"errors"
	"go/ast"
	"go/constant"
	"go/importer"
	"go/parser"
	"go/token"
	"go/types"
	"maps"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/sineferro/owlet/internal/command"
	"github.com/sineferro/owlet/internal/program"
)

var (
	link    = regexp.MustCompile(`\]\(([^)\s]+)\)`)
	heading = regexp.MustCompile(`(?m)^#+ (.+)$`)
	fenced  = regexp.MustCompile("(?ms)^```.*?^```$")
	inline  = regexp.MustCompile("`[^`\n]*`")
	dropped = regexp.MustCompile(`[^a-z0-9 _-]`)
)

// tree returns every file that git tracks or would track.
func tree(t *testing.T) []string {
	t.Helper()
	out, err := exec.CommandContext(t.Context(), "git", "ls-files", "--cached", "--others", "--exclude-standard").Output()
	if err != nil {
		t.Skip("not in a repository: ", err)
	}
	return strings.Fields(string(out))
}

// pages returns the text of every page.
func pages(t *testing.T) map[string]string {
	t.Helper()
	all := map[string]string{}
	for _, file := range tree(t) {
		if !strings.HasSuffix(file, ".md") {
			continue
		}
		if text, err := os.ReadFile(file); err == nil {
			all[file] = string(text)
		} else if !os.IsNotExist(err) {
			t.Fatal(err)
		}
	}
	if len(all) < 15 {
		t.Fatalf("only %d pages", len(all))
	}
	return all
}

// anchors returns the names that GitHub gives to the headings of a page.
func anchors(text string) (all []string) {
	for _, h := range heading.FindAllStringSubmatch(fenced.ReplaceAllString(text, ""), -1) {
		all = append(all, strings.ReplaceAll(dropped.ReplaceAllString(strings.ToLower(h[1]), ""), " ", "-"))
	}
	return all
}

func TestLinksLeadSomewhere(t *testing.T) {
	all := pages(t)
	for page, text := range all {
		for _, m := range link.FindAllStringSubmatch(inline.ReplaceAllString(fenced.ReplaceAllString(text, ""), ""), -1) {
			if strings.Contains(m[1], ":") {
				continue
			}
			file, anchor, _ := strings.Cut(m[1], "#")
			target := page
			if file != "" {
				target = path.Join(path.Dir(page), file)
			}
			if _, err := os.Stat(target); err != nil {
				t.Errorf("%s: %v", page, err)
			} else if anchor != "" && !slices.Contains(anchors(all[target]), anchor) {
				t.Errorf("%s: %s has no heading %q", page, target, anchor)
			}
		}
	}
}

// code returns everything that a page shows as code, each piece on its own line.
func code(text string) string {
	blocks := fenced.FindAllString(text, -1)
	spans := inline.FindAllString(fenced.ReplaceAllString(text, ""), -1)
	return strings.ReplaceAll(strings.Join(append(blocks, spans...), "\n"), "`", "")
}

// declared returns the names of the tests, and the constants as package.name.
func declared(t *testing.T) map[string]bool {
	t.Helper()
	all := map[string]bool{}
	for _, file := range tree(t) {
		if !strings.HasSuffix(file, ".go") {
			continue
		}
		parsed, err := parser.ParseFile(token.NewFileSet(), file, nil, parser.SkipObjectResolution)
		if os.IsNotExist(err) {
			continue
		} else if err != nil {
			t.Fatal(err)
		}
		for _, d := range parsed.Decls {
			switch d := d.(type) {
			case *ast.FuncDecl:
				all[d.Name.Name] = true
			case *ast.GenDecl:
				for _, s := range d.Specs {
					if v, ok := s.(*ast.ValueSpec); ok && d.Tok == token.CONST {
						for _, id := range v.Names {
							all[parsed.Name.Name+"."+id.Name] = true
						}
					}
				}
			}
		}
	}
	return all
}

// Every file, test, make target, command and constant that a page names has to exist.
func TestThePagesNameWhatIsThere(t *testing.T) {
	made, err := os.ReadFile("Makefile")
	if err != nil {
		t.Fatal(err)
	}
	targets := map[string]bool{}
	for _, m := range regexp.MustCompile(`(?m)^([a-z-]+):`).FindAllStringSubmatch(string(made), -1) {
		targets[m[1]] = true
	}
	commands := map[string]bool{}
	for _, c := range program.All(command.New()) {
		commands[c.CommandPath()] = true
	}
	there := declared(t)
	// The name of a file at the root has an extension. Any other path starts with a directory of the root.
	dirs := map[string]bool{}
	for _, file := range tree(t) {
		if dir, _, below := strings.Cut(file, "/"); below {
			dirs[dir] = true
		}
	}
	exists := func(name string) bool { _, err := os.Stat(name); return err == nil }
	kinds := map[string]struct {
		pattern *regexp.Regexp
		is      func(name string) bool
	}{
		"file": {regexp.MustCompile(`(?m)^((?:[.a-z0-9_-]+/)+[\w./-]*|[\w-]+\.(?:go|mod|sum))$`), func(name string) bool {
			dir, _, below := strings.Cut(name, "/")
			return exists(name) || below && !dirs[dir] || name == "x.go" || name == "x_test.go"
		}},
		"workflow": {regexp.MustCompile(`(?m)^(\w+\.yml)$`), func(name string) bool {
			return exists(".github/workflows/" + name)
		}},
		"test": {regexp.MustCompile(`\b((?:Test|Fuzz)[A-Z]\w+)`), func(name string) bool {
			return there[name] || name == "TestName"
		}},
		"target":  {regexp.MustCompile(`(?m)^make ([a-z-]+)`), func(name string) bool { return targets[name] }},
		"command": {regexp.MustCompile(`(?m)^(?:\./)?(owlet [a-z]+)`), func(name string) bool { return commands[name] }},
		"constant": {regexp.MustCompile(`(?m)^((?:command|inventory|mokka|state)\.[a-z]\w+)$`),
			func(name string) bool { return there[name] || strings.HasSuffix(name, ".yml") }},
	}
	all := pages(t)
	for _, kind := range slices.Sorted(maps.Keys(kinds)) {
		k, found := kinds[kind], 0
		for page, text := range all {
			for _, m := range k.pattern.FindAllStringSubmatch(code(text), -1) {
				if found++; !k.is(m[1]) {
					t.Errorf("%s: there is no %s %s", page, kind, m[1])
				}
			}
		}
		if found == 0 {
			t.Errorf("the pages name no %s, so nothing was looked for", kind)
		}
	}
}

// bounds returns the constants that docs/bounds.md can name, with their values from the source, as text.
func bounds(t *testing.T) map[string]string {
	t.Helper()
	all := map[string]string{}
	for _, name := range []string{"command", "inventory", "mokka", "state"} {
		files, err := filepath.Glob("internal/" + name + "/*.go")
		if err != nil {
			t.Fatal(err)
		}
		fset, parsed := token.NewFileSet(), []*ast.File{}
		for _, file := range files {
			if f, err := parser.ParseFile(fset, file, nil, 0); err == nil && !strings.HasSuffix(file, "_test.go") {
				parsed = append(parsed, f)
			}
		}
		// The checker can resolve only the import time, which is all that a limit uses. The errors come from the other imports.
		conf := types.Config{Importer: onlyTime{importer.ForCompiler(fset, "source", nil)}, Error: func(error) {}}
		pkg, _ := conf.Check(name, fset, parsed, nil)
		for _, id := range pkg.Scope().Names() {
			c, ok := pkg.Scope().Lookup(id).(*types.Const)
			if !ok || c.Val().Kind() != constant.Int {
				continue
			}
			n, _ := constant.Int64Val(c.Val())
			says := strconv.FormatInt(n, 10)
			switch {
			case c.Type().String() == "time.Duration":
				says = strings.NewReplacer("1m0s", "1 minute", "5m0s", "5 minutes", "ms", " ms", "s", " s").
					Replace(time.Duration(n).String())
			case strings.HasSuffix(id, "Room"):
				says = strconv.FormatInt(n-1, 10) + " characters"
			case n > 0 && n%(1<<20) == 0:
				says = strconv.FormatInt(n>>20, 10) + " MiB"
			}
			all[name+"."+id] = says
		}
	}
	return all
}

type onlyTime struct{ types.Importer }

func (i onlyTime) Import(path string) (*types.Package, error) {
	if path != "time" {
		return nil, errors.New("not looked for")
	}
	return i.Importer.Import(path)
}

func TestTheBoundsAreThoseOfTheCode(t *testing.T) {
	text, err := os.ReadFile("docs/bounds.md")
	if err != nil {
		t.Fatal(err)
	}
	is := bounds(t)
	rows := regexp.MustCompile("(?m)^\\|[^|]*\\|([^|]*)\\| `(\\w+\\.\\w+)` \\|").FindAllStringSubmatch(string(text), -1)
	for _, row := range rows {
		if says := is[row[2]]; says == "" || !regexp.MustCompile(`\b`+says+`\b`).MatchString(row[1]) {
			t.Errorf("%s is %q, and the page says%s", row[2], says, row[1])
		}
	}
	if len(rows) < 10 {
		t.Errorf("only %d limits", len(rows))
	}
}

// Prose is wrapped so that a diff shows only the lines that changed. Tables cannot be wrapped, and generated pages are not.
func TestThePagesArePlain(t *testing.T) {
	for page, text := range pages(t) {
		generated := path.Dir(page) == "docs/reference" && filepath.Base(page) != "glossary.md"
		for i, line := range strings.Split(text, "\n") {
			if len(line) > 130 && !generated && line[0] != '|' {
				t.Errorf("%s:%d has %d columns", page, i+1, len(line))
			}
			if strings.ContainsFunc(line, func(r rune) bool { return r > '~' }) {
				t.Errorf("%s:%d is not plain ASCII", page, i+1)
			}
		}
	}
}
