// Copyright 2026 Zauberhaus
// Licensed to Zauberhaus under one or more agreements.
// Zauberhaus licenses this file to you under the Apache 2.0 License.
// See the LICENSE file in the project root for more information.

package storage

import (
	"context"
	"fmt"
	"maps"
	"reflect"
	"slices"
	"sync"

	"go.yaml.in/yaml/v3"

	"github.com/zauberhaus/config/pkg/index"
	"github.com/zauberhaus/config/pkg/types"
	"github.com/zauberhaus/lookup"
	"github.com/zauberhaus/lookup/pkg/values"
)

// configStorage keeps a config of type T loaded from another storage.
type configStorage[P ~*T, T any] struct {
	mu  sync.Mutex
	cfg P
	st  types.Storage
}

// NewConfigStorage loads a config of type T from st, without defaults.
// Fields tagged storage:"-" are skipped; readonly:"true" fields are loaded
// and saved, but Set and Delete can't change them.
func NewConfigStorage[P ~*T, T any](ctx context.Context, st types.Storage) (ConfigStorage[P, T], error) {
	s := &configStorage[P, T]{st: st}

	if err := s.Load(ctx); err != nil {
		return nil, err
	}

	return s, nil
}

func (s *configStorage[P, T]) ReadOnly() bool {
	return false
}

// All returns the config values by path, as values.Marshal returns them.
func (s *configStorage[P, T]) All(ctx context.Context) (map[string]any, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	return values.Marshal(s.cfg)
}

// Config returns the config, including unsaved changes.
func (s *configStorage[P, T]) Config() P {
	s.mu.Lock()
	defer s.mu.Unlock()

	return s.cfg
}

// Get returns the value at key.
func (s *configStorage[P, T]) Get(ctx context.Context, key string) (any, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	return lookup.Get(s.cfg, key)
}

// Set sets the value at key. It fails with ErrReadonlyField if that changes a
// readonly:"true" field.
func (s *configStorage[P, T]) Set(ctx context.Context, key string, val any) error {
	if err := ctx.Err(); err != nil {
		return err
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	return s.setChecked(key, val)
}

// Delete resets key to its zero value, or removes a map key. Like Set, it
// fails with ErrReadonlyField for a read-only field.
func (s *configStorage[P, T]) Delete(ctx context.Context, key string) error {
	return s.Set(ctx, key, nil)
}

// Load reloads the config from the storage, dropping unsaved changes.
// The config is kept if it fails.
func (s *configStorage[P, T]) Load(ctx context.Context) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	all, err := s.st.All(ctx)
	if err != nil {
		return err
	}

	maps.DeleteFunc(all, func(k string, _ any) bool { return index.IsUnstored(reflect.TypeFor[T](), k) })

	for k, v := range all {
		if all[k], err = fit[P](k, v); err != nil {
			return err
		}
	}

	// sorted, so a key is set before the keys below it
	cfg := P(new(T))
	for _, k := range slices.Sorted(maps.Keys(all)) {
		if _, err := lookup.Set(cfg, k, all[k]); err != nil {
			return err
		}
	}

	s.cfg = cfg

	return nil
}

// Save writes all config values to the storage. Keys that are gone, such as
// a removed map entry, stay in the storage.
func (s *configStorage[P, T]) Save(ctx context.Context) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	all, err := values.Marshal(s.cfg)
	if err != nil {
		return err
	}

	for k, v := range all {
		if index.IsUnstored(reflect.TypeFor[T](), k) {
			continue
		}

		err := s.st.Set(ctx, k, v)
		if err != nil {
			return err
		}
	}

	return nil
}

// fit converts a decoded []any or map[string]any to the type of the field at
// key, through YAML. The error omits the value, which may be a secret.
func fit[P ~*T, T any](key string, v any) (any, error) {
	switch v.(type) {
	case []any, map[string]any:
	default:
		return v, nil
	}

	cur, err := lookup.Create(P(new(T)), key)
	if err != nil || cur == nil {
		return v, nil //nolint:nilerr // Unmarshal reports the key
	}

	t := reflect.TypeOf(cur)
	p := reflect.New(t)

	data, err := yaml.Marshal(v)
	if err == nil {
		err = yaml.Unmarshal(data, p.Interface())
	}

	if err != nil {
		return nil, fmt.Errorf("%s: can't set a %T to a %v", key, v, t)
	}

	return p.Elem().Interface(), nil
}
