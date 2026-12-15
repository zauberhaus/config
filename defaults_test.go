// Copyright 2026 Zauberhaus
// Licensed to Zauberhaus under one or more agreements.
// Zauberhaus licenses this file to you under the Apache 2.0 License.
// See the LICENSE file in the project root for more information.

package config_test

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/zauberhaus/config"
	"github.com/zauberhaus/config/pkg/source"
	"github.com/zauberhaus/config/pkg/view"
)

type setterConfig struct {
	Host   string `yaml:"host" default:"localhost"`
	URL    string `yaml:"url"`
	Port   int    `yaml:"port"`
	Secret string `yaml:"secret" storage:"-"`
	Opt    *struct {
		Name string `yaml:"name"`
	} `yaml:"opt"`
}

func setterDefaults(p any) error {
	c := p.(*setterConfig)
	c.URL = "http://" + c.Host
	c.Port = 8080
	c.Secret = "s0"

	return nil
}

func TestLoad_WithDefaults(t *testing.T) {
	cfg, _, err := config.Load[*setterConfig](config.WithDefaults(setterDefaults))
	require.NoError(t, err)
	assert.Equal(t, "localhost", cfg.Host)
	assert.Equal(t, "http://localhost", cfg.URL) // the setter sees the tags' values
	assert.Equal(t, 8080, cfg.Port)
	assert.Equal(t, "s0", cfg.Secret)
}

func TestLoad_WithDefaultsOverridden(t *testing.T) {
	file := filepath.Join(t.TempDir(), "app.yaml")
	require.NoError(t, os.WriteFile(file, []byte("url: http://file\nsecret: file\nopt:\n  name: n\n"), 0o600))

	t.Setenv("APP_PORT", "9000")

	var src source.Sources
	cfg, _, err := config.Load[*setterConfig](config.WithFile(file), config.WithName("app"),
		config.WithDefaults(setterDefaults), config.WithSources(&src))
	require.NoError(t, err)

	assert.Equal(t, "http://file", cfg.URL)
	assert.Equal(t, 9000, cfg.Port)
	assert.Equal(t, "s0", cfg.Secret) // storage:"-" keeps the setter's default
	require.NotNil(t, cfg.Opt)
	assert.Equal(t, "n", cfg.Opt.Name)

	// the setter's settings have no source
	_, ok := src.Get("host")
	assert.False(t, ok)
	_, ok = src.Get("secret")
	assert.False(t, ok)

	v, err := view.New(cfg, view.WithDefaults(setterDefaults))
	require.NoError(t, err)

	got := map[string]view.Setting{}
	for _, s := range v.Settings() {
		got[s.Key] = s
	}

	assert.Equal(t, "default", got["host"].Note)
	assert.Equal(t, "default", got["secret"].Note)
	assert.Empty(t, got["url"].Note)
	assert.Empty(t, got["port"].Note)
}

func TestLoad_WithDefaultsError(t *testing.T) {
	_, _, err := config.Load[*setterConfig](config.WithDefaults(func(any) error { return errors.New("boom") }))
	assert.EqualError(t, err, "boom")
}

// the setter runs again for the reference config of the storage:"-" fields
// and for a reload when the file creates a struct pointer
func TestLoad_WithDefaultsErrorOnReload(t *testing.T) {
	for name, content := range map[string]string{
		"reference": "host: h\n",
		"pointer":   "opt:\n  name: n\n",
	} {
		t.Run(name, func(t *testing.T) {
			file := filepath.Join(t.TempDir(), "app.yaml")
			require.NoError(t, os.WriteFile(file, []byte(content), 0o600))

			calls := 0
			_, _, err := config.Load[*setterConfig](config.WithFile(file), config.WithDefaults(func(p any) error {
				calls++
				if calls > 1 {
					return errors.New("boom")
				}

				return setterDefaults(p)
			}))
			assert.EqualError(t, err, "boom")
		})
	}
}
