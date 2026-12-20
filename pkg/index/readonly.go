// Copyright 2026 Zauberhaus
// Licensed to Zauberhaus under one or more agreements.
// Zauberhaus licenses this file to you under the Apache 2.0 License.
// See the LICENSE file in the project root for more information.

package index

import (
	"reflect"
	"strconv"
	"sync"
)

// ReadonlyTag is the struct tag that, set to "true", makes a field read-only:
// the config storage doesn't change it with Set or Delete. The other sources
// of a config, such as Load, still set it.
const ReadonlyTag = "readonly"

// IsReadonlyField is true if f has the tag readonly:"true".
func IsReadonlyField(f reflect.StructField) bool {
	ro, _ := strconv.ParseBool(f.Tag.Get(ReadonlyTag))
	return ro
}

// HasReadonly is true if t has a field with the tag readonly:"true", in it or
// in the types it holds.
func HasReadonly(t reflect.Type) bool {
	if v, ok := readonlyTypes.Load(t); ok {
		return v.(bool)
	}

	found := hasField(t, IsReadonlyField, map[reflect.Type]bool{})
	readonlyTypes.Store(t, found)

	return found
}

// readonlyTypes caches HasReadonly.
var readonlyTypes sync.Map

// IsReadonly is true if the field path of t, as lookup takes it (e.g.
// "members[p1].id", field names in any case), is, or is below, a field with
// the tag readonly:"true".
func IsReadonly(t reflect.Type, path string) bool {
	return below(t, path, IsReadonlyField, goField)
}
