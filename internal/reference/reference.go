// SPDX-License-Identifier: Apache-2.0

// Package reference has tests hold docs/reference to the code that it is made from. cuckoo has the same package, so
// what is mended here goes there.
package reference

import (
	"cmp"
	"flag"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"
)

var update = flag.Bool("update", false, "write docs/reference anew")

// Header is the first line of a page.
const Header = "<!-- Generated from the code by make reference. Do not edit. -->\n\n"

// Is fails where a file of docs/reference is not the text, or writes it with -update.
func Is(t *testing.T, name, text string) {
	t.Helper()
	root := "."
	for {
		if _, err := os.Stat(filepath.Join(root, "go.mod")); err == nil {
			break
		}
		if len(root) > 100 {
			t.Fatal("there is no go.mod above")
		}
		root = filepath.Join(root, "..")
	}
	path := filepath.Join(root, "docs", "reference", name)
	if *update {
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil { //nolint:gosec // it is for all to read
			t.Fatal(err)
		}
		return
	}
	if has, err := os.ReadFile(path); err != nil || string(has) != text {
		t.Errorf("docs/reference/%s is not what the code makes (%v): run make reference, and look at what it changes", name, err)
	}
}

// Members is the rows of a table with the members of a struct that a Go file defines, by the names that a tag gives them:
// the name, the kind of value and the comment. One without a comment fails the test.
func Members(t *testing.T, file, name, tag string) string {
	t.Helper()
	parsed, err := parser.ParseFile(token.NewFileSet(), file, nil, parser.ParseComments)
	if err != nil {
		t.Fatal(err)
	}
	types := map[string]ast.Expr{}
	ast.Inspect(parsed, func(n ast.Node) bool {
		if s, ok := n.(*ast.TypeSpec); ok {
			types[s.Name.Name] = s.Type
		}
		return true
	})
	w := walk{t: t, types: types, tag: tag}
	w.members(types[name], "")
	if w.rows.Len() == 0 {
		t.Errorf("%s has no struct %s with members", file, name)
	}
	return w.rows.String()
}

type walk struct {
	t     *testing.T
	types map[string]ast.Expr
	tag   string
	rows  strings.Builder
}

// members tells whether a type is a struct that has some.
func (w *walk) members(of ast.Expr, before string) bool {
	if name, ok := of.(*ast.Ident); ok {
		of = w.types[name.Name]
	}
	s, ok := of.(*ast.StructType)
	if !ok {
		return false
	}
	found := false
	for _, f := range s.Fields.List {
		if f.Tag == nil {
			continue
		}
		tags, err := strconv.Unquote(f.Tag.Value)
		if err != nil {
			w.t.Fatal(err)
		}
		as, _, _ := strings.Cut(reflect.StructTag(tags).Get(w.tag), ",")
		if as == "" {
			continue
		}
		found = true
		at, about := before+as, strings.Join(strings.Fields(f.Doc.Text()), " ")
		var inner walk
		inner.t, inner.types, inner.tag = w.t, w.types, w.tag
		kind := inner.kind(f.Type, at)
		if about == "" && kind != "" {
			w.t.Errorf("%s has no comment that says what it is", at)
		}
		if about != "" {
			fmt.Fprintf(&w.rows, "| `%s` | %s | %s |\n", at, cmp.Or(kind, "object"), about)
		}
		w.rows.WriteString(inner.rows.String())
	}
	return found
}

// kind is what a value is, and tells of the members that it has. It is "" for an object with some, which needs no comment.
func (w *walk) kind(of ast.Expr, at string) string {
	switch of := of.(type) {
	case *ast.StarExpr:
		return w.kind(of.X, at)
	case *ast.ArrayType:
		if w.members(of.Elt, at+"[].") {
			return "list"
		}
		return "list of " + w.kind(of.Elt, at)
	case *ast.MapType, *ast.SelectorExpr: // the latter is JSON as it is
		return "object"
	case *ast.Ident:
		if _, is := w.types[of.Name].(*ast.MapType); is {
			return "object"
		}
		switch of.Name {
		case "bool":
			return "true or false"
		case "string":
			return "text"
		case "int", "uint16", "uint8", "uint64":
			return "number"
		}
	}
	if w.members(of, at+".") {
		return ""
	}
	return "text"
}
