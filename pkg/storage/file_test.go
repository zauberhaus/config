// Copyright 2026 Zauberhaus
// Licensed to Zauberhaus under one or more agreements.
// Zauberhaus licenses this file to you under the Apache 2.0 License.
// See the LICENSE file in the project root for more information.

package storage_test

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/zauberhaus/config"
	"github.com/zauberhaus/config/pkg/storage"
	"github.com/zauberhaus/config/pkg/types"
)

type fileConfig struct {
	Host   string            `default:"localhost" yaml:"host" json:"host"`
	Port   int               `default:"8080" yaml:"port" json:"port"`
	Tags   []string          `yaml:"tags,omitempty" json:"tags,omitempty"`
	Labels map[string]string `yaml:"labels,omitempty" json:"labels,omitempty"`
	Secret string            `env:"--" yaml:"secret,omitempty" json:"secret,omitempty"`
}

var files = map[string]string{
	"config.yaml": "host: db.example.com\ntags: [a, b]\nlabels:\n  team: core\nsecret: s\n",
	"config.json": `{"host": "db.example.com", "tags": ["a", "b"], "labels": {"team": "core"}, "secret": "s"}`,
}

// write writes a config file into a new directory.
func write(t *testing.T, name, data string) string {
	t.Helper()

	path := filepath.Join(t.TempDir(), name)
	require.NoError(t, os.WriteFile(path, []byte(data), 0o600))

	return path
}

func TestNewFileStorage(t *testing.T) {
	ctx := context.Background()

	for name, data := range files {
		t.Run(name, func(t *testing.T) {
			path := write(t, name, data)

			s, err := storage.NewFileStorage[*fileConfig](t.Context(), config.WithFile(path))
			require.NoError(t, err)

			assert.Equal(t, path, s.(*storage.FileStorage[*fileConfig, fileConfig]).Path())

			all, err := s.All(ctx)
			require.NoError(t, err)

			// the default port, the secret left out
			assert.Equal(t, map[string]any{
				"host":         "db.example.com",
				"port":         8080,
				"tags[0]":      "a",
				"tags[1]":      "b",
				"labels[team]": "core",
			}, all)

			v, err := s.Get(ctx, "Secret")
			require.NoError(t, err)
			assert.Equal(t, "s", v)
		})
	}
}

func TestNewFileStorage_Extension(t *testing.T) {
	path := write(t, "settings.conf", `{"host": "h"}`)

	s, err := storage.NewFileStorage[*fileConfig](t.Context(),
		config.WithPaths(filepath.Dir(path)),
		config.WithName("settings"),
		config.WithExtension(".conf", types.YAML),
	)
	require.NoError(t, err)
	assert.Equal(t, path, s.(*storage.FileStorage[*fileConfig, fileConfig]).Path())

	// saved as YAML
	require.NoError(t, s.Set(context.Background(), "port", 1))
	require.NoError(t, s.Save(t.Context()))

	data, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.Equal(t, "host: h\nport: 1\n", string(data))
}

func TestFileStorage_SetDelete(t *testing.T) {
	ctx := t.Context()

	file := write(t, "config.yaml", files["config.yaml"])

	s, err := storage.NewFileStorage[*fileConfig](t.Context(), config.WithFile(file))
	require.NoError(t, err)

	require.NoError(t, s.Set(ctx, "port", "9000"))
	require.NoError(t, s.Set(ctx, "tags[2]", "c"))
	require.NoError(t, s.Set(ctx, "labels[env]", "prod"))
	require.NoError(t, s.Delete(ctx, "labels[team]"))
	require.NoError(t, s.Delete(ctx, "host"))

	all, err := s.All(ctx)
	require.NoError(t, err)

	assert.Equal(t, map[string]any{
		"host":        "",
		"port":        9000,
		"tags[0]":     "a",
		"tags[1]":     "b",
		"tags[2]":     "c",
		"labels[env]": "prod",
	}, all)
}

func TestFileStorage_SaveLoad(t *testing.T) {
	ctx := context.Background()

	for name, data := range files {
		t.Run(name, func(t *testing.T) {
			path := write(t, name, data)
			s, err := storage.NewFileStorage[*fileConfig](t.Context(), config.WithFile(path))
			require.NoError(t, err)

			require.NoError(t, s.Set(ctx, "port", 9000))
			require.NoError(t, s.Set(ctx, "labels[env]", "prod"))
			require.NoError(t, s.Save(t.Context()))

			// unsaved changes are dropped by Load
			require.NoError(t, s.Set(ctx, "host", "other"))
			require.NoError(t, s.Load(t.Context()))

			s2, err := storage.NewFileStorage[*fileConfig](t.Context(), config.WithFile(path))
			require.NoError(t, err)

			for _, st := range []storage.ConfigStorage{s, s2} {
				all, err := st.All(ctx)
				require.NoError(t, err)

				assert.Equal(t, map[string]any{
					"host":         "db.example.com",
					"port":         9000,
					"tags[0]":      "a",
					"tags[1]":      "b",
					"labels[env]":  "prod",
					"labels[team]": "core",
				}, all)
			}
		})
	}
}

func TestFileStorage_SaveFormat(t *testing.T) {
	tests := map[string]string{
		"config.yaml": "host: h\nport: 1\ntags:\n  - a\n",
		"config.json": "{\n  \"host\": \"h\",\n  \"port\": 1,\n  \"tags\": [\n    \"a\"\n  ]\n}\n",
	}

	for name, expected := range tests {
		t.Run(name, func(t *testing.T) {
			path := write(t, name, expected)
			s, err := storage.NewFileStorage[*fileConfig](t.Context(), config.WithFile(path))
			require.NoError(t, err)

			require.NoError(t, os.WriteFile(path, nil, 0o600))
			require.NoError(t, s.Save(t.Context()))

			data, err := os.ReadFile(path)
			require.NoError(t, err)
			assert.Equal(t, expected, string(data))
		})
	}
}

func TestFileStorage_SaveKeepsMode(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("no unix file modes")
	}

	path := write(t, "config.yaml", "host: h\n")
	require.NoError(t, os.Chmod(path, 0o640))

	s, err := storage.NewFileStorage[*fileConfig](t.Context(), config.WithFile(path))
	require.NoError(t, err)
	require.NoError(t, s.Save(t.Context()))

	fi, err := os.Stat(path)
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(0o640), fi.Mode().Perm())
}

func TestFileStorage_SaveError(t *testing.T) {
	if runtime.GOOS == "windows" || os.Getuid() == 0 {
		t.Skip("needs unix permissions without root")
	}

	path := write(t, "config.yaml", "host: h\n")
	s, err := storage.NewFileStorage[*fileConfig](t.Context(), config.WithFile(path))
	require.NoError(t, err)

	require.NoError(t, os.Chmod(path, 0o400))
	require.Error(t, s.Save(t.Context()))
}

func TestNewFileStorage_Errors(t *testing.T) {
	_, err := storage.NewFileStorage[*fileConfig](t.Context(), config.WithFile(filepath.Join(t.TempDir(), "missing.yaml")))
	require.ErrorIs(t, err, os.ErrNotExist)

	_, err = storage.NewFileStorage[*fileConfig](t.Context(), config.WithFile(write(t, "config.yaml", "port: [\n")))
	require.Error(t, err)

	_, err = storage.NewFileStorage[*fileConfig](t.Context(), config.WithPaths(t.TempDir()), config.WithName("none"))
	require.Error(t, err)
}

func TestFileStorage_Errors(t *testing.T) {
	file := write(t, "config.json", "{}")

	s, err := storage.NewFileStorage[*fileConfig](t.Context(), config.WithFile(file))
	require.NoError(t, err)

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	_, err = s.All(ctx)
	require.ErrorIs(t, err, context.Canceled)
	_, err = s.Get(ctx, "host")
	require.ErrorIs(t, err, context.Canceled)
	require.ErrorIs(t, s.Set(ctx, "host", "h"), context.Canceled)
	require.ErrorIs(t, s.Delete(ctx, "host"), context.Canceled)

	ctx = context.Background()

	_, err = s.Get(ctx, "missing")
	require.Error(t, err)
	require.Error(t, s.Set(ctx, "missing", 1))
	require.Error(t, s.Set(ctx, "port", "x"))
}
