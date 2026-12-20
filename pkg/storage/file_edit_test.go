// Copyright 2026 Zauberhaus
// Licensed to Zauberhaus under one or more agreements.
// Zauberhaus licenses this file to you under the Apache 2.0 License.
// See the LICENSE file in the project root for more information.

package storage_test

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/zauberhaus/config"
	"github.com/zauberhaus/config/pkg/defaults"
	"github.com/zauberhaus/config/pkg/storage"
	"github.com/zauberhaus/config/pkg/types"
)

type editConfig struct {
	ID        string `yaml:"id" json:"id" readonly:"true"`
	Threshold int    `yaml:"threshold" json:"threshold"`
	Store     string `yaml:"store" json:"store" default:"keys"`
	Pins      string `yaml:"pins" json:"pins"`
	Secret    string `yaml:"secret" json:"secret" storage:"-"`
	TLS       struct {
		Cert string `yaml:"cert" json:"cert"`
		Key  string `yaml:"key" json:"key"`
	} `yaml:"tls" json:"tls"`
	Members map[string]string `yaml:"members" json:"members"`
	Flags   []string          `yaml:"flags" json:"flags"`
}

func editFile(t *testing.T, data string) string {
	t.Helper()

	path := filepath.Join(t.TempDir(), "app.yaml")
	require.NoError(t, os.WriteFile(path, []byte(data), 0o600))

	return path
}

func newEditStorage(t *testing.T, opts ...config.Option) storage.FileStorage[*editConfig, editConfig] {
	t.Helper()

	opts = append([]config.Option{config.WithName("app")}, opts...)
	s, err := storage.NewFileStorage[*editConfig](t.Context(), opts...)
	require.NoError(t, err)

	return s
}

func readFile(t *testing.T, path string) string {
	t.Helper()

	data, err := os.ReadFile(path) // #nosec G304 -- test file
	require.NoError(t, err)

	return string(data)
}

// TestFileStorage_EditSet: Set writes the file at once, with the settings it
// had and the one changed, not the environment variables.
func TestFileStorage_EditSet(t *testing.T) {
	ctx := t.Context()
	t.Setenv("APP_THRESHOLD", "7")

	path := editFile(t, "id: abc\npins: p1\n")
	s := newEditStorage(t, config.WithFile(path))
	assert.Equal(t, path, s.Path())
	assert.False(t, s.ReadOnly())
	assert.Equal(t, 7, s.Config().Threshold)

	require.NoError(t, s.Set(ctx, "pins", "p2"))
	assert.Equal(t, "id: abc\npins: p2\n", readFile(t, path))
	assert.Equal(t, "p2", s.Config().Pins)

	v, err := s.Get(ctx, "pins")
	require.NoError(t, err)
	assert.Equal(t, "p2", v)

	// the environment variable stays over the value written
	require.NoError(t, s.Set(ctx, "threshold", 3))
	assert.Equal(t, "id: abc\npins: p2\nthreshold: 3\n", readFile(t, path))
	assert.Equal(t, 7, s.Config().Threshold)

	all, err := s.All(ctx)
	require.NoError(t, err)
	assert.Equal(t, "keys", all["store"])

	// a new storage has what was written
	t.Setenv("APP_THRESHOLD", "")
	require.NoError(t, os.Unsetenv("APP_THRESHOLD"))
	n := newEditStorage(t, config.WithFile(path))
	assert.Equal(t, 3, n.Config().Threshold)
	assert.Equal(t, "p2", n.Config().Pins)
}

// TestFileStorage_EditDelete: Delete removes the setting from the file, so it
// gets its default again.
func TestFileStorage_EditDelete(t *testing.T) {
	ctx := t.Context()

	path := editFile(t, "pins: p1\nstore: other\n")
	s := newEditStorage(t, config.WithFile(path))
	assert.Equal(t, "other", s.Config().Store)

	require.NoError(t, s.Delete(ctx, "store"))
	assert.Equal(t, "pins: p1\n", readFile(t, path))
	assert.Equal(t, "keys", s.Config().Store)
}

// TestFileStorage_EditCreatesFile: without a file, Set creates the default one.
func TestFileStorage_EditCreatesFile(t *testing.T) {
	ctx := t.Context()
	dir := t.TempDir()

	s := newEditStorage(t, config.WithPaths(dir), config.WithExtension(".yaml", types.YAML))
	assert.Empty(t, s.Path())

	require.NoError(t, s.Set(ctx, "pins", "p1"))

	path := filepath.Join(dir, "app.yaml")
	assert.Equal(t, "pins: p1\n", readFile(t, path))
	assert.Equal(t, path, s.Path())
	assert.Equal(t, "p1", s.Config().Pins)
}

// TestFileStorage_EditInvalid: a change the config fails with isn't written.
func TestFileStorage_EditInvalid(t *testing.T) {
	ctx := t.Context()

	check := config.WithFinalizer(defaults.NewSetter(func(c *editConfig) error {
		if c.Threshold < 0 {
			return errors.New("negative threshold")
		}

		return nil
	}))

	path := editFile(t, "threshold: 2\n")
	s := newEditStorage(t, config.WithFile(path), check)

	require.ErrorIs(t, s.Set(ctx, "threshold", -1), storage.ErrInvalid)
	assert.Equal(t, "threshold: 2\n", readFile(t, path))
	assert.Equal(t, 2, s.Config().Threshold)

	// the change is dropped: the next one doesn't write it
	require.NoError(t, s.Set(ctx, "pins", "p1"))
	assert.Equal(t, "threshold: 2\npins: p1\n", readFile(t, path))
}

// TestFileStorage_EditReadonly: a field with the tag readonly:"true" isn't
// changed.
func TestFileStorage_EditReadonly(t *testing.T) {
	ctx := t.Context()

	path := editFile(t, "id: abc\n")
	s := newEditStorage(t, config.WithFile(path))

	require.ErrorIs(t, s.Set(ctx, "id", "xyz"), storage.ErrReadonlyField)
	require.ErrorIs(t, s.Delete(ctx, "id"), storage.ErrReadonlyField)
	assert.Equal(t, "id: abc\n", readFile(t, path))
	assert.Equal(t, "abc", s.Config().ID)
}

// TestFileStorage_EditLoad: Load has the file as it is now.
func TestFileStorage_EditLoad(t *testing.T) {
	ctx := t.Context()

	path := editFile(t, "pins: p1\n")
	s := newEditStorage(t, config.WithFile(path))

	require.NoError(t, os.WriteFile(path, []byte("pins: p2\n"), 0o600))
	require.NoError(t, s.Load(ctx))
	assert.Equal(t, "p2", s.Config().Pins)

	// the next change keeps the file as it is now
	require.NoError(t, s.Set(ctx, "threshold", 1))
	assert.Equal(t, "pins: p2\nthreshold: 1\n", readFile(t, path))
}

// TestFileStorage_EditKeepsFile: the file is edited, its comments, its order
// and the settings the config doesn't know stay.
func TestFileStorage_EditKeepsFile(t *testing.T) {
	ctx := t.Context()

	path := editFile(t, "# my config\npins: p1 # the pins\nother: x\ntls:\n  key: k\nmembers:\n  a: one\n  b: two\n")
	s := newEditStorage(t, config.WithFile(path))

	require.NoError(t, s.Set(ctx, "tls.cert", "c"))
	require.NoError(t, s.Set(ctx, "pins", "p2"))
	require.NoError(t, s.Delete(ctx, "members[a]"))
	assert.Equal(t, "# my config\npins: p2 # the pins\nother: x\ntls:\n  key: k\n  cert: c\nmembers:\n  b: two\n", readFile(t, path))
	assert.Equal(t, map[string]string{"b": "two"}, s.Config().Members)
	assert.Equal(t, "c", s.Config().TLS.Cert)
}

// TestFileStorage_EditStyle: a value keeps the style of the one it
// replaces, a quoted string that becomes a number isn't quoted.
func TestFileStorage_EditStyle(t *testing.T) {
	ctx := t.Context()

	path := editFile(t, "pins: \"p1\"\nthreshold: \"x\"\nflags: [a]\n")
	_, err := storage.NewFileStorage[*editConfig](ctx, config.WithFile(path))
	require.Error(t, err, "a string for an int")

	path = editFile(t, "pins: \"p1\"\nflags: [a]\n")
	s := newEditStorage(t, config.WithFile(path))
	require.NoError(t, s.Set(ctx, "pins", "p2"))
	require.NoError(t, s.Set(ctx, "flags", []string{"b", "c"}))
	assert.Equal(t, "pins: \"p2\"\nflags: [b, c]\n", readFile(t, path))

	// an empty mapping written {} gets its keys on lines of their own
	path = editFile(t, "members: {}\n")
	s = newEditStorage(t, config.WithFile(path))
	require.NoError(t, s.Set(ctx, "members[a]", "one"))
	assert.Equal(t, "members:\n  a: one\n", readFile(t, path))
}

// TestFileStorage_EditJSON: a JSON file stays JSON, in its order.
func TestFileStorage_EditJSON(t *testing.T) {
	ctx := t.Context()

	path := filepath.Join(t.TempDir(), "app.json")
	require.NoError(t, os.WriteFile(path, []byte(`{"pins": "p1", "other": [1, true, null]}`), 0o600))

	s := newEditStorage(t, config.WithFile(path))
	require.NoError(t, s.Set(ctx, "members[a]", "one"))
	require.NoError(t, s.Set(ctx, "threshold", "4"))
	assert.Equal(t, "{\n  \"pins\": \"p1\",\n  \"other\": [\n    1,\n    true,\n    null\n  ],\n  \"members\": {\n    \"a\": \"one\"\n  },\n  \"threshold\": 4\n}\n", readFile(t, path))
	assert.Equal(t, 4, s.Config().Threshold)
}

// TestFileStorage_EditUnstored: a field with the tag storage:"-" isn't changed.
func TestFileStorage_EditUnstored(t *testing.T) {
	ctx := t.Context()

	path := editFile(t, "pins: p1\n")
	s := newEditStorage(t, config.WithFile(path))

	require.ErrorIs(t, s.Set(ctx, "secret", "x"), storage.ErrUnstored)
	assert.Equal(t, "pins: p1\n", readFile(t, path))
}

// TestFileStorage_EditOptionalFile: a missing file given with config.OptionalFile
// is created, with its directories.
func TestFileStorage_EditOptionalFile(t *testing.T) {
	ctx := t.Context()

	path := filepath.Join(t.TempDir(), "a", "b", "app.yaml")
	s := newEditStorage(t, config.WithFile(path), config.OptionalFile)
	assert.False(t, s.ReadOnly())

	require.NoError(t, s.Set(ctx, "flags", []string{"x", "y"}))
	assert.Equal(t, "flags:\n  - x\n  - \"y\"\n", readFile(t, path))

	// a list is set as a whole; the same list changes nothing
	require.NoError(t, s.Set(ctx, "flags", []string{"x", "y"}))
	require.NoError(t, s.Set(ctx, "flags", []string{"z"}))
	assert.Equal(t, "flags:\n  - z\n", readFile(t, path))
	assert.Equal(t, []string{"z"}, s.Config().Flags)
}
