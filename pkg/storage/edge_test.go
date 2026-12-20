// Copyright 2026 Zauberhaus
// Licensed to Zauberhaus under one or more agreements.
// Zauberhaus licenses this file to you under the Apache 2.0 License.
// See the LICENSE file in the project root for more information.

package storage_test

import (
	"context"
	"os"
	"runtime"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/zauberhaus/config"
	"github.com/zauberhaus/config/pkg/defaults"
	"github.com/zauberhaus/config/pkg/storage"
)

type tagConfig struct {
	MaxConns int               `yaml:"max_conns" json:"max_conns" default:"5"`
	Hosts    map[string]string `yaml:"hosts" json:"hosts"`
	Plain    string
	Limit    *int `yaml:"limit" json:"limit"`
	TLS      struct {
		Cert string `yaml:"cert" json:"cert"`
	} `yaml:"tls" json:"tls"`
}

// TestFileStorage_DeleteZero: Delete removes a setting whose value is
// already the zero value, by its name in the file, so it gets its default.
func TestFileStorage_DeleteZero(t *testing.T) {
	tests := map[string]struct {
		in, out string
	}{
		"config.yaml": {in: "max_conns: 0\nplain: \"\"\nhosts:\n  a: x\n", out: "hosts:\n  a: x\n"},
		"config.json": {in: `{"max_conns": 0, "Plain": "", "hosts": {"a": "x"}}`, out: "{\n  \"hosts\": {\n    \"a\": \"x\"\n  }\n}\n"},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			ctx := t.Context()
			path := write(t, name, tt.in)

			s, err := storage.NewFileStorage[*tagConfig](ctx, config.WithFile(path))
			require.NoError(t, err)
			assert.Equal(t, 0, s.Config().MaxConns)

			require.NoError(t, s.Delete(ctx, "maxconns"))
			require.NoError(t, s.Delete(ctx, "plain"))
			require.NoError(t, s.Delete(ctx, "hosts[missing]"))

			assert.Equal(t, tt.out, readFile(t, path))
			assert.Equal(t, 5, s.Config().MaxConns, "the default again")
		})
	}
}

// TestFileStorage_SetOverScalar: a mapping replaces a null or scalar on the
// way to a key.
func TestFileStorage_SetOverScalar(t *testing.T) {
	ctx := t.Context()
	path := write(t, "config.yaml", "tls: null\n")

	s, err := storage.NewFileStorage[*tagConfig](ctx, config.WithFile(path))
	require.NoError(t, err)
	require.NoError(t, s.Set(ctx, "tls.cert", "c"))

	assert.Equal(t, "tls:\n  cert: c\n", readFile(t, path))
}

// TestFileStorage_OmitEmptyKinds: zero numbers and null pointers are left
// out like empty strings; a default from config.WithDefaults counts too.
func TestFileStorage_OmitEmptyKinds(t *testing.T) {
	ctx := t.Context()
	path := write(t, "config.yaml", "limit: 3\nplain: p\nhosts:\n  a: x\n")

	dyn := config.WithDefaults(defaults.NewSetter(func(c *tagConfig) error {
		c.Plain = "dynamic"
		return nil
	}))

	s, err := storage.NewFileStorage[*tagConfig](ctx, config.WithFile(path), config.OmitEmpty, dyn)
	require.NoError(t, err)

	require.NoError(t, s.Set(ctx, "limit", nil))
	require.NoError(t, s.Set(ctx, "maxconns", 0)) // default 5: written
	require.NoError(t, s.Set(ctx, "plain", ""))   // default from WithDefaults: written

	assert.Equal(t, "plain: \"\"\nhosts:\n  a: x\nmax_conns: 0\n", readFile(t, path))
	assert.Nil(t, s.Config().Limit)
	assert.Equal(t, 0, s.Config().MaxConns)

	require.NoError(t, s.Delete(ctx, "plain"))
	assert.Equal(t, "dynamic", s.Config().Plain)
}

// TestFileStorage_ChangeErrors: Change of a read-only storage, or with a
// canceled context, writes nothing.
func TestFileStorage_ChangeErrors(t *testing.T) {
	if runtime.GOOS == "windows" || os.Getuid() == 0 {
		t.Skip("needs unix permissions without root")
	}

	ctx := t.Context()
	path := write(t, "config.yaml", "host: h\n")
	require.NoError(t, os.Chmod(path, 0o400))

	s, err := storage.NewFileStorage[*fileConfig](ctx, config.WithFile(path))
	require.NoError(t, err)

	cfg := s.Config()
	cfg.Port = 1
	require.ErrorIs(t, s.Change(ctx, cfg, "port"), storage.ErrReadOnly)

	canceled, cancel := context.WithCancel(ctx)
	cancel()
	require.ErrorIs(t, s.Change(canceled, cfg, "port"), context.Canceled)

	assert.Equal(t, "host: h\n", readFile(t, path))
}

// TestFileStorage_Concurrent: concurrent changes are all written.
func TestFileStorage_Concurrent(t *testing.T) {
	ctx := t.Context()
	path := write(t, "config.yaml", "host: h\n")

	s, err := storage.NewFileStorage[*fileConfig](ctx, config.WithFile(path))
	require.NoError(t, err)

	var wg sync.WaitGroup

	for _, k := range []string{"a", "b", "c", "d"} {
		wg.Go(func() {
			assert.NoError(t, s.Set(ctx, "labels["+k+"]", k))
			_, _ = s.Get(ctx, "labels")
			_ = s.Config()
		})
	}

	wg.Wait()

	assert.Equal(t, map[string]string{"a": "a", "b": "b", "c": "c", "d": "d"}, s.Config().Labels)
}

// TestConfigStorage_Collections: lists and maps as a JSON storage returns
// them are converted to the field types; a mismatch is an error without the
// value.
func TestConfigStorage_Collections(t *testing.T) {
	ctx := t.Context()

	cs, err := storage.NewConfigStorage[*fileConfig](ctx, newMemStorage(map[string]any{
		"tags":   []any{"a", "b"},
		"labels": map[string]any{"team": "core"},
	}))
	require.NoError(t, err)
	assert.Equal(t, []string{"a", "b"}, cs.Config().Tags)
	assert.Equal(t, map[string]string{"team": "core"}, cs.Config().Labels)

	_, err = storage.NewConfigStorage[*fileConfig](ctx, newMemStorage(map[string]any{
		"labels": []any{"secret-value"},
	}))
	require.ErrorContains(t, err, "labels: can't set a []interface {}")
	assert.NotContains(t, err.Error(), "secret-value")
}

// TestFileStorage_DeleteDottedKey: Delete finds a setting below a map key
// with a dot or a quoted bracket, also if its value is already empty.
func TestFileStorage_DeleteDottedKey(t *testing.T) {
	ctx := t.Context()
	path := write(t, "config.yaml", "members:\n  a.b:\n    address: \"\"\n    inbound: true\n  x]y:\n    address: \"\"\n    inbound: true\n")

	s, err := storage.NewFileStorage[*omitEmptyConfig](ctx, config.WithFile(path))
	require.NoError(t, err)

	require.NoError(t, s.Delete(ctx, "members[a.b].address"))
	require.NoError(t, s.Delete(ctx, `members["x]y"].address`))

	assert.Equal(t, "members:\n  a.b:\n    inbound: true\n  x]y:\n    inbound: true\n", readFile(t, path))
}
