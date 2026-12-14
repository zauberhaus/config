// Copyright 2026 Zauberhaus
// Licensed to Zauberhaus under one or more agreements.
// Zauberhaus licenses this file to you under the Apache 2.0 License.
// See the LICENSE file in the project root for more information.

package types_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/zauberhaus/config/pkg/types"
)

func TestGetFileType(t *testing.T) {
	noErrorAndEqual(t, types.JSON, "/etc/app.json")
	noErrorAndEqual(t, types.YAML, "app.yaml")
	noErrorAndEqual(t, types.YAML, "app.yml")
	noErrorAndEqual(t, types.UnknownFileType, "app.toml")
	noErrorAndEqual(t, types.UnknownFileType, "app")

	custom := types.Extension{Name: ".conf", FileType: types.YAML}
	noErrorAndEqual(t, types.YAML, "app.conf", custom)
	noErrorAndEqual(t, types.UnknownFileType, "app.json", custom) // only the extensions given
}

func TestGetFileType_Content(t *testing.T) {
	dir := t.TempDir()

	tests := []struct {
		name     string
		content  string
		expected types.FileType
	}{
		{"json mapping", `{"host": "x"}`, types.JSON},
		{"yaml mapping", "host: x\nport: 1\n", types.YAML},
		{"scalar", "host=somehost", types.UnknownFileType},
		{"json scalar", `"host"`, types.UnknownFileType},
		{"list", "- a\n- b\n", types.UnknownFileType},
		{"empty", "", types.UnknownFileType},
		{"comment", "# nothing\n", types.UnknownFileType},
		{"invalid", "{host: [", types.UnknownFileType},
	}

	for i, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			path := filepath.Join(dir, "config"+string(rune('a'+i))+".txt")
			if err := os.WriteFile(path, []byte(tt.content), 0o600); err != nil {
				t.Fatal(err)
			}

			noErrorAndEqual(t, tt.expected, path)
		})
	}

	_, err := types.GetFileType(dir)
	assert.ErrorContains(t, err, "is a directory")
}

func noErrorAndEqual(t *testing.T, expected types.FileType, path string, extensions ...types.Extension) {
	t.Helper()

	ft, err := types.GetFileType(path, extensions...)

	assert.NoError(t, err)
	assert.Equal(t, expected, ft)
}

func TestGetFileType_TooLarge(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config")
	data := append([]byte("host: x\n# "), make([]byte, 1<<20)...)
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}

	_, err := types.GetFileType(path)
	assert.ErrorContains(t, err, "is too large to detect its type")

	// the extension needs no detection
	yml := path + ".yml"
	if err := os.Rename(path, yml); err != nil {
		t.Fatal(err)
	}

	noErrorAndEqual(t, types.YAML, yml)
}
