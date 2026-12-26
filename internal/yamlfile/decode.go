// SPDX-License-Identifier: Apache-2.0

// flightpath, owlet and cuckoo each have a copy of this package, because it is too small to justify a dependency. Make any fix in
// all of them. Only this file differs: owlet uses JSON tags and the same decoder as Mokka.

package yamlfile

import (
	"encoding/json"
	"reflect"

	yamlv3 "go.yaml.in/yaml/v3"
	"sigs.k8s.io/yaml" // the one that Mokka uses, so that both understand a file in the same way
)

const tag = "json" // on the fields of the structs

// asItIs reports whether a type takes any value undecoded, for other code to read.
func asItIs(t reflect.Type) bool { return t == reflect.TypeFor[json.RawMessage]() }

// otherwise reports whether decode would turn a text into something else. It would rewrite a number in its own form, and it
// follows an older version of YAML, in which more words mean true or false.
func otherwise(n *yamlv3.Node) bool {
	if null(n) || n.Style&^yamlv3.FlowStyle != 0 {
		return false
	}
	var is any
	err := yaml.Unmarshal([]byte(n.Value), &is)
	_, text := is.(string)
	return err == nil && !text
}

// decode returns an error without a message, because those of the package json name Go types.
func decode(text []byte, _ *yamlv3.Node, v any) error {
	if yaml.UnmarshalStrict(text, v) != nil {
		return &yamlv3.TypeError{}
	}
	return nil
}
