// SPDX-License-Identifier: Apache-2.0

package mokka

import (
	"encoding/json"
	"reflect"

	"github.com/sineferro/libhootl/files/yamlfile"
	yamlv3 "go.yaml.in/yaml/v3"
	"sigs.k8s.io/yaml" // the one that Mokka uses, so that both understand a file in the same way
)

// decoder reads the GPU file by the tags of JSON.
var decoder = yamlfile.Decoder{Tag: "json", Decode: decode, AsItIs: asItIs, Rewrites: otherwise}

// asItIs reports whether a type takes any value undecoded, for other code to read.
func asItIs(t reflect.Type) bool { return t == reflect.TypeFor[json.RawMessage]() }

// otherwise reports whether decode would turn a text into something else. It would rewrite a number in its own form, and it
// follows an older version of YAML, in which more words mean true or false.
func otherwise(n *yamlv3.Node) bool {
	if n.ShortTag() == "!!null" || n.Style&^yamlv3.FlowStyle != 0 {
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
