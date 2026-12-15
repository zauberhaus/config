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

			if fs, ok := s.(*storage.FileStorage[*fileConfig, fileConfig]); ok {
				assert.Equal(t, path, fs.Path())
			}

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

	if fs, ok := s.(*storage.FileStorage[*fileConfig, fileConfig]); ok {
		assert.Equal(t, path, fs.Path())
	}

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

			for _, st := range []storage.ConfigStorage[*fileConfig, fileConfig]{s, s2} {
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

// Without a config file, the storage has the defaults and Save creates the
// first default file.
func TestFileStorage_DefaultFile(t *testing.T) {
	tests := map[string]struct {
		options  []config.Option
		file     string
		expected string
	}{
		"json": {
			file:     "app.json",
			expected: "{\n  \"host\": \"localhost\",\n  \"port\": 9000\n}\n",
		},
		"extension": {
			options:  []config.Option{config.WithExtension(".yml", types.YAML)},
			file:     "app.yml",
			expected: "host: localhost\nport: 9000\n",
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

			fs := s.(*storage.FileStorage[*fileConfig, fileConfig])
			assert.Empty(t, fs.Path())

			all, err := s.All(ctx)
			require.NoError(t, err)
			assert.Equal(t, map[string]any{"host": "localhost", "port": 8080}, all)

			require.NoError(t, s.Set(ctx, "port", 9000))
			require.NoError(t, s.Save(ctx))

			path := filepath.Join(dir, tt.file)
			assert.Equal(t, path, fs.Path())

			data, err := os.ReadFile(path)
			require.NoError(t, err)
			assert.Equal(t, tt.expected, string(data))

			if runtime.GOOS != "windows" {
				fi, err := os.Stat(path)
				require.NoError(t, err)
				assert.Equal(t, os.FileMode(0o600), fi.Mode().Perm())
			}

			// saved again to the same file, found by a new storage
			require.NoError(t, s.Set(ctx, "host", "h"))
			require.NoError(t, s.Save(ctx))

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

	// a file created since Load isn't overwritten
	s, err := storage.NewFileStorage[*fileConfig](ctx, config.WithPaths(dir), config.WithName("app"))
	require.NoError(t, err)

	path := filepath.Join(dir, "app.json")
	require.NoError(t, os.WriteFile(path, []byte(`{"host": "other"}`), 0o600))
	require.ErrorIs(t, s.Save(ctx), os.ErrExist)

	data, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.JSONEq(t, `{"host": "other"}`, string(data))

	// no search directory exists: read-only
	s, err = storage.NewFileStorage[*fileConfig](ctx, config.WithPaths(filepath.Join(dir, "missing")), config.WithName("app"))
	require.NoError(t, err)
	assert.True(t, s.(*storage.FileStorage[*fileConfig, fileConfig]).ReadOnly())

	err = s.Save(ctx)
	require.ErrorIs(t, err, storage.ErrReadOnly)
	require.ErrorContains(t, err, "no directory to create the config file app.json in")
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
	assert.True(t, s.(*storage.FileStorage[*fileConfig, fileConfig]).ReadOnly())

	err = s.Save(ctx)
	require.ErrorIs(t, err, storage.ErrReadOnly)
	require.ErrorContains(t, err, "can't create "+filepath.Join(dir, "app.json"))

	// checked again by Load
	require.NoError(t, os.Chmod(dir, 0o700))
	require.NoError(t, s.Load(ctx))
	assert.False(t, s.(*storage.FileStorage[*fileConfig, fileConfig]).ReadOnly())
	require.NoError(t, s.Save(ctx))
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

func TestFileStorage_ReadOnly(t *testing.T) {
	if runtime.GOOS == "windows" || os.Getuid() == 0 {
		t.Skip("needs unix permissions without root")
	}

	ctx := t.Context()
	path := write(t, "config.yaml", "host: h\n")
	require.NoError(t, os.Chmod(path, 0o400))

	s, err := storage.NewFileStorage[*fileConfig](ctx, config.WithFile(path))
	require.NoError(t, err)

	fs := s.(*storage.FileStorage[*fileConfig, fileConfig])
	assert.True(t, fs.ReadOnly())

	// changes in memory still work, Save doesn't
	require.NoError(t, s.Set(ctx, "port", 9000))
	require.ErrorIs(t, s.Save(ctx), storage.ErrReadOnly)

	data, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.Equal(t, "host: h\n", string(data))

	// checked again by Load
	require.NoError(t, os.Chmod(path, 0o600))
	require.NoError(t, s.Load(ctx))
	assert.False(t, fs.ReadOnly())
	require.NoError(t, s.Save(ctx))
}

func TestFileStorage_NotReadOnly(t *testing.T) {
	path := write(t, "config.yaml", "host: h\n")

	s, err := storage.NewFileStorage[*fileConfig](t.Context(), config.WithFile(path))
	require.NoError(t, err)
	assert.False(t, s.(*storage.FileStorage[*fileConfig, fileConfig]).ReadOnly())

	// no file yet: the check leaves no file behind
	t.Setenv("HOME", t.TempDir())
	dir := t.TempDir()
	s, err = storage.NewFileStorage[*fileConfig](t.Context(), config.WithPaths(dir), config.WithName("app"))
	require.NoError(t, err)
	assert.False(t, s.(*storage.FileStorage[*fileConfig, fileConfig]).ReadOnly())

	entries, err := os.ReadDir(dir)
	require.NoError(t, err)
	assert.Empty(t, entries)
}
