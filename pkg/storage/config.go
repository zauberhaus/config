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
	"sync"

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

// NewConfigStorage loads a config of type T from the values of st. Defaults
// aren't applied: a value st doesn't have is the zero value. Fields with the
// tag storage:"-" aren't loaded from st or saved to it. Fields with the tag
// readonly:"true" are loaded and saved, but Set and Delete don't change them.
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

// All returns the values of the config by path, as values.Marshal returns
// them.
func (s *configStorage[P, T]) All(ctx context.Context) (map[string]any, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	return values.Marshal(s.cfg)
}

// Config is the config, with the changes that aren't saved.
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

// Set sets the value at key. It fails with ErrReadonly, and changes nothing,
// if key is, or is below, a field with the tag readonly:"true", or if the
// value would change the value of such a field below key.
func (s *configStorage[P, T]) Set(ctx context.Context, key string, val any) error {
	if err := ctx.Err(); err != nil {
		return err
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	t := reflect.TypeFor[T]()
	if !index.HasReadonly(t) {
		_, err := lookup.Set(s.cfg, key, val)
		return err
	}

	if index.IsReadonly(t, key) {
		return fmt.Errorf("%s is %w", key, ErrReadonly)
	}

	before, err := values.Marshal(s.cfg)
	if err != nil {
		return err
	}

	// changed on a copy, so the config is kept if it fails
	cfg := deepCopy(reflect.ValueOf(s.cfg)).Interface().(P)
	if _, err := lookup.Set(cfg, key, val); err != nil {
		return err
	}

	after, err := values.Marshal(cfg)
	if err != nil {
		return err
	}

	if err := checkReadonly(t, before, after); err != nil {
		return err
	}

	// the pointer Config returned stays valid
	*s.cfg = *cfg

	return nil
}

// Delete sets the value at key to its zero value, or removes the key of a
// map. Like Set, it fails with ErrReadonly for a read-only field.
func (s *configStorage[P, T]) Delete(ctx context.Context, key string) error {
	return s.Set(ctx, key, nil)
}

// Load loads the config from the values of the storage and drops the
// changes that aren't saved. The config is kept if it fails.
func (s *configStorage[P, T]) Load(ctx context.Context) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	all, err := s.st.All(ctx)
	if err != nil {
		return err
	}

	maps.DeleteFunc(all, func(k string, _ any) bool { return index.IsUnstored(reflect.TypeFor[T](), k) })

	cfg := P(new(T))
	if err := values.Unmarshal(all, cfg); err != nil {
		return err
	}

	s.cfg = cfg

	return nil
}

// Save sets the values of the config in the storage. Keys the config doesn't
// have any more, such as a removed map entry, stay in the storage.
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
