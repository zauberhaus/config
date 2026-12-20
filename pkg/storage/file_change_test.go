// Copyright 2026 Zauberhaus
// Licensed to Zauberhaus under one or more agreements.
// Zauberhaus licenses this file to you under the Apache 2.0 License.
// See the LICENSE file in the project root for more information.

package storage_test

import (
	"context"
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

// TestFileStorage_Change: the fields of Change are validated together, so
// a state between them may fail the config, and written with one write.
func TestFileStorage_Change(t *testing.T) {
	ctx := t.Context()

	// the cert and the key together, or none of them
	check := config.WithFinalizer(defaults.NewSetter(func(c *editConfig) error {
		if (c.TLS.Cert == "") != (c.TLS.Key == "") {
			return errors.New("cert without key")
		}

		return nil
	}))

	path := editFile(t, "threshold: 2\npins: p\n")
	require.NoError(t, os.Chmod(path, 0o640))
	s := newEditStorage(t, config.WithFile(path), check)

	require.ErrorIs(t, s.Set(ctx, "tls.cert", "c"), storage.ErrInvalid)

	cfg := s.Config()
	cfg.TLS.Cert, cfg.TLS.Key = "c", "k"
	cfg.Pins = "changed, not written"
	assert.Equal(t, "p", s.Config().Pins, "Config returns a copy")

	require.NoError(t, s.Change(ctx, cfg, "tls.cert", "tls.key"))

	assert.Equal(t, "threshold: 2\npins: p\ntls:\n  cert: c\n  key: k\n", readFile(t, path))
	assert.Equal(t, "k", s.Config().TLS.Key)

	fi, err := os.Stat(path)
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(0o640), fi.Mode().Perm())
	assertNoTemp(t, filepath.Dir(path))
}

// TestFileStorage_ChangeRemove: a field cfg doesn't have, such as a removed
// map entry, is removed from the file.
func TestFileStorage_ChangeRemove(t *testing.T) {
	ctx := t.Context()

	path := editFile(t, "members:\n  a: x\n  b: y\n")
	s := newEditStorage(t, config.WithFile(path))

	cfg := s.Config()
	delete(cfg.Members, "a")
	require.NoError(t, s.Change(ctx, cfg, "members[a]"))

	assert.Equal(t, "members:\n  b: y\n", readFile(t, path))
}

// TestFileStorage_ChangeNone: nothing is written if the fields together fail
// the config, or a field can't be changed.
func TestFileStorage_ChangeNone(t *testing.T) {
	ctx := t.Context()

	check := config.WithFinalizer(defaults.NewSetter(func(c *editConfig) error {
		if c.Threshold < 0 {
			return errors.New("negative threshold")
		}

		return nil
	}))

	path := editFile(t, "id: x\nthreshold: 2\n")
	s := newEditStorage(t, config.WithFile(path), check)

	cfg := s.Config()
	cfg.Pins, cfg.Threshold = "p", -1
	require.ErrorIs(t, s.Change(ctx, cfg, "pins", "threshold"), storage.ErrInvalid)

	cfg = s.Config()
	cfg.Pins, cfg.ID = "p", "y"
	require.ErrorIs(t, s.Change(ctx, cfg, "pins", "id"), storage.ErrReadonlyField)

	cfg = s.Config()
	cfg.Secret = "s"
	require.ErrorIs(t, s.Change(ctx, cfg, "secret"), storage.ErrUnstored)

	require.Error(t, s.Change(ctx, s.Config(), "nope"))
	require.ErrorIs(t, s.Change(ctx, nil), storage.ErrInvalid)

	assert.Equal(t, "id: x\nthreshold: 2\n", readFile(t, path))
	assert.Empty(t, s.Config().Pins)
	assertNoTemp(t, filepath.Dir(path))
}

// TestFileStorage_ChangeCreatesFile: without a file, Change creates it at
// DefaultPath; with no change it creates none.
func TestFileStorage_ChangeCreatesFile(t *testing.T) {
	ctx := t.Context()
	dir := t.TempDir()

	s := newEditStorage(t, config.WithPaths(dir), config.WithExtension(".yaml", types.YAML))
	path := filepath.Join(dir, "app.yaml")
	assert.Equal(t, path, s.DefaultPath())

	cfg := s.Config()
	cfg.Pins, cfg.Threshold = "p", 2

	require.NoError(t, s.Change(ctx, cfg))
	assert.NoFileExists(t, path, "no fields, no change")

	require.NoError(t, s.Change(ctx, cfg, "pins", "threshold"))
	assert.Equal(t, "threshold: 2\npins: p\n", readFile(t, path))
	assert.Equal(t, path, s.Path())
	assertNoTemp(t, dir)
}

// TestFileStorage_DefaultPath: "" without a directory to create the file in.
func TestFileStorage_DefaultPath(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "missing")
	t.Setenv("HOME", missing)

	s := newEditStorage(t, config.WithPaths(missing))
	assert.Empty(t, s.DefaultPath())
}

// TestFileStorage_OmitEmptyNewEntry: with config.OmitEmpty a new map entry
// is written without its empty values; an entry with nothing else stays.
func TestFileStorage_OmitEmptyNewEntry(t *testing.T) {
	ctx := context.Background()
	path := write(t, "config.yaml", "members:\n  m1:\n    inbound: true\n")

	s, err := storage.NewFileStorage[*omitEmptyConfig](ctx, config.WithFile(path), config.OmitEmpty)
	require.NoError(t, err)

	require.NoError(t, s.Set(ctx, "members[m2]", &omitEmptyMember{Address: "a:1", TLS: omitEmptyTLS{Cert: "c"}}))
	require.NoError(t, s.Set(ctx, "members[m3]", &omitEmptyMember{}))

	data, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.Equal(t, "members:\n  m1:\n    inbound: true\n  m2:\n    address: a:1\n    tls:\n      cert: c\n  m3: {}\n", string(data))
	assert.Equal(t, "a:1", s.Config().Members["m2"].Address)
	assert.Contains(t, s.Config().Members, "m3")
}

func assertNoTemp(t *testing.T, dir string) {
	t.Helper()

	entries, err := os.ReadDir(dir)
	require.NoError(t, err)

	for _, e := range entries {
		assert.NotEqual(t, '.', rune(e.Name()[0]), "left behind: %s", e.Name())
	}
}
