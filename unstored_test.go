// Copyright 2026 Zauberhaus
// Licensed to Zauberhaus under one or more agreements.
// Zauberhaus licenses this file to you under the Apache 2.0 License.
// See the LICENSE file in the project root for more information.

package config_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/spf13/pflag"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/zauberhaus/config"
	"github.com/zauberhaus/config/pkg/flags"
	"github.com/zauberhaus/config/pkg/source"
)

type unstoredSink struct {
	Type  string `yaml:"type"`
	Token string `yaml:"token" storage:"-"`
}

type unstoredConfig struct {
	Host     string `yaml:"host"`
	Internal string `yaml:"internal" env:"--" storage:"-"`
	Secret   string `yaml:"secret" default:"s0" storage:"-"`
	DB       struct {
		User     string `yaml:"user"`
		Password string `yaml:"password" default:"pw" storage:"-"`
	} `yaml:"db"`
	Runtime struct {
		Pid int `yaml:"pid" default:"1"`
	} `yaml:"runtime" storage:"-"`
	Sinks   []unstoredSink           `yaml:"sinks"`
	Members map[string]unstoredSink  `yaml:"members"`
	Peers   map[string]*unstoredSink `yaml:"peers"`
	Opt     *struct {
		Name  string `yaml:"name"`
		Token string `yaml:"token" default:"t0" storage:"-"`
	} `yaml:"opt"`
}

func TestLoad_Unstored(t *testing.T) {
	file := filepath.Join(t.TempDir(), "app.yaml")
	require.NoError(t, os.WriteFile(file, []byte(`host: h
internal: file
secret: file
db:
  user: u
  password: file
runtime:
  pid: 99
sinks:
  - type: a
    token: file
members:
  m1:
    type: b
    token: file
peers:
  p1:
    type: c
    token: file
opt:
  name: n
  token: file
`), 0o600))

	t.Setenv("APP_DB_PASSWORD", "env")

	st := newMemStorage(map[string]any{
		"secret":           "storage",
		"internal":         "storage",
		"runtime.pid":      7,
		"sinks[0].token":   "storage",
		"members[m1].type": "storage",
	})

	var src source.Sources
	cfg, _, err := config.Load[*unstoredConfig](config.WithFile(file), config.WithName("app"),
		config.WithStorage(st), config.WithSources(&src))
	require.NoError(t, err)

	assert.Equal(t, "h", cfg.Host)
	assert.Empty(t, cfg.Internal)
	assert.Equal(t, "s0", cfg.Secret, "default kept")
	assert.Equal(t, "u", cfg.DB.User)
	assert.Equal(t, "env", cfg.DB.Password, "env still applies")
	assert.Equal(t, 1, cfg.Runtime.Pid, "default of a skipped struct kept")
	assert.Equal(t, []unstoredSink{{Type: "a"}}, cfg.Sinks)
	assert.Equal(t, map[string]unstoredSink{"m1": {Type: "storage"}}, cfg.Members)
	require.Contains(t, cfg.Peers, "p1")
	assert.Equal(t, unstoredSink{Type: "c"}, *cfg.Peers["p1"])
	require.NotNil(t, cfg.Opt)
	assert.Equal(t, "n", cfg.Opt.Name)
	assert.Equal(t, "t0", cfg.Opt.Token, "default of an optional struct kept")

	assert.Equal(t, []string{
		"db.password", "db.user", "host", "members.m1.type", "opt.name", "peers.p1.type", "sinks[0].type",
	}, src.Keys())

	got, ok := src.Get("db.password")
	require.True(t, ok)
	assert.Equal(t, source.Env, got.Kind)
}

func TestLoad_UnstoredFlag(t *testing.T) {
	file := filepath.Join(t.TempDir(), "app.yaml")
	require.NoError(t, os.WriteFile(file, []byte("host: h\nsecret: file\ndb:\n  password: file\n"), 0o600))

	fs := pflag.NewFlagSet("test", pflag.ContinueOnError)
	fs.String("secret", "", "")
	fs.String("db-password", "", "")
	require.NoError(t, fs.Parse([]string{"--secret", "flag", "--db-password", "flag-pw"}))

	fl := flags.NewFlagList(nil)
	require.NoError(t, fl.BindFlag(fs, "Secret", fs.Lookup("secret")))
	require.NoError(t, fl.BindFlag(fs, "DB.Password", fs.Lookup("db-password")))

	var src source.Sources
	cfg, _, err := config.Load[*unstoredConfig](config.WithFile(file), config.WithFlags(fl), config.WithSources(&src))
	require.NoError(t, err)

	assert.Equal(t, "h", cfg.Host)
	assert.Equal(t, "flag", cfg.Secret, "a flag still sets the field")
	assert.Equal(t, "flag-pw", cfg.DB.Password)

	for key, flag := range map[string]string{"secret": "secret", "db.password": "db-password"} {
		got, ok := src.Get(key)
		require.True(t, ok, key)
		assert.Equal(t, source.Source{Kind: source.Flag, Name: flag}, got, key)
	}
}
