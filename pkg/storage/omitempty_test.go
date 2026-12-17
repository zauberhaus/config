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

type omitEmptyTLS struct {
	Cert string `yaml:"cert" json:"cert"`
	Key  string `yaml:"key" json:"key"`
}

type omitEmptyMember struct {
	Address string       `yaml:"address" json:"address"`
	Inbound bool         `yaml:"inbound" json:"inbound"`
	TLS     omitEmptyTLS `yaml:"tls" json:"tls"`
}

type omitEmptyConfig struct {
	Threshold int                         `yaml:"threshold" json:"threshold"`
	Ratio     float64                     `yaml:"ratio" json:"ratio"`
	Store     string                      `yaml:"store" json:"store" default:"keys"`
	Pins      string                      `yaml:"pins" json:"pins"`
	PQ        bool                        `yaml:"pq" json:"pq"`
	Flags     []string                    `yaml:"flags" json:"flags" storage:"keepempty"`
	Address   string                      `yaml:"address" json:"address" storage:"keepempty"`
	Secret    string                      `yaml:"secret" json:"secret" storage:"-"`
	TLS       omitEmptyTLS                `yaml:"tls" json:"tls"`
	Members   map[string]*omitEmptyMember `yaml:"members" json:"members"`
	Sinks     []string                    `yaml:"sinks" json:"sinks"`
	Nothing   *string                     `yaml:"nothing" json:"nothing"`
}

func TestFileStorage_OmitEmpty(t *testing.T) {
	tests := map[string]struct {
		in, out string
	}{
		"config.yaml": {
			in:  "pins: p\nmembers:\n  m1:\n    inbound: true\n  m2: {}\n",
			out: "pins: p\nflags: []\naddress: \"\"\nmembers:\n  m1:\n    inbound: true\n  m2: {}\n",
		},
		"config.json": {
			in:  `{"pins": "p", "members": {"m1": {"inbound": true}, "m2": {}}}`,
			out: "{\n  \"pins\": \"p\",\n  \"flags\": [],\n  \"address\": \"\",\n  \"members\": {\n    \"m1\": {\n      \"inbound\": true\n    },\n    \"m2\": {}\n  }\n}\n",
		},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			ctx := t.Context()
			path := write(t, name, tt.in)

			s, err := storage.NewFileStorage[*omitEmptyConfig](ctx, config.WithFile(path), config.OmitEmpty)
			require.NoError(t, err)

			// emptied: left out, and its default again after a load
			require.NoError(t, s.Set(ctx, "store", ""))
			require.NoError(t, s.Set(ctx, "flags", []string{}))
			require.NoError(t, s.Set(ctx, "secret", "s"))
			require.NoError(t, s.Save(ctx))

			data, err := os.ReadFile(path)
			require.NoError(t, err)
			assert.Equal(t, tt.out, string(data))

			require.NoError(t, s.Load(ctx))
			assert.Equal(t, "keys", s.Config().Store)
			assert.Equal(t, "p", s.Config().Pins)
		})
	}
}

// TestFileStorage_WithoutOmitEmpty: without the option Save writes every
// setting, empty or not.
func TestFileStorage_WithoutOmitEmpty(t *testing.T) {
	ctx := t.Context()
	path := write(t, "config.yaml", "pins: p\n")

	s, err := storage.NewFileStorage[*omitEmptyConfig](ctx, config.WithFile(path))
	require.NoError(t, err)
	require.NoError(t, s.Save(ctx))

	data, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.Contains(t, string(data), "threshold: 0\n")
	assert.Contains(t, string(data), "nothing: null\n")
}

// TestFileStorage_DefaultPath: without a config file, the file Save creates.
func TestFileStorage_DefaultPath(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("HOME", dir)

	s, err := storage.NewFileStorage[*omitEmptyConfig](t.Context(), config.WithName("app"), config.WithPaths(dir))
	require.NoError(t, err)
	assert.Empty(t, s.(*storage.FileStorage[*omitEmptyConfig, omitEmptyConfig]).Path())

	want := s.(*storage.FileStorage[*omitEmptyConfig, omitEmptyConfig]).DefaultPath()
	assert.Equal(t, dir, filepath.Dir(want))

	require.NoError(t, s.Save(t.Context()))
	assert.Equal(t, want, s.(*storage.FileStorage[*omitEmptyConfig, omitEmptyConfig]).Path())
}
