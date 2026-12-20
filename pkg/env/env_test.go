// Copyright 2026 Zauberhaus
// Licensed to Zauberhaus under one or more agreements.
// Zauberhaus licenses this file to you under the Apache 2.0 License.
// See the LICENSE file in the project root for more information.

package env_test

import (
	"net"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/zauberhaus/config/pkg/env"
	"github.com/zauberhaus/config/pkg/index"
	"github.com/zauberhaus/lookup"
)

type TestConfig struct {
	Server struct {
		Host      string
		Port      int
		WhiteList []net.IP `env:"WL"`
		Route     map[int]net.IP
		Flags     [2]bool
		Settings  []struct {
			Name  string
			Value int
			Tags  map[string]string
		}

		Settings2 struct {
			Name string
		} `env:"-"`

		Settings3 struct {
			Name string
		} `env:"--"`

		hidden string
		Hidden string `env:"-"`
	}
	Db struct {
		User string
		Tags map[string]string
	}
}

func TestSetEnv_Map(t *testing.T) {
	t.Setenv("APP_SERVER_ROUTE[99]", "192.168.1.99")
	t.Setenv("APP_DB_TAGS[99]", "test")

	var cfg TestConfig
	updated, err := env.Set(&cfg, env.WithName("APP"), env.Strict)
	if assert.NoError(t, err) {

		assert.Equal(t, map[int]net.IP{
			99: {0x0, 0x0, 0x0, 0x0, 0x0, 0x0, 0x0, 0x0, 0x0, 0x0, 0xff, 0xff, 0xc0, 0xa8, 0x1, 0x63},
		}, updated.Server.Route)

		assert.Equal(t, map[string]string{
			"99": "test",
		}, updated.Db.Tags)

	}
}

func TestSetEnv_WithPrefix(t *testing.T) {
	t.Setenv("APP_SERVER_HOST", "localhost")
	t.Setenv("APP_SERVER_PORT", "8080")
	t.Setenv("APP_DB_USER", "admin")
	t.Setenv("APP_SERVER_WL", "192.168.1.1,192.168.1.2")
	t.Setenv("OTHER_VAR", "should be ignored")
	t.Setenv("APP_SERVER_WL[]", "192.168.1.3")
	t.Setenv("APP_SERVER_WL[0]", "192.168.1.0")
	t.Setenv("APP_SERVER_ROUTE[99]", "192.168.1.99")
	t.Setenv("APP_SERVER_HIDDEN", "123456")
	t.Setenv("APP_SERVER_NAME", "my server")

	var cfg TestConfig
	updated, err := env.Set(&cfg, env.WithName("APP"))
	if assert.NoError(t, err) {
		assert.Equal(t, "localhost", updated.Server.Host)
		assert.Equal(t, 8080, updated.Server.Port)
		assert.Equal(t, "admin", updated.Db.User)
		assert.Equal(t, "", updated.Server.Hidden)
		assert.Equal(t, []net.IP{
			{0x0, 0x0, 0x0, 0x0, 0x0, 0x0, 0x0, 0x0, 0x0, 0x0, 0xff, 0xff, 0xc0, 0xa8, 0x1, 0x0},
			{0x0, 0x0, 0x0, 0x0, 0x0, 0x0, 0x0, 0x0, 0x0, 0x0, 0xff, 0xff, 0xc0, 0xa8, 0x1, 0x2},
			{0x0, 0x0, 0x0, 0x0, 0x0, 0x0, 0x0, 0x0, 0x0, 0x0, 0xff, 0xff, 0xc0, 0xa8, 0x1, 0x3},
		}, updated.Server.WhiteList)

		assert.Equal(t, &cfg, updated)
		assert.Equal(t, "my server", updated.Server.Settings2.Name)
	}
}

func TestSetEnv_ListWithoutPrefix(t *testing.T) {
	t.Setenv("SERVER_HOST", "localhost")
	t.Setenv("SERVER_PORT", "8080")
	t.Setenv("DB_USER", "admin")
	t.Setenv("SERVER_WL", "192.168.1.1,192.168.1.2")
	t.Setenv("OTHER_VAR", "should be ignored")
	t.Setenv("SERVER_WL[]", "192.168.1.3")
	t.Setenv("SERVER_WL[0]", "192.168.1.0")
	t.Setenv("SERVER_ROUTE[99]", "192.168.1.99")
	t.Setenv("SERVER_HIDDEN", "123456")
	t.Setenv("SERVER_NAME", "my server")

	var cfg TestConfig
	values, err := env.List(&cfg)
	if assert.NoError(t, err) {
		assert.Len(t, values, 22)
		assert.Equal(t, "localhost", values["SERVER_HOST"])
		assert.Equal(t, "8080", values["SERVER_PORT"])
		assert.Equal(t, "admin", values["DB_USER"])
		assert.Equal(t, "192.168.1.1,192.168.1.2", values["SERVER_WL"])
		assert.Equal(t, "192.168.1.3", values["SERVER_WL[]"])
		assert.Equal(t, "192.168.1.0", values["SERVER_WL[0]"])
		assert.Equal(t, "192.168.1.99", values["SERVER_ROUTE[99]"])
		assert.Equal(t, "my server", values["SERVER_NAME"])
		assert.NotContains(t, values, "OTHER_VAR")
		assert.NotContains(t, values, "SERVER_HIDDEN")
	}
}

func TestSetEnv_ListWithPrefix(t *testing.T) {
	t.Setenv("APP_SERVER_HOST", "localhost")
	t.Setenv("APP_SERVER_PORT", "8080")
	t.Setenv("APP_DB_USER", "admin")
	t.Setenv("APP_SERVER_WL", "192.168.1.1,192.168.1.2")
	t.Setenv("OTHER_VAR", "should be ignored")
	t.Setenv("APP_SERVER_WL[]", "192.168.1.3")
	t.Setenv("APP_SERVER_WL[0]", "192.168.1.0")
	t.Setenv("APP_SERVER_ROUTE[99]", "192.168.1.99")
	t.Setenv("APP_SERVER_HIDDEN", "123456")
	t.Setenv("APP_SERVER_NAME", "my server")

	name := "APP"
	prefix := "APP_"

	var cfg TestConfig
	values, err := env.List(&cfg, env.WithName(name))
	if assert.NoError(t, err) {
		assert.Len(t, values, 22)
		assert.Equal(t, "localhost", values[prefix+"SERVER_HOST"])
		assert.Equal(t, "8080", values[prefix+"SERVER_PORT"])
		assert.Equal(t, "admin", values[prefix+"DB_USER"])
		assert.Equal(t, "192.168.1.1,192.168.1.2", values[prefix+"SERVER_WL"])
		assert.Equal(t, "192.168.1.3", values[prefix+"SERVER_WL[]"])
		assert.Equal(t, "192.168.1.0", values[prefix+"SERVER_WL[0]"])
		assert.Equal(t, "192.168.1.99", values[prefix+"SERVER_ROUTE[99]"])
		assert.Equal(t, "my server", values[prefix+"SERVER_NAME"])
		assert.NotContains(t, values, "OTHER_VAR")
		assert.NotContains(t, values, "SERVER_HOST")
		assert.NotContains(t, values, "SERVER_HIDDEN")
		assert.NotContains(t, values, prefix+"SERVER_HIDDEN")
	}
}

func TestSetEnv_ListWithReplacer(t *testing.T) {
	t.Setenv("SRV_HOST", "replaced-host")
	t.Setenv("SRV_PORT", "9090")
	t.Setenv("DB_USER", "admin")

	var cfg TestConfig
	values, err := env.List(&cfg, env.WithReplacer(map[string]string{"Server": "Srv"}))
	if assert.NoError(t, err) {
		assert.Equal(t, "replaced-host", values["SRV_HOST"])
		assert.Equal(t, "9090", values["SRV_PORT"])
		assert.Equal(t, "admin", values["DB_USER"])
		assert.NotContains(t, values, "SERVER_HOST")
		assert.NotContains(t, values, "SERVER_PORT")
	}
}

func TestSetEnv_SliceOfStructs(t *testing.T) {
	t.Setenv("APP_SERVER_SETTINGS[0]_NAME", "s0")
	t.Setenv("APP_SERVER_SETTINGS[0]_VALUE", "10")
	t.Setenv("APP_SERVER_SETTINGS[0]_TAGS[A]", "valA")
	t.Setenv("APP_SERVER_SETTINGS[1]_NAME", "s1")
	t.Setenv("APP_SERVER_SETTINGS[1]_VALUE", "20")

	var cfg TestConfig
	updated, err := env.Set(&cfg, env.WithName("APP"))
	require.NoError(t, err)

	// Using require.Len to handle out-of-order slice initialization
	require.Len(t, updated.Server.Settings, 2)

	// Sort to have a predictable order for assertion
	type setting = struct {
		Name  string
		Value int
		Tags  map[string]string
	}

	slices.SortFunc(updated.Server.Settings, func(a setting, b setting) int {
		return strings.Compare(a.Name, b.Name)
	})

	assert.Equal(t, "s0", updated.Server.Settings[0].Name)
	assert.Equal(t, 10, updated.Server.Settings[0].Value)
	assert.Equal(t, map[string]string{"a": "valA"}, updated.Server.Settings[0].Tags)

	assert.Equal(t, "s1", updated.Server.Settings[1].Name)
	assert.Equal(t, 20, updated.Server.Settings[1].Value)
	assert.Nil(t, updated.Server.Settings[1].Tags)
}

func TestSetEnv_WithoutPrefix(t *testing.T) {
	t.Setenv("SERVER_HOST", "remote host")
	t.Setenv("SERVER_PORT", "9090")

	var cfg TestConfig
	updated, err := env.Set(&cfg)
	if assert.NoError(t, err) {
		assert.Equal(t, "remote host", updated.Server.Host)
		assert.Equal(t, 9090, updated.Server.Port)
	}
}

func TestSetEnv_NoEnvVarsSet(t *testing.T) {
	var cfg TestConfig
	initialConfig := cfg
	updated, err := env.Set(
		&cfg,
		env.WithName("APP"),
		env.Strict,
	)
	if assert.NoError(t, err) {
		assert.Equal(t, &initialConfig, updated)
	}
}

func TestSetEnv_NoMatchingEnvVars(t *testing.T) {
	t.Setenv("OTHER_VAR", "some_value")
	var cfg TestConfig
	initialConfig := cfg

	updated, err := env.Set(
		&cfg,
		env.WithName("APP"),
		env.Strict,
	)
	if assert.NoError(t, err) {
		assert.Equal(t, &initialConfig, updated)
	}
}

func TestSetEnv_MalformedKey(t *testing.T) {
	t.Setenv("APP_SERVER_INVALID_FIELD", "some_value")
	var cfg TestConfig

	_, err := env.Set(&cfg, env.WithName("APP"), env.Strict)
	assert.Error(t, err)
	assert.ErrorContains(t, err, "field not found: SERVER_INVALID_FIELD")

	got, err := env.Set(&cfg, env.WithName("APP"))
	assert.NoError(t, err)
	assert.Equal(t, &cfg, got)

}

func TestSetEnv_MalformedValueForInt(t *testing.T) {
	t.Setenv("APP_SERVER_PORT", "not-an-int")
	var cfg TestConfig
	_, err := env.Set(&cfg, env.WithName("APP"))
	assert.Error(t, err)
	assert.EqualError(t, err, `env APP_SERVER_PORT: strconv.ParseInt: parsing "***": invalid syntax`)
	assert.NotContains(t, err.Error(), "not-an-int")
	assert.ErrorIs(t, err, strconv.ErrSyntax)
}

func TestSetEnv_KeyAndValueWithSpacesAndMixedCase(t *testing.T) {
	t.Setenv("APP_  server_HOST  ", "  spaced-host  ")
	var cfg TestConfig
	updated, err := env.Set(&cfg, env.WithName("APP"))
	if assert.NoError(t, err) {
		assert.Equal(t, "spaced-host", updated.Server.Host)
	}
}

func TestPrefix(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		expected string
	}{
		{"simple", "APP", "APP_"},
		{"with dots", "my.app", "MY_APP_"},
		{"with dashes", "my-app", "MY_APP_"},
		{"mixed", "My-App.v1", "MY_APP_V1_"},
		{"empty", "", ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			prefix := env.Prefix(tt.input)
			assert.Equal(t, tt.expected, prefix)
		})
	}
}

func TestSetEnv_WithIndex(t *testing.T) {
	t.Setenv("MY_HOST", "custom-host")

	idx := index.Index{
		"MY_HOST": {Path: "server.host", Type: reflect.TypeOf("")},
	}

	var cfg TestConfig
	updated, err := env.Set(&cfg, env.WithIndex(idx))
	require.NoError(t, err)
	assert.Equal(t, "custom-host", updated.Server.Host)
}

func TestSetEnv_WithReplacer(t *testing.T) {
	t.Setenv("SRV_HOST", "replaced-host")

	var cfg TestConfig
	updated, err := env.Set(&cfg, env.WithReplacer(map[string]string{"Server": "Srv"}))
	require.NoError(t, err)
	assert.Equal(t, "replaced-host", updated.Server.Host)
}

func TestSetEnv_WithStrict(t *testing.T) {
	t.Setenv("UNKNOWN_VAR", "val")

	var cfg TestConfig
	// Strict = true
	_, err := env.Set(&cfg, env.WithStrict(true))
	assert.Error(t, err)

	// Strict = false
	_, err = env.Set(&cfg, env.WithStrict(false))
	assert.NoError(t, err)
}

func TestSetEnv_LookupNotFoundError(t *testing.T) {
	idx := index.Index{
		"MY_VAR": {Path: "non.existent.field", Type: reflect.TypeOf("")},
	}
	t.Setenv("MY_VAR", "val")

	var cfg TestConfig

	// Strict = false (default)
	_, err := env.Set(&cfg, env.WithIndex(idx))
	assert.NoError(t, err)

	// Strict = true
	_, err = env.Set(&cfg, env.WithIndex(idx), env.Strict)
	assert.Error(t, err)
	assert.IsType(t, &lookup.NotFoundError{}, err)
}

func TestSetEnv_NonStruct(t *testing.T) {
	var i int
	_, err := env.Set(&i)
	assert.NoError(t, err)
}

func TestEnv_IndexError(t *testing.T) {
	type item struct {
		Name string
	}

	type badConfig struct {
		Items []item `env:"-"`
	}

	t.Run("List", func(t *testing.T) {
		m, err := env.List(&badConfig{})
		assert.Nil(t, m)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "can't skip slice, array or map")
	})

	t.Run("Set", func(t *testing.T) {
		cfg := &badConfig{}

		got, err := env.Set(cfg, env.WithName("bad"))
		assert.Nil(t, got)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "can't skip slice, array or map")
	})
}

// Map keys are lowercased, so a key with upper case letters can't be set from
// the environment.
func TestSetEnv_MapKeysAreLowercased(t *testing.T) {
	type Config struct {
		Labels map[string]string
	}

	t.Setenv("APP_LABELS[team]", "core")
	t.Setenv("APP_LABELS[Owner]", "dil")
	t.Setenv("APP_LABELS[ENV]", "prod")

	cfg, err := env.Set(&Config{}, env.WithName("app"), env.Strict)
	require.NoError(t, err)
	assert.Equal(t, map[string]string{"team": "core", "owner": "dil", "env": "prod"}, cfg.Labels)
}

func TestSetEnv_NestedSliceIndexes(t *testing.T) {
	type Inner struct {
		Values []string
	}

	type Config struct {
		Outer []Inner
	}

	t.Setenv("APP_OUTER[1]_VALUES[2]", "v")

	cfg, err := env.Set(&Config{}, env.WithName("app"), env.Strict)
	require.NoError(t, err)
	require.Len(t, cfg.Outer, 2)
	assert.Empty(t, cfg.Outer[0].Values)
	assert.Equal(t, []string{"", "", "v"}, cfg.Outer[1].Values)
}

func TestSetEnv_PointerStruct(t *testing.T) {
	type DB struct {
		Host string
		Port int
	}

	type Config struct {
		DB *DB
	}

	t.Run("created when set", func(t *testing.T) {
		t.Setenv("APP_DB_HOST", "db.local")

		cfg, err := env.Set(&Config{}, env.WithName("app"))
		require.NoError(t, err)
		require.NotNil(t, cfg.DB)
		assert.Equal(t, "db.local", cfg.DB.Host)
	})

	t.Run("nil when not set", func(t *testing.T) {
		cfg, err := env.Set(&Config{}, env.WithName("app"))
		require.NoError(t, err)
		assert.Nil(t, cfg.DB)
	})
}

func TestSetEnv_PrefixIsCaseSensitive(t *testing.T) {
	type Config struct {
		Host string
	}

	t.Setenv("app_host", "lower")
	t.Setenv("App_HOST", "mixed")

	cfg, err := env.Set(&Config{}, env.WithName("app"), env.Strict)
	require.NoError(t, err)
	assert.Empty(t, cfg.Host)

	values, err := env.List(Config{}, env.WithName("app"))
	require.NoError(t, err)
	assert.Equal(t, map[string]string{"APP_HOST": ""}, values)
}

func TestSetEnv_DuplicateEnvName(t *testing.T) {
	type DB struct {
		Host string
	}

	type Config struct {
		Host   string
		Common DB `env:"-"`
	}

	t.Setenv("APP_HOST", "h")

	_, err := env.Set(&Config{}, env.WithName("app"))
	assert.EqualError(t, err, `environment variable "HOST" is used by common.host and host`)

	_, err = env.List(Config{}, env.WithName("app"))
	assert.EqualError(t, err, `environment variable "HOST" is used by common.host and host`)
}

type secret interface {
	Reveal() string
}

type textSecret string

func (s textSecret) Reveal() string {
	return string(s)
}

func TestSetEnv_WithParserHooks(t *testing.T) {
	type Config struct {
		Token secret
	}

	hook := lookup.NewParserHookFor[secret](func(txt string) (any, error) {
		return textSecret(txt), nil
	})

	t.Setenv("APP_TOKEN", "abc")

	t.Run("parses into an interface type", func(t *testing.T) {
		cfg, err := env.Set(&Config{}, env.WithName("app"), env.WithParserHooks(hook))
		require.NoError(t, err)
		require.NotNil(t, cfg.Token)
		assert.Equal(t, "abc", cfg.Token.Reveal())
	})

	t.Run("fails without hook", func(t *testing.T) {
		_, err := env.Set(&Config{}, env.WithName("app"))
		require.Error(t, err)
		assert.NotContains(t, err.Error(), "abc")
	})

	t.Run("hooks are added", func(t *testing.T) {
		o := &env.EnvOptions{}
		env.WithParserHooks(hook).Set(o)
		env.WithParserHooks(hook, hook).Set(o)
		assert.Len(t, o.Hooks, 3)
	})
}

func TestSetEnv_WithCallback(t *testing.T) {
	type Config struct {
		Host string
		Port int
		Tags map[string]string
	}

	t.Setenv("APP_PORT", "8080")
	t.Setenv("APP_TAGS[Team]", "core")
	t.Setenv("APP_HOST", "h")
	t.Setenv("OTHER_HOST", "x")

	var reported [][2]string
	_, err := env.Set(&Config{}, env.WithName("app"), env.WithCallback(func(path string, name string) {
		reported = append(reported, [2]string{path, name})
	}))
	require.NoError(t, err)

	// each variable applied, in the order Set applies them
	assert.Equal(t, [][2]string{
		{"host", "APP_HOST"},
		{"port", "APP_PORT"},
		{"tags[team]", "APP_TAGS[Team]"},
	}, reported)
}

func TestSetEnv_WithCallbackSkipsFailed(t *testing.T) {
	type Config struct{ Port int }

	t.Setenv("APP_PORT", "abc")

	called := false
	_, err := env.Set(&Config{}, env.WithName("app"), env.WithCallback(func(string, string) { called = true }))
	require.Error(t, err)
	assert.False(t, called)
}

func TestSetEnv_WithIgnore(t *testing.T) {
	type cfg struct {
		Config int
		Host   string
	}

	t.Setenv("APP_CONFIG", "/etc/app.yaml")
	t.Setenv("APP_HOST", "h")
	t.Setenv("APP_EXTRA", "x")

	t.Run("ignored variable doesn't set its field", func(t *testing.T) {
		var c cfg
		_, err := env.Set(&c, env.WithName("app"), env.WithIgnore("APP_CONFIG"))
		require.NoError(t, err)
		assert.Equal(t, cfg{Host: "h"}, c)
	})

	t.Run("without it the value is parsed into the field", func(t *testing.T) {
		var c cfg
		_, err := env.Set(&c, env.WithName("app"))
		assert.Error(t, err)
	})

	t.Run("strict mode accepts an ignored variable", func(t *testing.T) {
		type noField struct {
			Host string
		}

		var c noField
		_, err := env.Set(&c, env.WithName("app"), env.Strict, env.WithIgnore("APP_CONFIG", "APP_EXTRA"))
		require.NoError(t, err)
		assert.Equal(t, "h", c.Host)

		_, err = env.Set(&c, env.WithName("app"), env.Strict, env.WithIgnore("APP_CONFIG"))
		assert.Error(t, err, "APP_EXTRA isn't ignored")
	})

	t.Run("full names, prefix included", func(t *testing.T) {
		var c cfg
		_, err := env.Set(&c, env.WithName("app"), env.WithIgnore("CONFIG"))
		assert.Error(t, err)
	})

	t.Run("names add up", func(t *testing.T) {
		var c cfg
		_, err := env.Set(&c, env.WithName("app"), env.WithIgnore("APP_HOST"), env.WithIgnore("APP_CONFIG"))
		require.NoError(t, err)
		assert.Equal(t, cfg{}, c)
	})
}
