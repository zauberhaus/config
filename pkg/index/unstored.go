// Copyright 2026 Zauberhaus
// Licensed to Zauberhaus under one or more agreements.
// Zauberhaus licenses this file to you under the Apache 2.0 License.
// See the LICENSE file in the project root for more information.

package index

import (
	"reflect"
	"slices"
	"strings"
	"sync"
)

// StorageTag is the struct tag that, set to "-", keeps a field out of the
// config file and storages: Load doesn't read it from them and the storages
// don't save it. Defaults, environment variables and flags still set it.
const StorageTag = "storage"

// HasUnstored is true if t has a field with the tag storage:"-", in it or
// in the types it holds.
func HasUnstored(t reflect.Type) bool {
	if v, ok := unstoredTypes.Load(t); ok {
		return v.(bool)
	}

	found := hasUnstored(t, map[reflect.Type]bool{})
	unstoredTypes.Store(t, found)

	return found
}

// unstoredTypes caches HasUnstored.
var unstoredTypes sync.Map

// hasUnstored is true if t has a field with the tag storage:"-", in it or
// in the types it holds.
func hasUnstored(t reflect.Type, seen map[reflect.Type]bool) bool {
	if v, ok := seen[t]; ok {
		return v
	}

	seen[t] = false // a recursive type is decided by its other fields

	found := false

	switch t.Kind() {
	case reflect.Pointer, reflect.Slice, reflect.Array, reflect.Map:
		found = hasUnstored(t.Elem(), seen)
	case reflect.Struct:
		for i := range t.NumField() {
			f := t.Field(i)
			if f.IsExported() && (f.Tag.Get(StorageTag) == "-" || hasUnstored(f.Type, seen)) {
				found = true
				break
			}
		}
	}

	seen[t] = found

	return found
}

// IsUnstored is true if the field path of t, as lookup takes it (e.g.
// "members[p1].secret", field names in any case), is, or is below, a field
// with the tag storage:"-".
func IsUnstored(t reflect.Type, path string) bool {
	return unstored(t, path, func(t reflect.Type, name string) ([]reflect.StructField, bool) {
		f, ok := t.FieldByNameFunc(func(n string) bool { return strings.EqualFold(n, name) })
		if !ok {
			return nil, false
		}

		return fieldChain(t, f.Index), true
	})
}

// IsUnstoredSetting is true if the key of t in a config file (e.g.
// "members.p1.secret" or "sinks[0].token", by the yaml tags) is, or is below,
// the setting of a field with the tag storage:"-".
func IsUnstoredSetting(t reflect.Type, key string) bool {
	return unstored(t, key, yamlField)
}

// unstored walks the segments of path through t, finding the fields of a
// struct with field.
func unstored(t reflect.Type, path string, field func(reflect.Type, string) ([]reflect.StructField, bool)) bool {
	for _, seg := range segments(path) {
		for t.Kind() == reflect.Pointer {
			t = t.Elem()
		}

		switch {
		case t.Kind() == reflect.Map:
			t = t.Elem()
		case strings.HasPrefix(seg, "[") && (t.Kind() == reflect.Slice || t.Kind() == reflect.Array):
			t = t.Elem()
		case !strings.HasPrefix(seg, "[") && t.Kind() == reflect.Struct:
			chain, ok := field(t, seg)
			if !ok {
				return false
			}

			for _, f := range chain {
				if f.Tag.Get(StorageTag) == "-" {
					return true
				}
			}

			t = chain[len(chain)-1].Type
		default:
			return false
		}
	}

	return false
}

// segments splits a path into its names and brackets: "a.b[x.y].c" is
// "a", "b", "[x.y]" and "c".
func segments(path string) []string {
	var segs []string

	for path != "" {
		switch path[0] {
		case '.':
			path = path[1:]
		case '[':
			i := strings.IndexByte(path, ']')
			if i < 0 {
				i = len(path) - 1
			}

			segs = append(segs, path[:i+1])
			path = path[i+1:]
		default:
			i := strings.IndexAny(path, ".[")
			if i < 0 {
				i = len(path)
			}

			segs = append(segs, path[:i])
			path = path[i:]
		}
	}

	return segs
}

// fieldChain is the field at index in t and the embedded fields on the way
// to it.
func fieldChain(t reflect.Type, index []int) []reflect.StructField {
	chain := make([]reflect.StructField, 0, len(index))

	for _, i := range index {
		for t.Kind() == reflect.Pointer {
			t = t.Elem()
		}

		f := t.Field(i)
		chain = append(chain, f)
		t = f.Type
	}

	return chain
}

// yamlField is the field of the struct t with the yaml key name, and the
// inlined fields on the way to it.
func yamlField(t reflect.Type, name string) ([]reflect.StructField, bool) {
	if name == "" || name == "-" {
		return nil, false
	}

	var inlined []reflect.StructField

	for i := range t.NumField() {
		f := t.Field(i)
		if !f.IsExported() {
			continue
		}

		switch yamlKey(f) {
		case name:
			return []reflect.StructField{f}, true
		case "":
			inlined = append(inlined, f)
		}
	}

	for _, f := range inlined {
		et := f.Type
		for et.Kind() == reflect.Pointer {
			et = et.Elem()
		}

		if et.Kind() != reflect.Struct {
			continue
		}

		if chain, ok := yamlField(et, name); ok {
			return slices.Insert(chain, 0, f), true
		}
	}

	return nil, false
}
