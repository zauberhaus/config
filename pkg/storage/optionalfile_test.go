// Copyright 2026 Zauberhaus
// Licensed to Zauberhaus under one or more agreements.
// Zauberhaus licenses this file to you under the Apache 2.0 License.
// See the LICENSE file in the project root for more information.

package storage_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/zauberhaus/config"
	"github.com/zauberhaus/config/pkg/storage"
)

func TestFileStorage_OptionalFile(t *testing.T) {
	ctx := t.Context()
	path := filepath.Join(t.TempDir(), "app", "settings.json")

	// without the option the file has to exist
	_, err := storage.NewFileStorage[*omitEmptyConfig](ctx, config.WithFile(path))
	require.Error(t, err)

	s, err := storage.NewFileStorage[*omitEmptyConfig](ctx, config.WithFile(path), config.OptionalFile, config.OmitEmpty)
	require.NoError(t, err)
	assert.Equal(t, "keys", s.Config().Store, "the defaults")
	assert.False(t, s.ReadOnly())

	require.NoError(t, s.Set(ctx, "pins", "p"))
	require.NoError(t, s.Save(ctx))

	fi, err := os.Stat(path)
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(0o600), fi.Mode().Perm())
	di, err := os.Stat(filepath.Dir(path))
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(0o700), di.Mode().Perm())

	s, err = storage.NewFileStorage[*omitEmptyConfig](ctx, config.WithFile(path), config.OptionalFile)
	require.NoError(t, err)
	assert.Equal(t, "p", s.Config().Pins)
}
