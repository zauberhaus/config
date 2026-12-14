// Copyright 2026 Zauberhaus
// Licensed to Zauberhaus under one or more agreements.
// Zauberhaus licenses this file to you under the Apache 2.0 License.
// See the LICENSE file in the project root for more information.

//go:build unix

package types_test

import (
	"path/filepath"
	"syscall"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/zauberhaus/config/pkg/types"
)

// A FIFO isn't opened to detect its type: it would block.
func TestGetFileType_FIFO(t *testing.T) {
	dir := t.TempDir()

	fifo := filepath.Join(dir, "config")
	require.NoError(t, syscall.Mkfifo(fifo, 0o600))

	_, err := types.GetFileType(fifo)
	assert.ErrorContains(t, err, "is not a regular file")

	// with an extension it isn't opened at all
	yaml := filepath.Join(dir, "config.yaml")
	require.NoError(t, syscall.Mkfifo(yaml, 0o600))

	ft, err := types.GetFileType(yaml)
	require.NoError(t, err)
	assert.Equal(t, types.YAML, ft)
}
