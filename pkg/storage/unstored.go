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

	"github.com/zauberhaus/config/pkg/types"
)

var (
	yamlMarshaler = reflect.TypeFor[yaml.Marshaler]()
	jsonMarshaler = reflect.TypeFor[json.Marshaler]()
	textMarshaler = reflect.TypeFor[encoding.TextMarshaler]()
)

// isEmpty reports whether n is null, "", false, zero, or an empty list or
// map.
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

// fieldsOf returns the field types of struct t by key for file type ft,
// including inlined or embedded ones. Direct fields win over embedded ones.
func fieldsOf(t reflect.Type, ft types.FileType) map[string]reflect.Type {
	fields := map[string]reflect.Type{}

	var embedded []reflect.StructField

	for i := range t.NumField() {
		f := t.Field(i)

		key, inline, ok := keyOf(f, ft)
		if !ok {
			continue
		}

		if inline {
			embedded = append(embedded, f)
			continue
		}

		fields[key] = f.Type
	}

	for _, f := range embedded {
		et := f.Type
		for et.Kind() == reflect.Pointer {
			et = et.Elem()
		}

		for k, v := range fieldsOf(et, ft) {
			if _, ok := fields[k]; !ok {
				fields[k] = v
			}
		}
	}

	return fields
}

// keyOf returns the key of f for file type ft, whether it is inlined, and
// false if f isn't written to the file.
func keyOf(f reflect.StructField, ft types.FileType) (key string, inline bool, ok bool) {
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

// writeJSON writes n, JSON parsed as YAML, as compact JSON.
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

// writeString writes s as a JSON string, escaped like encoding/json.
func writeString(buf *bytes.Buffer, s string) error {
	data, err := json.Marshal(s)
	if err != nil {
		return err
	}

	buf.Write(data)

	return nil
}
