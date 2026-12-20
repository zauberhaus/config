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
	"github.com/zauberhaus/lookup"
	"github.com/zauberhaus/lookup/pkg/values"
)

// ErrReadonlyField is returned for a change to a field tagged readonly:"true".
var ErrReadonlyField = errors.New("read-only field")

// setChecked sets the value at key in cfg like lookup.Set, but fails with
// ErrReadonlyField, changing nothing, if that changes a readonly:"true" field.
func (s *configStorage[P, T]) setChecked(key string, val any) error {
	t := reflect.TypeFor[T]()
	if !index.HasReadonly(t) {
		_, err := lookup.Set(s.cfg, key, val)
		return err
	}

	if index.IsReadonly(t, key) {
		return fmt.Errorf("%s is %w", key, ErrReadonlyField)
	}

	before, err := values.Marshal(s.cfg)
	if err != nil {
		return err
	}

	// changed on a copy, so the config is kept if it fails
	c := deepCopy(reflect.ValueOf(s.cfg)).Interface().(P)
	if _, err := lookup.Set(c, key, val); err != nil {
		return err
	}

	after, err := values.Marshal(c)
	if err != nil {
		return err
	}

	if err := checkReadonly(t, before, after); err != nil {
		return err
	}

	*s.cfg = *c

	return nil
}

// checkReadonly fails if a read-only field of t has a different value in
// after than in before. Added or removed values are accepted.
func checkReadonly(t reflect.Type, before map[string]any, after map[string]any) error {
	for _, k := range slices.Sorted(maps.Keys(before)) {
		if !index.IsReadonly(t, k) {
			continue
		}

		if v, ok := after[k]; ok && !reflect.DeepEqual(v, before[k]) {
			return fmt.Errorf("%s is %w", k, ErrReadonlyField)
		}
	}

	return nil
}

// deepCopy returns a copy of v that shares no pointers, slices or maps.
// Unexported fields are copied shallowly.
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
