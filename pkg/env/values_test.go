// Copyright 2026 Zauberhaus
// Licensed to Zauberhaus under one or more agreements.
// Zauberhaus licenses this file to you under the Apache 2.0 License.
// See the LICENSE file in the project root for more information.

package env_test

import (
	"net"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/zauberhaus/config/pkg/env"
	"github.com/zauberhaus/secrets"
)

type valuesConfig struct {
	List    []string
	Tags    map[string]string
	IP      net.IP
	Sub     struct{ Port int }
	Members map[string]*struct {
		Address string `yaml:"addr"`
	}
	Sinks []struct {
		Type  string
		Token string
	} `yaml:"log-sinks"`
	Secret string `yaml:"-"`
}

func byName(vars []env.EnvVar) map[string]env.EnvVar {
	m := map[string]env.EnvVar{}
	for _, v := range vars {
		m[v.Name] = v
	}
	return m
}

func TestValues_Names(t *testing.T) {
	vars, err := env.Values(&valuesConfig{}, env.WithName("app"))
	require.NoError(t, err)

	var names, settings []string
	for _, v := range vars {
		names = append(names, v.Name)
		settings = append(settings, v.Setting)
		assert.False(t, v.Set, v.Name)
	}

	// ordered by path; no whole structs or lists or maps of structs
	assert.Equal(t, []string{
		"APP_IP",
		"APP_LIST", "APP_LIST[N]",
		"APP_MEMBERS[NAME]_ADDRESS",
		"APP_SECRET",
		"APP_SINKS[N]_TOKEN", "APP_SINKS[N]_TYPE",
		"APP_SUB_PORT",
		"APP_TAGS", "APP_TAGS[NAME]",
	}, names)
	assert.Equal(t, []string{
		"ip",
		"list", "list[N]",
		"members.NAME.addr",
		"",
		"log-sinks[N].token", "log-sinks[N].type",
		"sub.port",
		"tags", "tags.NAME",
	}, settings)
}

// Values reports what Set applies, and nothing else.
func TestValues_MatchesSet(t *testing.T) {
	t.Setenv("APP_LIST", "a,b")
	t.Setenv("APP_TAGS[x]", "1")
	t.Setenv("APP_TAGS[y]", "2")
	t.Setenv("app_sub_port", "5") // ignored by Set: the prefix is case-sensitive
	t.Setenv("APP_MEMBERS[p1]_ADDRESS", " host:1 ")
	t.Setenv("APP_UNKNOWN", "x")

	cfg := &valuesConfig{}
	_, err := env.Set(cfg, env.WithName("app"))
	require.NoError(t, err)
	assert.Equal(t, []string{"a", "b"}, cfg.List)
	assert.Equal(t, map[string]string{"x": "1", "y": "2"}, cfg.Tags)
	assert.Zero(t, cfg.Sub.Port)

	vars, err := env.Values(cfg, env.WithName("app"))
	require.NoError(t, err)
	m := byName(vars)

	assert.Equal(t, env.EnvVar{Name: "APP_LIST", Setting: "list", Value: "a,b", Set: true}, m["APP_LIST"])
	assert.Equal(t, env.EnvVar{Name: "APP_TAGS[NAME]", Setting: "tags.NAME", Value: "x=1\ny=2", Set: true}, m["APP_TAGS[NAME]"])
	assert.Equal(t, env.EnvVar{Name: "APP_MEMBERS[NAME]_ADDRESS", Setting: "members.NAME.addr", Value: "p1=host:1", Set: true}, m["APP_MEMBERS[NAME]_ADDRESS"])
	assert.False(t, m["APP_SUB_PORT"].Set)
	assert.False(t, m["APP_TAGS"].Set)
}

func TestValues_Mask(t *testing.T) {
	t.Setenv("APP_SINKS[0]_TOKEN", "secret")
	t.Setenv("APP_SINKS[1]_TOKEN", "env:TOKEN")
	t.Setenv("APP_SINKS[0]_TYPE", "http")

	mask := func(setting string, value string) string {
		if strings.HasSuffix(setting, ".token") && !strings.HasPrefix(value, "env:") {
			return "(set)"
		}
		return value
	}

	vars, err := env.Values(&valuesConfig{}, env.WithName("app"), env.WithMask(mask))
	require.NoError(t, err)
	m := byName(vars)

	assert.Equal(t, "0=(set)\n1=env:TOKEN", m["APP_SINKS[N]_TOKEN"].Value)
	assert.Equal(t, "0=http", m["APP_SINKS[N]_TYPE"].Value)
}

// Values of secrets are masked, without WithMask and whatever it returns.
func TestValues_Secrets(t *testing.T) {
	type config struct {
		Plain   secrets.PlainSecret[string]
		Guarded *secrets.GuardedSecret[string]
		Bytes   secrets.EncryptedSecret[[]byte]
		Str     *secrets.StringSecret
		List    []secrets.StringSecret
		Map     map[string]*secrets.PlainSecret[string]
		Empty   secrets.PlainSecret[string]
		Port    int
	}

	t.Setenv("APP_PLAIN", "p")
	t.Setenv("APP_GUARDED", "g")
	t.Setenv("APP_BYTES", "b")
	t.Setenv("APP_STR", "s")
	t.Setenv("APP_LIST", "a,b")
	t.Setenv("APP_MAP[x]", "m")
	t.Setenv("APP_EMPTY", "")
	t.Setenv("APP_PORT", "1")

	for name, opts := range map[string][]env.Option{
		"default":   {env.WithName("app")},
		"with mask": {env.WithName("app"), env.WithMask(func(setting string, value string) string { return value })},
	} {
		t.Run(name, func(t *testing.T) {
			vars, err := env.Values(&config{}, opts...)
			require.NoError(t, err)
			m := byName(vars)

			for _, n := range []string{"APP_PLAIN", "APP_GUARDED", "APP_BYTES", "APP_STR", "APP_LIST"} {
				assert.Equal(t, env.Masked, m[n].Value, n)
			}

			assert.Equal(t, "x="+env.Masked, m["APP_MAP[NAME]"].Value)
			assert.Empty(t, m["APP_EMPTY"].Value)
			assert.True(t, m["APP_EMPTY"].Set)
			assert.Equal(t, "1", m["APP_PORT"].Value)
		})
	}
}

func TestValues_NestedIndexes(t *testing.T) {
	type cfg struct {
		Items []struct{ Tags map[string]string }
	}
	t.Setenv("APP_ITEMS[0]_TAGS[Kx]", "v")

	vars, err := env.Values(&cfg{}, env.WithName("app"))
	require.NoError(t, err)
	m := byName(vars)

	assert.Equal(t, env.EnvVar{Name: "APP_ITEMS[N]_TAGS[NAME]", Setting: "items[N].tags.NAME", Value: "0.Kx=v", Set: true}, m["APP_ITEMS[N]_TAGS[NAME]"])
}

func TestValues_WithReplacer(t *testing.T) {
	type cfg struct{ APIUrl string }
	t.Setenv("APP_API_URL", "http://x")

	vars, err := env.Values(&cfg{}, env.WithName("app"), env.WithReplacer(map[string]string{"API": "Api"}))
	require.NoError(t, err)
	require.Len(t, vars, 1)
	assert.Equal(t, env.EnvVar{Name: "APP_API_URL", Setting: "apiurl", Value: "http://x", Set: true}, vars[0])
}

func TestValues_IndexError(t *testing.T) {
	type cfg struct {
		A string `env:"X"`
		B string `env:"X"`
	}

	_, err := env.Values(&cfg{})
	assert.Error(t, err)
}
