// Copyright 2026 Zauberhaus
// Licensed to Zauberhaus under one or more agreements.
// Zauberhaus licenses this file to you under the Apache 2.0 License.
// See the LICENSE file in the project root for more information.

package storage

import (
	"bytes"
	"encoding"
	"encoding/json"
	"fmt"
	"reflect"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/zauberhaus/config/pkg/index"
	"github.com/zauberhaus/config/pkg/types"
)

var (
	yamlMarshaler = reflect.TypeFor[yaml.Marshaler]()
	jsonMarshaler = reflect.TypeFor[json.Marshaler]()
	textMarshaler = reflect.TypeFor[encoding.TextMarshaler]()
)

// field is a key of a struct in a config file.
type field struct {
	typ       reflect.Type
	unstored  bool
	keepEmpty bool
}

// withoutUnstored removes the keys of the fields with the tag storage:"-"
// from data, cfg encoded as the file type ft, and with omitEmpty those of
// the empty values (see config.OmitEmpty). The rest of data keeps its
// order.
func withoutUnstored(data []byte, t reflect.Type, ft types.FileType, omitEmpty bool) ([]byte, error) {
	var doc yaml.Node
	if err := yaml.Unmarshal(data, &doc); err != nil {
		return nil, err
	}

	prune(&doc, t, ft, omitEmpty)

	if ft == types.YAML {
		var buf bytes.Buffer

		enc := yaml.NewEncoder(&buf)
		enc.SetIndent(2)

		if err := enc.Encode(&doc); err != nil {
			return nil, err
		}

		if err := enc.Close(); err != nil {
			return nil, err
		}

		return buf.Bytes(), nil
	}

	// JSON, read as YAML
	var compact bytes.Buffer
	if err := writeJSON(&compact, &doc); err != nil {
		return nil, err
	}

	var buf bytes.Buffer
	if err := json.Indent(&buf, compact.Bytes(), "", "  "); err != nil {
		return nil, err
	}

	buf.WriteByte('\n')

	return buf.Bytes(), nil
}

// prune removes the keys of the fields with the tag storage:"-" from n, a
// value of type t, and with omitEmpty those of the empty values (see
// config.OmitEmpty). A value that marshals itself is kept as it is.
func prune(n *yaml.Node, t reflect.Type, ft types.FileType, omitEmpty bool) {
	if n.Kind == yaml.DocumentNode {
		for _, c := range n.Content {
			prune(c, t, ft, omitEmpty)
		}

		return
	}

	for t.Kind() == reflect.Pointer {
		t = t.Elem()
	}

	if (!omitEmpty && !index.HasUnstored(t)) || marshalsItself(t) {
		return
	}

	switch {
	case n.Kind == yaml.MappingNode && t.Kind() == reflect.Struct:
		fields := fieldsOf(t, ft)
		content := n.Content[:0]

		for i := 0; i+1 < len(n.Content); i += 2 {
			f, ok := fields[n.Content[i].Value]
			if ok && f.unstored {
				continue
			}

			if ok {
				prune(n.Content[i+1], f.typ, ft, omitEmpty)
			}

			if omitEmpty && !(ok && f.keepEmpty) && isEmpty(n.Content[i+1]) {
				continue
			}

			content = append(content, n.Content[i], n.Content[i+1])
		}

		n.Content = content

	case n.Kind == yaml.MappingNode && t.Kind() == reflect.Map:
		for i := 1; i < len(n.Content); i += 2 {
			prune(n.Content[i], t.Elem(), ft, omitEmpty)
		}

	case n.Kind == yaml.SequenceNode && (t.Kind() == reflect.Slice || t.Kind() == reflect.Array):
		for _, c := range n.Content {
			prune(c, t.Elem(), ft, omitEmpty)
		}
	}
}

// isEmpty is true if n is an empty value: null, an empty string, false, a
// zero number, or an empty list or map.
func isEmpty(n *yaml.Node) bool {
	switch n.Kind {
	case yaml.MappingNode, yaml.SequenceNode:
		return len(n.Content) == 0
	case yaml.ScalarNode:
		switch n.ShortTag() {
		case "!!null":
			return true
		case "!!str":
			return n.Value == ""
		case "!!bool":
			var b bool
			return n.Decode(&b) == nil && !b
		case "!!int", "!!float":
			var f float64
			return n.Decode(&f) == nil && f == 0
		}
	}

	return false
}

func marshalsItself(t reflect.Type) bool {
	p := reflect.PointerTo(t)

	for _, m := range []reflect.Type{yamlMarshaler, jsonMarshaler, textMarshaler} {
		if t.Implements(m) || p.Implements(m) {
			return true
		}
	}

	return false
}

// fieldsOf are the fields of the struct t by their keys in a file of type
// ft, with those of inlined (YAML) or embedded (JSON) structs. A field of
// the struct itself wins over one of an embedded struct with the same key.
func fieldsOf(t reflect.Type, ft types.FileType) map[string]field {
	fields := map[string]field{}

	var embedded []reflect.StructField

	for i := range t.NumField() {
		f := t.Field(i)
		unstored := f.Tag.Get(index.StorageTag) == "-"
		keepEmpty := index.IsKeepEmpty(f)

		key, inline, ok := keyOf(f, ft)
		if !ok {
			continue
		}

		if inline {
			embedded = append(embedded, f)
			continue
		}

		fields[key] = field{typ: f.Type, unstored: unstored, keepEmpty: keepEmpty}
	}

	for _, f := range embedded {
		et := f.Type
		for et.Kind() == reflect.Pointer {
			et = et.Elem()
		}

		for k, v := range fieldsOf(et, ft) {
			if _, ok := fields[k]; !ok {
				v.unstored = v.unstored || f.Tag.Get(index.StorageTag) == "-"
				fields[k] = v
			}
		}
	}

	return fields
}

// keyOf is the key of f in a file of type ft, or inline if its fields are
// those of its struct. It's false if f isn't in the file.
func keyOf(f reflect.StructField, ft types.FileType) (key string, inline, ok bool) {
	et := f.Type
	for et.Kind() == reflect.Pointer {
		et = et.Elem()
	}

	if ft == types.YAML {
		name, opts, _ := strings.Cut(f.Tag.Get("yaml"), ",")

		switch {
		case name == "-" || !f.IsExported():
			return "", false, false
		case slices.Contains(strings.Split(opts, ","), "inline"):
			return "", et.Kind() == reflect.Struct, et.Kind() == reflect.Struct
		case name == "":
			return strings.ToLower(f.Name), false, true
		default:
			return name, false, true
		}
	}

	tag := f.Tag.Get("json")
	name, _, _ := strings.Cut(tag, ",")

	switch {
	case tag == "-":
		return "", false, false
	case f.Anonymous && name == "" && et.Kind() == reflect.Struct:
		return "", true, true
	case !f.IsExported():
		return "", false, false
	case name == "":
		return f.Name, false, true
	default:
		return name, false, true
	}
}

// writeJSON writes n, JSON read as YAML, as compact JSON.
func writeJSON(buf *bytes.Buffer, n *yaml.Node) error {
	switch n.Kind {
	case yaml.DocumentNode:
		if len(n.Content) == 0 {
			buf.WriteString("null")
			return nil
		}

		return writeJSON(buf, n.Content[0])

	case yaml.MappingNode:
		buf.WriteByte('{')

		for i := 0; i+1 < len(n.Content); i += 2 {
			if i > 0 {
				buf.WriteByte(',')
			}

			if err := writeString(buf, n.Content[i].Value); err != nil {
				return err
			}

			buf.WriteByte(':')

			if err := writeJSON(buf, n.Content[i+1]); err != nil {
				return err
			}
		}

		buf.WriteByte('}')

	case yaml.SequenceNode:
		buf.WriteByte('[')

		for i, c := range n.Content {
			if i > 0 {
				buf.WriteByte(',')
			}

			if err := writeJSON(buf, c); err != nil {
				return err
			}
		}

		buf.WriteByte(']')

	case yaml.ScalarNode:
		switch n.Tag {
		case "!!null", "!!bool", "!!int", "!!float":
			// a JSON literal as encoding/json wrote it
			buf.WriteString(n.Value)
		default:
			return writeString(buf, n.Value)
		}

	default:
		return fmt.Errorf("unexpected YAML node kind %v in JSON", n.Kind)
	}

	return nil
}

// writeString writes s as a JSON string, escaped as encode escapes it.
func writeString(buf *bytes.Buffer, s string) error {
	data, err := json.Marshal(s)
	if err != nil {
		return err
	}

	buf.Write(data)

	return nil
}
