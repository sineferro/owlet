// SPDX-License-Identifier: Apache-2.0

// Package yamlfile reads the YAML files that people write for a program, and says what is wrong with one in words for them.
// It imports nothing of this module.
package yamlfile

import (
	"bytes"
	"cmp"
	"encoding"
	"errors"
	"fmt"
	"io"
	"maps"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"go.yaml.in/yaml/v3"
)

// What can be wrong with a file. Its path goes before these words.
var (
	ErrBytes     = errors.New("is too large")
	ErrSyntax    = errors.New("is not YAML")
	ErrEmpty     = errors.New("holds no document")
	ErrDocuments = errors.New("holds more than one document")
	ErrVersion   = errors.New("has an unknown version")
	ErrKind      = errors.New("has the wrong kind")
	ErrUnknown   = errors.New("has an unknown field")
	ErrTwice     = errors.New("has a duplicate key")
	ErrType      = errors.New("has a value of the wrong type")
)

// Error is what is wrong with a file, and where.
type Error struct {
	Kind error  // one of those above
	Form error  // what the program calls a file that is wrong, for errors.Is, or nil. It is not said
	Line int    // 0 for no line
	At   string // the place, as /hosts/a, "" for none
	Why  string
}

func (e *Error) Error() string {
	says := e.Kind.Error()
	if e.Line > 0 {
		says += ": line " + strconv.Itoa(e.Line)
	}
	for _, more := range []string{e.At, e.Why} {
		if more != "" {
			says += ": " + more
		}
	}
	return says
}

// Unwrap is for errors.Is.
func (e *Error) Unwrap() []error {
	if e.Form == nil {
		return []error{e.Kind}
	}
	return []error{e.Kind, e.Form}
}

// At is an error of the file at a path, with the path before it.
func At(path string, err error) error {
	if _, is := err.(*Error); is {
		return fmt.Errorf("%s %w", path, err)
	}
	return fmt.Errorf("%s: %w", path, err)
}

// Head is what a file is of, by its apiVersion and its kind.
type Head struct{ Version, Kind string }

// Read reads a file of at most most bytes into v, a pointer to a struct, which keeps what the file does not say. What is wrong
// with the file is an *Error of that form; any other error is r's. The head is looked at before all else.
func Read(r io.Reader, most int, head Head, form error, v any) error {
	text, err := io.ReadAll(io.LimitReader(r, int64(most)+1))
	if err != nil {
		return err
	}
	var e *Error
	if len(text) > most {
		e = &Error{Kind: ErrBytes, Why: fmt.Sprintf("the limit is %d bytes", most)}
	} else {
		e = read(text, head, v)
	}
	if e == nil {
		return nil
	}
	e.Form = form
	return e
}

func read(text []byte, head Head, v any) *Error {
	var doc yaml.Node
	d := yaml.NewDecoder(bytes.NewReader(text))
	if err := d.Decode(&doc); err == io.EOF {
		return &Error{Kind: ErrEmpty}
	} else if err != nil {
		return said(ErrSyntax, 0, err)
	}
	if d.Decode(new(yaml.Node)) != io.EOF {
		return &Error{Kind: ErrDocuments}
	}
	root := doc.Content[0]
	if e := head.check(root); e != nil {
		return e
	}
	w := walk{seen: map[visit]bool{}}
	if e := w.keys(reflect.TypeOf(v).Elem(), root, ""); e != nil {
		return e
	}
	err := decode(text, root, v)
	if err == nil {
		return nil
	}
	w = walk{seen: map[visit]bool{}, values: true}
	if e := w.keys(reflect.TypeOf(v).Elem(), root, ""); e != nil {
		return e
	}
	if _, is := errors.AsType[*yaml.TypeError](err); is {
		return &Error{Kind: ErrType}
	}
	return said(ErrType, 0, err)
}

// check looks at the head alone, as a file of another version or kind may have other keys.
func (h Head) check(root *yaml.Node) *Error {
	if root.Kind != yaml.MappingNode && !null(root) {
		return &Error{Kind: ErrType, Line: root.Line, Why: found(root) + ", expected a mapping of keys to values"}
	}
	for _, c := range []struct {
		key, want string
		kind      error
	}{{"apiVersion", h.Version, ErrVersion}, {"kind", h.Kind, ErrKind}} {
		e := &Error{Kind: c.kind, At: "/" + c.key, Why: "missing, expected " + c.want}
		for i := 0; i+1 < len(root.Content); i += 2 {
			if key, value := root.Content[i], root.Content[i+1]; key.Value == c.key && !null(value) {
				if value.Kind == yaml.ScalarNode && value.Value == c.want {
					e = nil
					break
				}
				is := found(value)
				if value.Kind == yaml.ScalarNode {
					is = fmt.Sprintf("%.60q", value.Value)
				}
				e.Line, e.Why = value.Line, is+", expected "+c.want
			}
		}
		if e != nil {
			return e
		}
	}
	return nil
}

var line = regexp.MustCompile(`^(?:yaml: )?(?:line (\d+): )?`)

// said is an error in the words of the parser, or of a type that reads itself, at the line that it names, or at that.
func said(kind error, at int, err error) *Error {
	words := err.Error()
	is := line.FindStringSubmatch(words)
	if n, err := strconv.Atoi(is[1]); err == nil {
		at = n
	}
	return &Error{Kind: kind, Line: at, Why: words[len(is[0]):]}
}

type visit struct {
	node *yaml.Node
	as   reflect.Type
}

// walk finds the first thing in a document that a type is not read from. An alias leads to one node again and again, even to one
// that it is in, so each is seen once.
type walk struct {
	seen   map[visit]bool
	values bool // whether it tries the single values too
}

func (w *walk) keys(t reflect.Type, n *yaml.Node, at string) *Error {
	for t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	if n.Kind == yaml.AliasNode {
		n = n.Alias
	}
	if is := (visit{n, t}); w.seen[is] {
		return nil
	} else if n.Anchor != "" {
		w.seen[is] = true
	}
	of := t.Kind()
	switch {
	case asItIs(t):
		return nil
	case readsItself(t):
	case unquoted(t, n):
		return &Error{Kind: ErrType, Line: n.Line, At: at, Why: fmt.Sprintf("%.60s must be in quotes to be text", n.Value)}
	case cut(t, n):
		return wrong(t, n, at)
	case n.Kind == yaml.MappingNode && (of == reflect.Struct || of == reflect.Map):
		return w.mapping(t, n, at)
	case n.Kind == yaml.SequenceNode && of == reflect.Slice:
		for i, item := range n.Content {
			if e := w.keys(t.Elem(), item, at+"/"+strconv.Itoa(i)); e != nil {
				return e
			}
		}
		return nil
	}
	if w.values {
		return try(t, n, at)
	}
	return nil
}

func (w *walk) mapping(t reflect.Type, n *yaml.Node, at string) *Error {
	var fields map[string]reflect.Type
	if t.Kind() == reflect.Struct {
		fields = fieldsOf(t)
	}
	first := map[string]int{}
	for i := 0; i+1 < len(n.Content); i += 2 {
		key, value := n.Content[i], n.Content[i+1]
		if key.Kind == yaml.AliasNode {
			key = key.Alias
		}
		if key.Tag == "!!merge" {
			from := []*yaml.Node{value}
			if value.Kind == yaml.SequenceNode {
				from = value.Content
			}
			for _, m := range from {
				if e := w.keys(t, m, at); e != nil {
					return e
				}
			}
			continue
		}
		place := at + "/" + strings.NewReplacer("~", "~0", "/", "~1").Replace(key.Value)
		if before, twice := first[key.Value]; twice {
			return &Error{Kind: ErrTwice, Line: key.Line, At: place, Why: fmt.Sprintf("it is on line %d too", before)}
		}
		first[key.Value] = key.Line
		of, known := fields[key.Value]
		if fields == nil {
			of, known = t.Elem(), true
			if w.values {
				if e := try(t.Key(), key, place); e != nil {
					return e
				}
			}
		}
		if !known {
			return &Error{Kind: ErrUnknown, Line: key.Line, At: place,
				Why: "the valid keys are " + strings.Join(slices.Sorted(maps.Keys(fields)), ", ")}
		}
		if e := w.keys(of, value, place); e != nil {
			return e
		}
	}
	return nil
}

// fieldsOf are the fields of a struct by their keys, with those of what is inline.
func fieldsOf(t reflect.Type) map[string]reflect.Type {
	all := map[string]reflect.Type{}
	for f := range t.Fields() {
		key, options, _ := strings.Cut(f.Tag.Get(tag), ",")
		switch {
		case key == "-" || !f.IsExported() && !f.Anonymous:
		case slices.Contains(strings.Split(options, ","), "inline"):
			maps.Copy(all, fieldsOf(f.Type))
		case key == "":
			all[strings.ToLower(f.Name)] = f.Type
		default:
			all[key] = f.Type
		}
	}
	return all
}

// itself are the interfaces by which a type reads a value on its own.
var itself = []reflect.Type{reflect.TypeFor[yaml.Unmarshaler](), reflect.TypeFor[encoding.TextUnmarshaler]()}

func readsItself(t reflect.Type) bool {
	return slices.ContainsFunc(itself, reflect.PointerTo(t).Implements)
}

// The words for what is there, by the tag that YAML gives it, and for what is to be there, by the type that takes it.
var (
	tagged = map[string]string{"!!map": "a mapping", "!!seq": "a list", "!!null": "nothing", "!!bool": "true or false",
		"!!int": "a number", "!!float": "a number"}
	exact = map[reflect.Type]string{reflect.TypeFor[time.Duration](): "a length of time such as 5m",
		reflect.TypeFor[time.Time](): "a time such as 2026-01-31T12:00:00Z"}
	kinds = map[reflect.Kind]string{reflect.String: "text", reflect.Bool: "true or false", reflect.Float64: "a number",
		reflect.Slice: "a list", reflect.Map: "a mapping of keys to values", reflect.Struct: "a mapping of keys to values"}
)

func found(n *yaml.Node) string { return cmp.Or(tagged[n.ShortTag()], "text") }

// unquoted says whether a text is to be there and what is there is another thing without quotes, as false.
func unquoted(t reflect.Type, n *yaml.Node) bool {
	return t.Kind() == reflect.String && n.Kind == yaml.ScalarNode && (n.ShortTag() == "!!bool" || otherwise(n))
}

// cut says whether a whole number is to be there and the one that is there is none, which the decoder would make of it.
func cut(t reflect.Type, n *yaml.Node) bool {
	return t.Kind() >= reflect.Int && t.Kind() <= reflect.Uint64 && n.ShortTag() == "!!float"
}

// try reads one value, and has the decoder's reason in other words, as that names types of Go.
func try(t reflect.Type, n *yaml.Node, at string) *Error {
	err := n.Decode(reflect.New(t).Interface())
	if err == nil {
		return nil
	}
	if _, decoders := errors.AsType[*yaml.TypeError](err); !decoders && exact[t] == "" {
		e := said(ErrType, n.Line, err)
		e.At = at
		return e
	}
	return wrong(t, n, at)
}

func wrong(t reflect.Type, n *yaml.Node, at string) *Error {
	want := cmp.Or(exact[t], kinds[t.Kind()], "a whole number that is not too large")
	return &Error{Kind: ErrType, Line: n.Line, At: at, Why: found(n) + ", expected " + want}
}

func null(n *yaml.Node) bool { return n.ShortTag() == "!!null" }
