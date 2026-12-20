// Copyright 2026 Zauberhaus
// Licensed to Zauberhaus under one or more agreements.
// Zauberhaus licenses this file to you under the Apache 2.0 License.
// See the LICENSE file in the project root for more information.

package config

import (
	"reflect"

	"github.com/zauberhaus/config/pkg/index"
)

// resetUnstored sets the fields of dst with the tag storage:"-" back to
// their values in ref, a config with the values dst had before the config
// file was read. Fields ref doesn't have, such as those of a list item the
// file added, are set to their zero value.
func resetUnstored(dst reflect.Value, ref reflect.Value) {
	if !index.HasUnstored(dst.Type()) {
		return
	}

	switch dst.Kind() {
	case reflect.Pointer:
		if dst.IsNil() {
			return
		}

		var r reflect.Value
		if ref.IsValid() && !ref.IsNil() {
			r = ref.Elem()
		}

		resetUnstored(dst.Elem(), r)

	case reflect.Struct:
		t := dst.Type()

		for i := range t.NumField() {
			df := dst.Field(i)
			if !t.Field(i).IsExported() || !df.CanSet() {
				continue
			}

			var rf reflect.Value
			if ref.IsValid() {
				rf = ref.Field(i)
			}

			if t.Field(i).Tag.Get(index.StorageTag) != "-" {
				resetUnstored(df, rf)
			} else if rf.IsValid() {
				df.Set(rf)
			} else {
				df.SetZero()
			}
		}

	case reflect.Slice, reflect.Array:
		for i := range dst.Len() {
			resetUnstored(dst.Index(i), reflect.Value{})
		}

	case reflect.Map:
		iter := dst.MapRange()
		for iter.Next() {
			// map values can't be changed in place
			v := reflect.New(iter.Value().Type()).Elem()
			v.Set(iter.Value())
			resetUnstored(v, reflect.Value{})
			dst.SetMapIndex(iter.Key(), v)
		}
	}
}
