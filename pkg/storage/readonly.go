// Copyright 2026 Zauberhaus
// Licensed to Zauberhaus under one or more agreements.
// Zauberhaus licenses this file to you under the Apache 2.0 License.
// See the LICENSE file in the project root for more information.

package storage

import (
	"errors"
	"fmt"
	"maps"
	"reflect"
	"slices"

	"github.com/zauberhaus/config/pkg/index"
)

// ErrReadonly is the error of a change to a field with the tag
// readonly:"true".
var ErrReadonly = errors.New("read-only")

// checkReadonly fails if a value of a read-only field of t in before, the
// values of the config before a change, has a different value in after. A
// value that is gone, such as one of a removed map entry, or new is accepted.
func checkReadonly(t reflect.Type, before, after map[string]any) error {
	for _, k := range slices.Sorted(maps.Keys(before)) {
		if !index.IsReadonly(t, k) {
			continue
		}

		if v, ok := after[k]; ok && !reflect.DeepEqual(v, before[k]) {
			return fmt.Errorf("%s is %w", k, ErrReadonly)
		}
	}

	return nil
}

// deepCopy is a copy of v that shares no pointers, slices or maps with it.
// Unexported fields are copied as they are.
func deepCopy(v reflect.Value) reflect.Value {
	switch v.Kind() {
	case reflect.Pointer:
		if v.IsNil() {
			return v
		}

		p := reflect.New(v.Type().Elem())
		p.Elem().Set(deepCopy(v.Elem()))

		return p

	case reflect.Interface:
		if v.IsNil() {
			return v
		}

		c := reflect.New(v.Type()).Elem()
		c.Set(deepCopy(v.Elem()))

		return c

	case reflect.Struct:
		c := reflect.New(v.Type()).Elem()
		c.Set(v)

		for i := range v.NumField() {
			if v.Type().Field(i).IsExported() {
				c.Field(i).Set(deepCopy(v.Field(i)))
			}
		}

		return c

	case reflect.Slice:
		if v.IsNil() {
			return v
		}

		c := reflect.MakeSlice(v.Type(), v.Len(), v.Len())
		for i := range v.Len() {
			c.Index(i).Set(deepCopy(v.Index(i)))
		}

		return c

	case reflect.Array:
		c := reflect.New(v.Type()).Elem()
		for i := range v.Len() {
			c.Index(i).Set(deepCopy(v.Index(i)))
		}

		return c

	case reflect.Map:
		if v.IsNil() {
			return v
		}

		c := reflect.MakeMapWithSize(v.Type(), v.Len())
		iter := v.MapRange()
		for iter.Next() {
			c.SetMapIndex(iter.Key(), deepCopy(iter.Value()))
		}

		return c
	}

	return v
}
