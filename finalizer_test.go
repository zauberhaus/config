// Copyright 2026 Zauberhaus
// Licensed to Zauberhaus under one or more agreements.
// Zauberhaus licenses this file to you under the Apache 2.0 License.
// See the LICENSE file in the project root for more information.

package config_test

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/spf13/pflag"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/zauberhaus/config"
	"github.com/zauberhaus/config/pkg/defaults"
	"github.com/zauberhaus/config/pkg/flags"
	"github.com/zauberhaus/config/pkg/source"
	"github.com/zauberhaus/config/pkg/view"
)

type finalizerConfig struct {
	Host string `yaml:"host" default:"localhost"`
	Port int    `yaml:"port" default:"8080"`
	URL  string `yaml:"url"`
	Dir  string `yaml:"dir"`
}

// the finalizer sees the values of all sources
func TestLoad_WithFinalizer(t *testing.T) {
	file := filepath.Join(t.TempDir(), "app.yaml")
	require.NoError(t, os.WriteFile(file, []byte("host: file\ndir: d\n"), 0o600))

	t.Setenv("APP_PORT", "9000")

	fs := pflag.NewFlagSet("test", pflag.ContinueOnError)
	fs.String("host", "", "")
	require.NoError(t, fs.Parse([]string{"--host", "flag"}))

	fl := flags.NewFlagList(nil)
	require.NoError(t, fl.BindFlag(fs, "Host", fs.Lookup("host")))

	calls := 0
	cfg, loaded, err := config.Load[*finalizerConfig](config.WithFile(file), config.WithName("app"), config.WithFlags(fl),
		config.WithFinalizer(func(p any) error {
			calls++
			c := p.(*finalizerConfig)
			assert.Equal(t, &finalizerConfig{Host: "flag", Port: 9000, Dir: "d"}, c)
			c.URL = "http://" + c.Host + ":9000"

			return nil
		}))
	require.NoError(t, err)
	assert.Equal(t, file, loaded)
	assert.Equal(t, 1, calls)
	assert.Equal(t, "http://flag:9000", cfg.URL)
}

func TestLoad_WithFinalizerNoFile(t *testing.T) {
	cfg, _, err := config.Load[*finalizerConfig](config.WithFinalizer(func(p any) error {
		p.(*finalizerConfig).URL = "set"
		return nil
	}))
	require.NoError(t, err)
	assert.Equal(t, "set", cfg.URL)
	assert.Equal(t, "localhost", cfg.Host)
}

// the finalizer runs after the defaults and doesn't replace them
func TestLoad_WithFinalizerAndDefaults(t *testing.T) {
	var order []string
	cfg, _, err := config.Load[*finalizerConfig](
		config.WithDefaults(func(p any) error {
			order = append(order, "defaults")
			p.(*finalizerConfig).Dir = "default-dir"
			return nil
		}),
		config.WithFinalizer(func(p any) error {
			order = append(order, "finalizer")
			c := p.(*finalizerConfig)
			c.URL = c.Dir + "/url"
			return nil
		}))
	require.NoError(t, err)
	assert.Equal(t, []string{"defaults", "finalizer"}, order)
	assert.Equal(t, "default-dir", cfg.Dir)
	assert.Equal(t, "default-dir/url", cfg.URL)
}

func TestLoad_WithFinalizerError(t *testing.T) {
	file := filepath.Join(t.TempDir(), "app.yaml")
	require.NoError(t, os.WriteFile(file, []byte("host: h\n"), 0o600))

	cfg, loaded, err := config.Load[*finalizerConfig](config.WithFile(file),
		config.WithFinalizer(func(any) error { return errors.New("invalid config") }))
	assert.EqualError(t, err, "invalid config")
	assert.Nil(t, cfg)
	assert.Equal(t, file, loaded) // the file that was loaded
}

// the finalizer doesn't run when Load fails before it
func TestLoad_WithFinalizerNotCalledOnError(t *testing.T) {
	t.Setenv("APP_PORT", "not-a-number")

	called := false
	_, _, err := config.Load[*finalizerConfig](config.WithName("app"),
		config.WithFinalizer(func(any) error {
			called = true
			return nil
		}))
	assert.Error(t, err)
	assert.False(t, called)
}

func TestLoad_NewSetter(t *testing.T) {
	cfg, _, err := config.Load[*finalizerConfig](
		config.WithDefaults(defaults.NewSetter(func(c *finalizerConfig) error {
			c.Dir = "default-dir"
			return nil
		})),
		config.WithFinalizer(defaults.NewSetter(func(c *finalizerConfig) error {
			c.URL = "http://" + c.Host
			return nil
		})))
	require.NoError(t, err)
	assert.Equal(t, "default-dir", cfg.Dir)
	assert.Equal(t, "http://localhost", cfg.URL)

	// a setter of another config type
	_, _, err = config.Load[*finalizerConfig](config.WithFinalizer(defaults.NewSetter(func(*setterConfig) error { return nil })))
	assert.EqualError(t, err, "setter: config is *config_test.finalizerConfig, not *config_test.setterConfig")
}

type finalizerSourcesConfig struct {
	Host    string            `yaml:"host" default:"localhost"`
	Port    int               `yaml:"port" default:"8080"`
	URL     string            `yaml:"url"`
	Tags    []string          `yaml:"tags"`
	Names   []string          `yaml:"names"`
	Labels  map[string]string `yaml:"labels"`
	Members map[string]*struct {
		Addr string `yaml:"addr"`
	} `yaml:"members"`
	TLS *struct {
		Cert string `yaml:"cert"`
	} `yaml:"tls"`
}

// the finalizer is recorded as the source of the settings it changes, and
// only of those
func TestLoad_WithFinalizerSources(t *testing.T) {
	file := filepath.Join(t.TempDir(), "app.yaml")
	require.NoError(t, os.WriteFile(file, []byte(`host: file
tags: [a, b]
names: [x, y]
labels:
  team: core
members:
  p1:
    addr: p1:1
`), 0o600))

	t.Setenv("APP_PORT", "9000")

	var src source.Sources
	cfg, _, err := config.Load[*finalizerSourcesConfig](config.WithFile(file), config.WithName("app"),
		config.WithSources(&src),
		config.WithFinalizer(defaults.NewSetter(func(c *finalizerSourcesConfig) error {
			c.URL = fmt.Sprintf("http://%s:%d", c.Host, c.Port) // new
			c.Port = 9000                                       // unchanged
			c.Tags[1] = "c"                                     // an item changed
			c.Names = append(c.Names, "z")                      // the length changed
			c.Labels["env"] = "prod"                            // a new entry
			c.Members["p2"] = &struct {
				Addr string `yaml:"addr"`
			}{Addr: "p2:2"}
			c.TLS = &struct {
				Cert string `yaml:"cert"`
			}{Cert: "cert.pem"}

			return nil
		})))
	require.NoError(t, err)
	assert.Equal(t, "http://file:9000", cfg.URL)

	fin := source.Source{Kind: source.Finalizer}
	for key, want := range map[string]source.Source{
		"host":            {Kind: source.File, Name: file},
		"port":            {Kind: source.Env, Name: "APP_PORT"},
		"url":             fin,
		"tags[0]":         {Kind: source.File, Name: file},
		"tags[1]":         fin,
		"names":           fin,
		"names[0]":        fin,
		"labels.team":     {Kind: source.File, Name: file},
		"labels.env":      fin,
		"members.p1.addr": {Kind: source.File, Name: file},
		"members.p2.addr": fin,
		"tls.cert":        fin,
	} {
		got, ok := src.Get(key)
		require.True(t, ok, key)
		assert.Equal(t, want, got, key)
	}

	v, err := view.New(cfg, view.WithSources(&src))
	require.NoError(t, err)

	data, err := v.YAML()
	require.NoError(t, err)
	assert.Regexp(t, `url: http://file:9000 +# finalizer\n`, string(data))
	assert.Regexp(t, `port: 9000 +# env APP_PORT\n`, string(data))
}

// a value the finalizer sets back to what it was keeps its source
func TestLoad_WithFinalizerSourcesUnchanged(t *testing.T) {
	t.Setenv("APP_HOST", "env")

	var src source.Sources
	_, _, err := config.Load[*finalizerConfig](config.WithName("app"), config.WithSources(&src),
		config.WithFinalizer(defaults.NewSetter(func(c *finalizerConfig) error {
			c.Host = "env"
			return nil
		})))
	require.NoError(t, err)

	got, ok := src.Get("host")
	require.True(t, ok)
	assert.Equal(t, source.Source{Kind: source.Env, Name: "APP_HOST"}, got)
	assert.Equal(t, []string{"host"}, src.Keys())
}

func TestLoad_WithFinalizerSourcesError(t *testing.T) {
	var src source.Sources
	_, _, err := config.Load[*finalizerConfig](config.WithSources(&src),
		config.WithFinalizer(func(p any) error {
			p.(*finalizerConfig).URL = "set"
			return errors.New("invalid config")
		}))
	assert.EqualError(t, err, "invalid config")
	assert.Empty(t, src.Keys())
}

// failingValue fails to encode to YAML once it's set
type failingValue struct{ set bool }

func (f failingValue) MarshalYAML() (any, error) {
	if f.set {
		return nil, errors.New("can't encode")
	}

	return "", nil
}

// the config can't be encoded to find the settings the finalizer changed
func TestLoad_WithFinalizerSourcesEncodeError(t *testing.T) {
	type bad struct {
		V failingValue `yaml:"v"`
	}

	for name, opt := range map[string]config.Option{
		// encoding fails before the finalizer
		"before": config.WithDefaults(defaults.NewSetter(func(c *bad) error {
			c.V.set = true
			return nil
		})),
		// encoding fails after the finalizer
		"after": config.WithFinalizer(defaults.NewSetter(func(c *bad) error {
			c.V.set = true
			return nil
		})),
	} {
		t.Run(name, func(t *testing.T) {
			var src source.Sources
			_, _, err := config.Load[*bad](config.WithSources(&src), config.WithFinalizer(func(any) error { return nil }), opt)
			assert.EqualError(t, err, "can't encode")
		})
	}
}
