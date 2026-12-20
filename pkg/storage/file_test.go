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
func write(t *testing.T, name string, data string) string {
	t.Helper()

	path := filepath.Join(t.TempDir(), name)
	require.NoError(t, os.WriteFile(path, []byte(data), 0o600))

	return path
}

func TestNewFileStorage(t *testing.T) {
	ctx := t.Context()

	for name, data := range files {
		t.Run(name, func(t *testing.T) {
			path := write(t, name, data)

			s, err := storage.NewFileStorage[*fileConfig](t.Context(), config.WithFile(path))
			require.NoError(t, err)
			assert.Equal(t, path, s.Path())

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
	assert.Equal(t, path, s.Path())

	// written as YAML
	require.NoError(t, s.Set(t.Context(), "port", 1))

	data, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.Equal(t, "{\"host\": \"h\", port: 1}\n", string(data))
}

// Set and Delete write the file at once; a new storage has what they wrote.
func TestFileStorage_SetDelete(t *testing.T) {
	ctx := t.Context()

	tests := map[string]string{
		"config.yaml": "host: db.example.com\ntags: [a, b, c]\nlabels:\n  env: prod\nsecret: s\nport: 9000\n",
		"config.json": "{\n  \"host\": \"db.example.com\",\n  \"tags\": [\n    \"a\",\n    \"b\",\n    \"c\"\n  ],\n  \"labels\": {\n    \"env\": \"prod\"\n  },\n  \"secret\": \"s\",\n  \"port\": 9000\n}\n",
	}

	for name, expected := range tests {
		t.Run(name, func(t *testing.T) {
			path := write(t, name, files[name])

			s, err := storage.NewFileStorage[*fileConfig](ctx, config.WithFile(path))
			require.NoError(t, err)

			require.NoError(t, s.Set(ctx, "port", "9000"))
			require.NoError(t, s.Set(ctx, "tags[2]", "c"))
			require.NoError(t, s.Set(ctx, "labels[env]", "prod"))
			require.NoError(t, s.Delete(ctx, "labels[team]"))

			data, err := os.ReadFile(path)
			require.NoError(t, err)
			assert.Equal(t, expected, string(data))

			// deleted from the file: the default again
			require.NoError(t, s.Set(ctx, "host", "other"))
			require.NoError(t, s.Delete(ctx, "host"))

			s2, err := storage.NewFileStorage[*fileConfig](ctx, config.WithFile(path))
			require.NoError(t, err)

			for _, st := range []storage.FileStorage[*fileConfig, fileConfig]{s, s2} {
				all, err := st.All(ctx)
				require.NoError(t, err)

				assert.Equal(t, map[string]any{
					"host":        "localhost",
					"port":        9000,
					"tags[0]":     "a",
					"tags[1]":     "b",
					"tags[2]":     "c",
					"labels[env]": "prod",
				}, all)
			}
		})
	}
}

func TestFileStorage_KeepsMode(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("no unix file modes")
	}

	path := write(t, "config.yaml", "host: h\n")
	require.NoError(t, os.Chmod(path, 0o640))

	s, err := storage.NewFileStorage[*fileConfig](t.Context(), config.WithFile(path))
	require.NoError(t, err)
	require.NoError(t, s.Set(t.Context(), "port", 1))

	fi, err := os.Stat(path)
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(0o640), fi.Mode().Perm())
}

func TestNewFileStorage_Errors(t *testing.T) {
	dir := t.TempDir()

	// a file given with config.WithFile has to exist: it isn't created
	for _, name := range []string{"config.yaml", "config.json", "config.toml", filepath.Join("missing", "config.yaml")} {
		path := filepath.Join(dir, name)

		_, err := storage.NewFileStorage[*fileConfig](t.Context(), config.WithFile(path))
		require.ErrorIs(t, err, os.ErrNotExist, name)
		assert.NoFileExists(t, path)
	}

	t.Chdir(dir)
	_, err := storage.NewFileStorage[*fileConfig](t.Context(), config.WithFile("sub/../config.yaml"))
	require.ErrorContains(t, err, "path traversal")

	_, err = storage.NewFileStorage[*fileConfig](t.Context(), config.WithFile(write(t, "config.yaml", "port: [\n")))
	require.Error(t, err)
}

// Without a config file, the storage has the defaults and the first Set
// creates the default file: YAML if an extension allows it.
func TestFileStorage_DefaultFile(t *testing.T) {
	tests := map[string]struct {
		options  []config.Option
		file     string
		expected string
	}{
		"yaml": {
			file:     "app.yaml",
			expected: "port: 9000\nhost: h\n",
		},
		"json only": {
			options:  []config.Option{config.WithExtension(".json", types.JSON)},
			file:     "app.json",
			expected: "{\n  \"port\": 9000,\n  \"host\": \"h\"\n}\n",
		},
		"first yaml extension": {
			options: []config.Option{config.WithExtensions([]types.Extension{
				{Name: ".json", FileType: types.JSON},
				{Name: ".yml", FileType: types.YAML},
			})},
			file:     "app.yml",
			expected: "port: 9000\nhost: h\n",
		},
		"extension": {
			options:  []config.Option{config.WithExtension(".yml", types.YAML)},
			file:     "app.yml",
			expected: "port: 9000\nhost: h\n",
		},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			ctx := t.Context()
			dir := t.TempDir()
			t.Setenv("HOME", t.TempDir())

			// the first directory doesn't exist
			options := append([]config.Option{
				config.WithPaths(filepath.Join(dir, "missing"), dir),
				config.WithName("app"),
			}, tt.options...)

			s, err := storage.NewFileStorage[*fileConfig](ctx, options...)
			require.NoError(t, err)
			assert.Empty(t, s.Path())

			all, err := s.All(ctx)
			require.NoError(t, err)
			assert.Equal(t, map[string]any{"host": "localhost", "port": 8080}, all)

			require.NoError(t, s.Set(ctx, "port", 9000))

			path := filepath.Join(dir, tt.file)
			assert.Equal(t, path, s.Path())

			if runtime.GOOS != "windows" {
				fi, err := os.Stat(path)
				require.NoError(t, err)
				assert.Equal(t, os.FileMode(0o600), fi.Mode().Perm())
			}

			// written again to the same file, found by a new storage
			require.NoError(t, s.Set(ctx, "host", "h"))

			data, err := os.ReadFile(path)
			require.NoError(t, err)
			assert.Equal(t, tt.expected, string(data))

			s2, err := storage.NewFileStorage[*fileConfig](ctx, options...)
			require.NoError(t, err)

			all, err = s2.All(ctx)
			require.NoError(t, err)
			assert.Equal(t, map[string]any{"host": "h", "port": 9000}, all)
		})
	}
}

func TestFileStorage_DefaultFileErrors(t *testing.T) {
	ctx := t.Context()
	dir := t.TempDir()
	t.Setenv("HOME", filepath.Join(dir, "home")) // doesn't exist

	// a file created since Load is edited, not overwritten
	s, err := storage.NewFileStorage[*fileConfig](ctx, config.WithPaths(dir), config.WithName("app"))
	require.NoError(t, err)

	path := filepath.Join(dir, "app.yaml")
	require.NoError(t, os.WriteFile(path, []byte("host: other # kept\n"), 0o600))
	require.NoError(t, s.Set(ctx, "port", 1))

	data, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.Equal(t, "host: other # kept\nport: 1\n", string(data))
	assert.Equal(t, "other", s.Config().Host)

	// no search directory exists: read-only
	s, err = storage.NewFileStorage[*fileConfig](ctx, config.WithPaths(filepath.Join(dir, "missing")), config.WithName("app"))
	require.NoError(t, err)
	assert.True(t, s.ReadOnly())

	err = s.Set(ctx, "port", 1)
	require.ErrorIs(t, err, storage.ErrReadOnly)
	require.ErrorContains(t, err, "no directory to create the config file app.yaml in")
	assert.Equal(t, 8080, s.Config().Port)
}

// Without a file, the default file has to be creatable.
func TestFileStorage_DefaultFileReadOnly(t *testing.T) {
	if runtime.GOOS == "windows" || os.Getuid() == 0 {
		t.Skip("needs unix permissions without root")
	}

	ctx := t.Context()
	dir := t.TempDir()
	t.Setenv("HOME", filepath.Join(dir, "home")) // doesn't exist

	require.NoError(t, os.Chmod(dir, 0o500))
	t.Cleanup(func() { _ = os.Chmod(dir, 0o700) })

	s, err := storage.NewFileStorage[*fileConfig](ctx, config.WithPaths(dir), config.WithName("app"))
	require.NoError(t, err)
	assert.True(t, s.ReadOnly())

	err = s.Set(ctx, "port", 1)
	require.ErrorIs(t, err, storage.ErrReadOnly)
	require.ErrorContains(t, err, "can't create "+filepath.Join(dir, "app.yaml"))

	// checked again by Load
	require.NoError(t, os.Chmod(dir, 0o700))
	require.NoError(t, s.Load(ctx))
	assert.False(t, s.ReadOnly())
	require.NoError(t, s.Set(ctx, "port", 1))
}

func TestFileStorage_Errors(t *testing.T) {
	file := write(t, "config.json", "{}")

	s, err := storage.NewFileStorage[*fileConfig](t.Context(), config.WithFile(file))
	require.NoError(t, err)

	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	_, err = s.All(ctx)
	require.ErrorIs(t, err, context.Canceled)
	_, err = s.Get(ctx, "host")
	require.ErrorIs(t, err, context.Canceled)
	require.ErrorIs(t, s.Set(ctx, "host", "h"), context.Canceled)
	require.ErrorIs(t, s.Delete(ctx, "host"), context.Canceled)

	ctx = t.Context()

	_, err = s.Get(ctx, "missing")
	require.Error(t, err)
	require.Error(t, s.Set(ctx, "missing", 1))
	require.Error(t, s.Set(ctx, "port", "x"))

	// nothing was written
	data, err := os.ReadFile(file)
	require.NoError(t, err)
	assert.Equal(t, "{}", string(data))

	// a file that doesn't load any more
	require.NoError(t, os.WriteFile(file, []byte("{"), 0o600))
	require.Error(t, s.Load(ctx))
	require.Error(t, s.Set(ctx, "port", 1))
}

func TestFileStorage_ReadOnly(t *testing.T) {
	if runtime.GOOS == "windows" || os.Getuid() == 0 {
		t.Skip("needs unix permissions without root")
	}

	ctx := t.Context()
	path := write(t, "config.yaml", "host: h\n")
	require.NoError(t, os.Chmod(path, 0o400))

	s, err := storage.NewFileStorage[*fileConfig](ctx, config.WithFile(path))
	require.NoError(t, err)
	assert.True(t, s.ReadOnly())

	err = s.Set(ctx, "port", 9000)
	require.ErrorIs(t, err, storage.ErrReadOnly)
	require.ErrorContains(t, err, path)
	require.ErrorIs(t, s.Delete(ctx, "host"), storage.ErrReadOnly)
	assert.Equal(t, 8080, s.Config().Port)

	data, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.Equal(t, "host: h\n", string(data))

	// checked again by Load
	require.NoError(t, os.Chmod(path, 0o600))
	require.NoError(t, s.Load(ctx))
	assert.False(t, s.ReadOnly())
	require.NoError(t, s.Set(ctx, "port", 9000))
	assert.Equal(t, 9000, s.Config().Port)
}

func TestFileStorage_NotReadOnly(t *testing.T) {
	path := write(t, "config.yaml", "host: h\n")

	s, err := storage.NewFileStorage[*fileConfig](t.Context(), config.WithFile(path))
	require.NoError(t, err)
	assert.False(t, s.ReadOnly())

	// no file yet: the check leaves no file behind
	t.Setenv("HOME", t.TempDir())
	dir := t.TempDir()
	s, err = storage.NewFileStorage[*fileConfig](t.Context(), config.WithPaths(dir), config.WithName("app"))
	require.NoError(t, err)
	assert.False(t, s.ReadOnly())

	entries, err := os.ReadDir(dir)
	require.NoError(t, err)
	assert.Empty(t, entries)
}
