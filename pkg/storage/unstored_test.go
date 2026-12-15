// Copyright 2026 Zauberhaus
// Licensed to Zauberhaus under one or more agreements.
// Zauberhaus licenses this file to you under the Apache 2.0 License.
// See the LICENSE file in the project root for more information.

package storage_test

import (
	"os"
	"testing"

	"github.com/spf13/pflag"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/zauberhaus/config"
	"github.com/zauberhaus/config/pkg/flags"
	"github.com/zauberhaus/config/pkg/storage"
)

type unstoredSink struct {
	Type  string `yaml:"type" json:"type"`
	Token string `yaml:"token" json:"token" storage:"-"`
}

type UnstoredBase struct {
	Base   string `yaml:"base" json:"base"`
	Hidden string `yaml:"hidden" json:"hidden" storage:"-"`
}

type unstoredConfig struct {
	UnstoredBase `yaml:",inline"`

	Host    string                   `yaml:"host" json:"host"`
	Secret  string                   `yaml:"secret" json:"secret" default:"s0" storage:"-"`
	Sinks   []unstoredSink           `yaml:"sinks" json:"sinks"`
	Members map[string]*unstoredSink `yaml:"members" json:"members"`
	Big     int64                    `yaml:"big" json:"big"`
	Ratio   float64                  `yaml:"ratio" json:"ratio"`
	Note    string                   `yaml:"note" json:"note"`
	Nothing *string                  `yaml:"nothing" json:"nothing"`
}

func TestFileStorage_Unstored(t *testing.T) {
	tests := map[string]struct {
		in, out string
	}{
		"config.yaml": {
			in:  "base: b\nhidden: file\nhost: h\nsecret: file\nsinks:\n  - type: a\n    token: file\nmembers:\n  m1:\n    type: c\n    token: file\n",
			out: "base: b\nhost: h\nsinks:\n  - type: a\nmembers:\n  m1:\n    type: c\nbig: 9007199254740993\nratio: 0.5\nnote: <a> & \"b\"\nnothing: null\n",
		},
		"config.json": {
			in: `{"base": "b", "hidden": "file", "host": "h", "secret": "file", "sinks": [{"type": "a", "token": "file"}], "members": {"m1": {"type": "c", "token": "file"}}}`,
			out: "{\n  \"base\": \"b\",\n  \"host\": \"h\",\n  \"sinks\": [\n    {\n      \"type\": \"a\"\n    }\n  ],\n" +
				"  \"members\": {\n    \"m1\": {\n      \"type\": \"c\"\n    }\n  },\n" +
				"  \"big\": 9007199254740993,\n  \"ratio\": 0.5,\n  \"note\": \"\\u003ca\\u003e \\u0026 \\\"b\\\"\",\n  \"nothing\": null\n}\n",
		},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			ctx := t.Context()
			path := write(t, name, tt.in)

			s, err := storage.NewFileStorage[*unstoredConfig](ctx, config.WithFile(path))
			require.NoError(t, err)

			// not loaded from the file
			cfg := s.Config()
			assert.Equal(t, "s0", cfg.Secret)
			assert.Empty(t, cfg.Hidden)
			assert.Equal(t, []unstoredSink{{Type: "a"}}, cfg.Sinks)
			assert.Equal(t, &unstoredSink{Type: "c"}, cfg.Members["m1"])

			// not saved to the file
			require.NoError(t, s.Set(ctx, "secret", "changed"))
			require.NoError(t, s.Set(ctx, "unstoredbase.hidden", "changed"))
			require.NoError(t, s.Set(ctx, "sinks[0].token", "changed"))
			require.NoError(t, s.Set(ctx, "members[m1].token", "changed"))
			require.NoError(t, s.Set(ctx, "big", int64(9007199254740993)))
			require.NoError(t, s.Set(ctx, "ratio", 0.5))
			require.NoError(t, s.Set(ctx, "note", `<a> & "b"`))
			require.NoError(t, s.Save(ctx))

			data, err := os.ReadFile(path)
			require.NoError(t, err)
			assert.Equal(t, tt.out, string(data))

			// kept in memory until Load
			assert.Equal(t, "changed", s.Config().Secret)
			require.NoError(t, s.Load(ctx))
			assert.Equal(t, "s0", s.Config().Secret)
			assert.Equal(t, int64(9007199254740993), s.Config().Big)
		})
	}
}

func TestConfigStorage_Unstored(t *testing.T) {
	ctx := t.Context()

	mem := newMemStorage(map[string]any{
		"host":                "h",
		"secret":              "mem",
		"unstoredbase.hidden": "mem",
		"sinks[0].type":       "a",
		"sinks[0].token":      "mem",
		"members[m1].token":   "mem",
	})

	s, err := storage.NewConfigStorage[*unstoredConfig](ctx, mem)
	require.NoError(t, err)

	cfg := s.Config()
	assert.Equal(t, "h", cfg.Host)
	assert.Empty(t, cfg.Secret)
	assert.Empty(t, cfg.Hidden)
	assert.Equal(t, []unstoredSink{{Type: "a"}}, cfg.Sinks)
	assert.Empty(t, cfg.Members)

	empty := newMemStorage(map[string]any{})
	s, err = storage.NewConfigStorage[*unstoredConfig](ctx, empty)
	require.NoError(t, err)

	require.NoError(t, s.Set(ctx, "host", "h2"))
	require.NoError(t, s.Set(ctx, "secret", "x"))
	require.NoError(t, s.Set(ctx, "sinks[0].token", "x"))
	require.NoError(t, s.Save(ctx))

	all, err := empty.All(ctx)
	require.NoError(t, err)
	assert.Equal(t, "h2", all["host"])
	assert.NotContains(t, all, "secret")
	assert.NotContains(t, all, "sinks[0].token")
	assert.Contains(t, all, "sinks[0].type")
}

func TestFileStorage_UnstoredFlag(t *testing.T) {
	ctx := t.Context()
	path := write(t, "config.yaml", "host: h\nsecret: file\n")

	fs := pflag.NewFlagSet("test", pflag.ContinueOnError)
	fs.String("secret", "", "")
	require.NoError(t, fs.Parse([]string{"--secret", "flag"}))

	fl := flags.NewFlagList(nil)
	require.NoError(t, fl.BindFlag(fs, "Secret", fs.Lookup("secret")))

	s, err := storage.NewFileStorage[*unstoredConfig](ctx, config.WithFile(path), config.WithFlags(fl))
	require.NoError(t, err)

	// set by the flag, but not written to the file
	assert.Equal(t, "flag", s.Config().Secret)

	require.NoError(t, s.Save(ctx))

	data, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.NotContains(t, string(data), "secret")
	assert.Contains(t, string(data), "host: h\n")

	// the flag sets it again on Load
	require.NoError(t, s.Load(ctx))
	assert.Equal(t, "flag", s.Config().Secret)
}

// level marshals itself: its tagged field is written as MarshalText writes it.
type level struct {
	Name  string
	Debug bool `storage:"-"`
}

func (l level) MarshalText() ([]byte, error) { return []byte(l.Name), nil }

func (l *level) UnmarshalText(b []byte) error { l.Name = string(b); return nil }

type JSONBase struct {
	Base   string `json:"base"`
	Hidden string `json:"hidden" storage:"-"`
}

type jsonConfig struct {
	JSONBase
	Host    string `json:"host"`
	Ignored string `json:"-" storage:"-"`
	Plain   string `storage:"-"`
	Keep    string
	Level   level `json:"level"`
	private string
}

func TestFileStorage_UnstoredJSON(t *testing.T) {
	ctx := t.Context()
	path := write(t, "config.json", `{"base": "b", "hidden": "file", "host": "h", "Plain": "file", "Keep": "k", "level": "info"}`)

	s, err := storage.NewFileStorage[*jsonConfig](ctx, config.WithFile(path))
	require.NoError(t, err)

	cfg := s.Config()
	assert.Equal(t, "b", cfg.Base)
	assert.Empty(t, cfg.Hidden)
	assert.Empty(t, cfg.Plain)
	assert.Equal(t, "k", cfg.Keep)
	assert.Equal(t, "info", cfg.Level.Name)

	cfg.Hidden, cfg.Plain, cfg.Level.Debug, cfg.private = "x", "x", true, "x"

	require.NoError(t, s.Save(ctx))

	data, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.JSONEq(t, `{"base": "b", "host": "h", "Keep": "k", "level": "info"}`, string(data))
	assert.Equal(t, "{\n  \"base\": \"b\",\n  \"host\": \"h\",\n  \"Keep\": \"k\",\n  \"level\": \"info\"\n}\n", string(data),
		"embedded fields first, in field order")
}

func TestFileStorage_ConfigFlag(t *testing.T) {
	ctx := t.Context()
	t.Setenv("HOME", t.TempDir())

	type flagConfig struct {
		Config string `yaml:"-" json:"-"`
		Host   string `yaml:"host" json:"host"`
	}

	path := write(t, "flag.yaml", "host: flag\n")

	fs := pflag.NewFlagSet("test", pflag.ContinueOnError)
	fs.String("config", "", "")
	require.NoError(t, fs.Set("config", path))

	fl := flags.NewFlagList(nil)
	require.NoError(t, fl.BindFlag(fs, "config", fs.Lookup("config")))

	s, err := storage.NewFileStorage[*flagConfig](ctx, config.WithName("app"), config.WithFlags(fl))
	require.NoError(t, err)

	fst, ok := s.(*storage.FileStorage[*flagConfig, flagConfig])
	require.True(t, ok)
	assert.Equal(t, path, fst.Path())
	assert.Equal(t, "flag", s.Config().Host)

	require.NoError(t, s.Set(ctx, "host", "saved"))
	require.NoError(t, s.Save(ctx))

	data, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.Equal(t, "host: saved\n", string(data), "saved to the --config file")
}

func TestConfigStorage_ReadOnly(t *testing.T) {
	s, err := storage.NewConfigStorage[*unstoredConfig](t.Context(), newMemStorage(map[string]any{}))
	require.NoError(t, err)
	assert.False(t, s.ReadOnly())
}
