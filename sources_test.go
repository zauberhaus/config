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
	"go.uber.org/mock/gomock"

	"github.com/zauberhaus/config"
	"github.com/zauberhaus/config/pkg/flags"
	"github.com/zauberhaus/config/pkg/source"
	"github.com/zauberhaus/config/pkg/types"
	"github.com/zauberhaus/config/pkg/view"
)

type sourcesConfig struct {
	Host    string `yaml:"host" default:"localhost"`
	Port    int    `yaml:"port" default:"8080"`
	Debug   bool   `yaml:"debug"`
	Store   string `yaml:"store"`
	Region  string `yaml:"region"`
	Tags    []string
	Members map[string]*struct {
		Address string `yaml:"addr"`
		Weight  int    `yaml:"weight" default:"1"`
	} `yaml:"members"`
	Log struct {
		Level string `yaml:"level" default:"info"`
	} `yaml:"log"`
}

func TestLoad_WithSources(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "app.yaml")
	require.NoError(t, os.WriteFile(file, []byte(`host: example.com
port: 8080
tags: [a, b]
members:
  p1:
    addr: p1:1
  p2: {}
`), 0o600))

	t.Setenv("APP_PORT", "9000")
	t.Setenv("APP_MEMBERS[P2]_ADDRESS", "p2:2")
	t.Setenv("APP_TAGS", "x")

	fs := pflag.NewFlagSet("test", pflag.ContinueOnError)
	fs.Bool("debug", false, "")
	require.NoError(t, fs.Parse([]string{"--debug"}))

	fl := flags.NewFlagList(nil)
	require.NoError(t, fl.BindFlag(fs, "Debug", fs.Lookup("debug")))

	ctrl := gomock.NewController(t)
	storage := types.NewMockStorage(ctrl)
	storage.EXPECT().All(gomock.Any()).Return(map[string]any{"region": "eu"}, nil)

	var src source.Sources
	cfg, _, err := config.Load[*sourcesConfig](
		config.WithFile(file), config.WithName("app"), config.WithFlags(fl),
		config.WithStorage(storage), config.WithSources(&src))
	require.NoError(t, err)

	v, err := view.New(cfg, view.WithSources(&src))
	require.NoError(t, err)

	got := map[string]view.Setting{}
	for _, s := range v.Settings() {
		got[s.Key] = s
	}

	for _, want := range []view.Setting{
		{Key: "host", Value: "example.com", Note: "file"},
		{Key: "port", Value: "9000", Note: "env APP_PORT"},
		{Key: "debug", Value: "true", Note: "flag --debug"},
		{Key: "region", Value: "eu", Note: "storage"},
		{Key: "store", Note: "not set"},
		{Key: "tags[0]", Value: "x", Note: "env APP_TAGS"},
		{Key: "members.p1.addr", Value: "p1:1", Note: "file"},
		{Key: "members.p2.addr", Value: "p2:2", Note: "env APP_MEMBERS[P2]_ADDRESS"},
		{Key: "log.level", Value: "info", Note: "default"},
	} {
		assert.Equal(t, want, got[want.Key], want.Key)
	}

	// p2 is {} in the file: that sets nothing below it
	assert.Equal(t, view.Setting{Key: "members.p2.weight", Value: "0", Note: "default"}, got["members.p2.weight"])
	assert.NotContains(t, got, "tags[1]")

	data, err := v.YAML()
	require.NoError(t, err)
	assert.Contains(t, string(data), "port: 9000        # env APP_PORT\n")
	assert.Contains(t, string(data), "  - x             # env APP_TAGS\n")
}

func TestLoad_WithSourcesJSON(t *testing.T) {
	file := filepath.Join(t.TempDir(), "app.json")
	require.NoError(t, os.WriteFile(file, []byte(`{"host": "h", "tags": [], "members": {}, "log": {"level": "debug"}}`), 0o600))

	var src source.Sources
	_, _, err := config.Load[*sourcesConfig](config.WithFile(file), config.WithSources(&src))
	require.NoError(t, err)

	assert.Equal(t, []string{"host", "log.level", "tags"}, src.Keys())
}
