// Copyright 2026 Zauberhaus
// Licensed to Zauberhaus under one or more agreements.
// Zauberhaus licenses this file to you under the Apache 2.0 License.
// See the LICENSE file in the project root for more information.

package storage_test

import (
	"os"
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
	Flags     []string                    `yaml:"flags" json:"flags" default:"[\"f\"]"`
	Address   string                      `yaml:"address" json:"address"`
	Secret    string                      `yaml:"secret" json:"secret" storage:"-"`
	TLS       omitEmptyTLS                `yaml:"tls" json:"tls"`
	Members   map[string]*omitEmptyMember `yaml:"members" json:"members"`
	Sinks     []string                    `yaml:"sinks" json:"sinks"`
	Nothing   *string                     `yaml:"nothing" json:"nothing"`
}

// TestFileStorage_OmitEmpty: with config.OmitEmpty a setting changed to an
// empty value is removed from the file if its default is empty too; one with
// a default and a map entry stay. Delete resets a setting to its default.
func TestFileStorage_OmitEmpty(t *testing.T) {
	tests := map[string]struct {
		in, out string
	}{
		"config.yaml": {
			in:  "store: other\npins: p\nflags: [a]\naddress: x\ntls:\n  cert: c\n  key: k\nmembers:\n  m1:\n    inbound: true\n",
			out: "store: \"\"\npins: p\nflags: []\ntls:\n  key: k\nmembers:\n  m1: {}\n",
		},
		"config.json": {
			in:  `{"store": "other", "pins": "p", "flags": ["a"], "address": "x", "tls": {"cert": "c", "key": "k"}, "members": {"m1": {"inbound": true}}}`,
			out: "{\n  \"store\": \"\",\n  \"pins\": \"p\",\n  \"flags\": [],\n  \"tls\": {\n    \"key\": \"k\"\n  },\n  \"members\": {\n    \"m1\": {}\n  }\n}\n",
		},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			ctx := t.Context()
			path := write(t, name, tt.in)

			s, err := storage.NewFileStorage[*omitEmptyConfig](ctx, config.WithFile(path), config.OmitEmpty)
			require.NoError(t, err)

			require.NoError(t, s.Set(ctx, "store", ""))
			require.NoError(t, s.Set(ctx, "flags", []string{}))
			require.NoError(t, s.Set(ctx, "address", ""))
			require.NoError(t, s.Set(ctx, "tls.cert", ""))
			require.NoError(t, s.Set(ctx, "members[m1].inbound", false))
			require.NoError(t, s.Set(ctx, "threshold", 0)) // not in the file, unchanged

			data, err := os.ReadFile(path)
			require.NoError(t, err)
			assert.Equal(t, tt.out, string(data))

			assert.Empty(t, s.Config().Store, "what Set set")
			assert.Equal(t, "p", s.Config().Pins)
			assert.Empty(t, s.Config().Flags)

			require.NoError(t, s.Delete(ctx, "store"))
			assert.Equal(t, "keys", s.Config().Store, "the default again")

			// a struct with nothing left goes too, a map entry stays
			require.NoError(t, s.Set(ctx, "tls.key", ""))
			require.NoError(t, s.Set(ctx, "members[m1].tls.cert", ""))

			data, err = os.ReadFile(path)
			require.NoError(t, err)
			assert.NotContains(t, string(data), "tls")
			assert.Contains(t, string(data), "m1")
		})
	}
}

// TestFileStorage_WithoutOmitEmpty: without the option an empty value is
// written to the file.
func TestFileStorage_WithoutOmitEmpty(t *testing.T) {
	ctx := t.Context()
	path := write(t, "config.yaml", "store: other\npins: p\n")

	s, err := storage.NewFileStorage[*omitEmptyConfig](ctx, config.WithFile(path))
	require.NoError(t, err)
	require.NoError(t, s.Set(ctx, "store", ""))
	require.NoError(t, s.Set(ctx, "pq", false))

	data, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.Equal(t, "store: \"\"\npins: p\n", string(data))
	assert.Empty(t, s.Config().Store)
}
