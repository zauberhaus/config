// Copyright 2026 Zauberhaus
// Licensed to Zauberhaus under one or more agreements.
// Zauberhaus licenses this file to you under the Apache 2.0 License.
// See the LICENSE file in the project root for more information.

package env

import (
	"iter"
	"maps"
	"os"
	"slices"
	"sort"
	"strings"

	"github.com/zauberhaus/config/pkg/errors"
	"github.com/zauberhaus/config/pkg/index"
	"github.com/zauberhaus/lookup"
)

func List[T any](value T, options ...Option) (map[string]string, error) {
	o, err := newOptions[T](options)
	if err != nil {
		return nil, err
	}

	m := make(map[string]string)

	for k, it := range o.Index {
		if !it.NoEnv {
			m[o.Prefix+k] = ""
		}
	}

	for e := range environ(o.Prefix) {
		if _, ok := o.Index.Find(e.Key); ok {
			m[e.Name] = e.Value
		}
	}

	return m, nil
}

func Set[T any](value T, options ...Option) (T, error) {
	o, err := newOptions[T](options)
	if err != nil {
		return *new(T), err
	}

	m := make(map[string]string)
	names := make(map[string]string)

	for e := range environ(o.Prefix) {
		if slices.Contains(o.Ignore, e.Name) {
			continue
		}

		key, ok := o.Index.Find(e.Key)
		if !ok {
			if !o.Strict {
				continue
			}

			return *new(T), &lookup.NotFoundError{Name: e.Key}
		}

		m[key] = e.Value
		names[key] = e.Name
	}

	keys := slices.Collect(maps.Keys(m))
	sort.Strings(keys)

	for _, k := range keys {
		v := m[k]

		_, err := lookup.Set(value, k, v, o.Hooks...)
		if err != nil {
			if _, ok := err.(*lookup.NotFoundError); ok && !o.Strict {
				continue
			}

			return *new(T), errors.Wrap("env", names[k], v, err)
		}

		if o.Callback != nil {
			o.Callback(k, names[k])
		}
	}

	return value, nil
}

// newOptions applies the options, building the index of T unless one is
// given.
func newOptions[T any](options []Option) (*EnvOptions, error) {
	o := &EnvOptions{}

	for _, opt := range options {
		opt.Set(o)
	}

	if len(o.Index) == 0 {
		d, err := index.New[T](o.Replacer)
		if err != nil {
			return nil, err
		}

		o.Index = d
	}

	return o, nil
}

// entry is an environment variable read by List, Set and Values.
type entry struct {
	// Name is the variable's name as it is set.
	Name string
	// Key is the name without the prefix, trimmed and upper-cased: the name
	// to find in the index.
	Key string
	// Raw is the name without the prefix, trimmed, in its case.
	Raw string
	// Value is the value, trimmed.
	Value string
}

// environ are the environment variables with the prefix (case-sensitive),
// sorted by name.
func environ(prefix string) iter.Seq[entry] {
	return func(yield func(entry) bool) {
		env := os.Environ()
		sort.Strings(env)

		for _, kv := range env {
			name, value, ok := strings.Cut(kv, "=")
			if !ok || !strings.HasPrefix(name, prefix) {
				continue
			}

			raw := strings.Trim(strings.TrimPrefix(name, prefix), "_ \n\r\t")

			e := entry{
				Name:  name,
				Key:   strings.ToUpper(raw),
				Raw:   raw,
				Value: strings.Trim(value, " \n\r\t"),
			}

			if !yield(e) {
				return
			}
		}
	}
}

func Prefix(name string) string {
	o := &EnvOptions{}
	WithName(name).Set(o)
	return o.Prefix
}
