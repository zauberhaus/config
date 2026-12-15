// Copyright 2026 Zauberhaus
// Licensed to Zauberhaus under one or more agreements.
// Zauberhaus licenses this file to you under the Apache 2.0 License.
// See the LICENSE file in the project root for more information.

package storage_test

import (
	"context"
	"errors"
	"maps"
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/zauberhaus/config"
	"github.com/zauberhaus/config/pkg/storage"
)

// memStorage is a backing storage that keeps its values in a map.
type memStorage struct {
	values map[string]any
	allErr error
	setErr error
}

func newMemStorage(values map[string]any) *memStorage {
	return &memStorage{values: maps.Clone(values)}
}

func (m *memStorage) All(_ context.Context) (map[string]any, error) {
	if m.allErr != nil {
		return nil, m.allErr
	}

	return maps.Clone(m.values), nil
}

func (m *memStorage) Get(_ context.Context, key string) (any, error) {
	return m.values[key], nil
}

func (m *memStorage) Set(_ context.Context, key string, val any) error {
	if m.setErr != nil {
		return m.setErr
	}

	m.values[key] = val

	return nil
}

func (m *memStorage) Delete(_ context.Context, key string) error {
	delete(m.values, key)
	return nil
}

var memValues = map[string]any{
	"host":         "db.example.com",
	"port":         5432,
	"tags[0]":      "a",
	"tags[1]":      "b",
	"labels[team]": "core",
}

func newConfigStorage(t *testing.T, st *memStorage) storage.ConfigStorage[*fileConfig, fileConfig] {
	t.Helper()

	s, err := storage.NewConfigStorage[*fileConfig](t.Context(), st)
	require.NoError(t, err)

	return s
}

func TestNewConfigStorage(t *testing.T) {
	s := newConfigStorage(t, newMemStorage(memValues))

	all, err := s.All(t.Context())
	require.NoError(t, err)
	assert.Equal(t, memValues, all)

	cfg := s.(interface{ Config() *fileConfig }).Config()
	assert.Equal(t, &fileConfig{
		Host:   "db.example.com",
		Port:   5432,
		Tags:   []string{"a", "b"},
		Labels: map[string]string{"team": "core"},
	}, cfg)
}

func TestNewConfigStorage_Empty(t *testing.T) {
	s := newConfigStorage(t, newMemStorage(nil))

	// no defaults: the zero config
	all, err := s.All(t.Context())
	require.NoError(t, err)
	assert.Equal(t, map[string]any{"host": "", "port": 0}, all)
}

func TestConfigStorage_GetSetDelete(t *testing.T) {
	ctx := t.Context()
	st := newMemStorage(memValues)
	s := newConfigStorage(t, st)

	v, err := s.Get(ctx, "Host")
	require.NoError(t, err)
	assert.Equal(t, "db.example.com", v)

	require.NoError(t, s.Set(ctx, "port", "9000"))
	require.NoError(t, s.Set(ctx, "tags[2]", "c"))
	require.NoError(t, s.Set(ctx, "labels[env]", "prod"))
	require.NoError(t, s.Delete(ctx, "host"))

	all, err := s.All(ctx)
	require.NoError(t, err)
	assert.Equal(t, map[string]any{
		"host":         "",
		"port":         9000,
		"tags[0]":      "a",
		"tags[1]":      "b",
		"tags[2]":      "c",
		"labels[team]": "core",
		"labels[env]":  "prod",
	}, all)

	// the backing storage isn't changed before Save
	assert.Equal(t, memValues, st.values)
}

func TestConfigStorage_SaveLoad(t *testing.T) {
	ctx := t.Context()
	st := newMemStorage(memValues)
	s := newConfigStorage(t, st)

	require.NoError(t, s.Set(ctx, "port", 9000))
	require.NoError(t, s.Set(ctx, "labels[env]", "prod"))
	require.NoError(t, s.Save(ctx))

	expected := map[string]any{
		"host":         "db.example.com",
		"port":         9000,
		"tags[0]":      "a",
		"tags[1]":      "b",
		"labels[team]": "core",
		"labels[env]":  "prod",
	}
	assert.Equal(t, expected, st.values)

	// unsaved changes are dropped by Load
	require.NoError(t, s.Set(ctx, "host", "other"))
	require.NoError(t, s.Load(ctx))

	all, err := s.All(ctx)
	require.NoError(t, err)
	assert.Equal(t, expected, all)

	// a new storage reads the saved values
	all, err = newConfigStorage(t, st).All(ctx)
	require.NoError(t, err)
	assert.Equal(t, expected, all)
}

// A config storage on top of a file storage: Save changes the file storage
// in memory, its Save writes the file.
func TestConfigStorage_FileStorage(t *testing.T) {
	ctx := t.Context()
	path := write(t, "config.yaml", files["config.yaml"])

	fs, err := storage.NewFileStorage[*fileConfig](ctx, config.WithFile(path))
	require.NoError(t, err)

	s, err := storage.NewConfigStorage[*fileConfig](ctx, fs)
	require.NoError(t, err)

	require.NoError(t, s.Set(ctx, "port", 9000))
	require.NoError(t, s.Save(ctx))
	require.NoError(t, fs.Save(ctx))

	data, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.Equal(t, "host: db.example.com\nport: 9000\ntags:\n  - a\n  - b\nlabels:\n  team: core\nsecret: s\n", string(data))
}

func TestNewConfigStorage_Errors(t *testing.T) {
	failing := newMemStorage(nil)
	failing.allErr = assert.AnError

	_, err := storage.NewConfigStorage[*fileConfig](t.Context(), failing)
	require.ErrorIs(t, err, assert.AnError)

	_, err = storage.NewConfigStorage[*fileConfig](t.Context(), newMemStorage(map[string]any{"missing": 1}))
	require.Error(t, err)

	_, err = storage.NewConfigStorage[*fileConfig](t.Context(), newMemStorage(map[string]any{"port": "x"}))
	require.Error(t, err)
}

func TestConfigStorage_Errors(t *testing.T) {
	st := newMemStorage(memValues)
	s := newConfigStorage(t, st)

	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	_, err := s.All(ctx)
	require.ErrorIs(t, err, context.Canceled)
	_, err = s.Get(ctx, "host")
	require.ErrorIs(t, err, context.Canceled)
	require.ErrorIs(t, s.Set(ctx, "host", "h"), context.Canceled)
	require.ErrorIs(t, s.Delete(ctx, "host"), context.Canceled)

	_, err = s.Get(t.Context(), "missing")
	require.Error(t, err)
	require.Error(t, s.Set(t.Context(), "missing", 1))

	// a failed Load keeps the config
	require.NoError(t, s.Set(t.Context(), "port", 9000))
	st.allErr = errors.New("unavailable")
	require.Error(t, s.Load(t.Context()))

	v, err := s.Get(t.Context(), "port")
	require.NoError(t, err)
	assert.Equal(t, 9000, v)

	st.setErr = assert.AnError
	require.ErrorIs(t, s.Save(t.Context()), assert.AnError)
}
