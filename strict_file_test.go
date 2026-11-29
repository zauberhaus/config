// Copyright 2026 Zauberhaus
// Licensed to Zauberhaus under one or more agreements.
// Zauberhaus licenses this file to you under the Apache 2.0 License.
// See the LICENSE file in the project root for more information.

// cspell:ignore treshold TRESHOLD nmae unmarshaler

package config_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/zauberhaus/config"
	"go.yaml.in/yaml/v3"
)

type strictSub struct {
	Name string `yaml:"name" json:"name" default:"sub"`
}

type strictConfig struct {
	Threshold    int                  `yaml:"threshold" json:"threshold"`
	AllowClients []string             `yaml:"allow-clients"`
	Sub          *strictSub           `yaml:"sub" json:"sub"`
	Members      map[string]strictSub `yaml:"members" json:"members"`
}

func TestStrictFile(t *testing.T) {
	tests := []struct {
		name    string
		file    string
		content string
		err     string
	}{
		{name: "yaml known keys", file: "c.yaml", content: "threshold: 2\nallow-clients: [a]\nsub:\n  name: x\n"},
		{name: "yaml empty", file: "c.yaml", content: ""},
		{name: "yaml comment only", file: "c.yaml", content: "# nothing\n"},
		{name: "yaml unknown key", file: "c.yaml", content: "treshold: 2\n", err: "treshold"},
		{name: "yaml unknown nested key", file: "c.yaml", content: "sub:\n  nmae: x\n", err: "nmae"},
		{name: "yaml unknown key in map", file: "c.yaml", content: "members:\n  a:\n    nmae: x\n", err: "nmae"},
		{name: "yaml leading separator", file: "c.yaml", content: "---\nthreshold: 2\n"},
		{name: "yaml trailing separator", file: "c.yaml", content: "threshold: 2\n---\n"},
		{name: "yaml second document", file: "c.yaml", content: "threshold: 2\n---\nthreshold: 3\n", err: "only one YAML document"},
		{name: "yaml document after empty ones", file: "c.yaml", content: "---\n---\n---\nthreshold: 3\n", err: "only one YAML document"},
		{name: "yaml broken second document", file: "c.yaml", content: "threshold: 2\n---\n[\n", err: "yaml"},
		{name: "json known keys", file: "c.json", content: `{"threshold": 2, "sub": {"name": "x"}}`},
		{name: "json unknown key", file: "c.json", content: `{"treshold": 2}`, err: "treshold"},
		{name: "json unknown nested key", file: "c.json", content: `{"sub": {"nmae": "x"}}`, err: "nmae"},
		{name: "json key with only a yaml tag", file: "c.json", content: `{"allow-clients": ["a"]}`, err: "allow-clients"},
		{name: "json trailing data", file: "c.json", content: `{} {}`, err: "invalid character"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			file := filepath.Join(t.TempDir(), tt.file)
			require.NoError(t, os.WriteFile(file, []byte(tt.content), 0o600))

			// without the option unknown keys are ignored
			if tt.name != "json trailing data" {
				_, _, err := config.Load[*strictConfig](config.WithFile(file))
				require.NoError(t, err)
			}

			cfg, used, err := config.Load[*strictConfig](config.WithFile(file), config.StrictFile)
			assert.Equal(t, file, used)

			if tt.err != "" {
				assert.ErrorContains(t, err, tt.err)
				assert.Nil(t, cfg)
				return
			}

			require.NoError(t, err)
			require.NotNil(t, cfg)
		})
	}
}

// encoding/json doesn't read yaml tags, so the key is silently dropped.
func TestJSONIgnoresYAMLTag(t *testing.T) {
	file := filepath.Join(t.TempDir(), "c.json")
	require.NoError(t, os.WriteFile(file, []byte(`{"allow-clients": ["a"]}`), 0o600))

	cfg, _, err := config.Load[*strictConfig](config.WithFile(file))
	require.NoError(t, err)
	assert.Empty(t, cfg.AllowClients)
}

type strictCustom struct {
	Name string
}

func (c *strictCustom) UnmarshalYAML(value *yaml.Node) error {
	type plain strictCustom
	return value.Decode((*plain)(c))
}

func (c *strictCustom) UnmarshalJSON(data []byte) error {
	type plain strictCustom
	return json.Unmarshal(data, (*plain)(c))
}

func TestStrictFile_Load(t *testing.T) {
	write := func(t *testing.T, name string, content string) string {
		file := filepath.Join(t.TempDir(), name)
		require.NoError(t, os.WriteFile(file, []byte(content), 0o600))
		return file
	}

	t.Run("optional pointer struct", func(t *testing.T) {
		file := write(t, "c.yaml", "sub: {}\n")

		cfg, _, err := config.Load[*strictConfig](config.WithFile(file), config.StrictFile)
		require.NoError(t, err)
		require.NotNil(t, cfg.Sub)
		assert.Equal(t, "sub", cfg.Sub.Name)
	})

	t.Run("searched file", func(t *testing.T) {
		file := write(t, "strict-search.yaml", "treshold: 2\n")

		_, used, err := config.Load[*strictConfig](config.WithName("strict-search"), config.WithPaths(filepath.Dir(file)), config.StrictFile)
		assert.Equal(t, file, used)
		assert.ErrorContains(t, err, "treshold")
	})

	t.Run("no file", func(t *testing.T) {
		t.Setenv("HOME", t.TempDir())

		cfg, used, err := config.Load[*strictConfig](config.WithName("strict-none"), config.StrictFile)
		require.NoError(t, err)
		assert.Empty(t, used)
		assert.NotNil(t, cfg)
	})

	t.Run("unknown environment variable", func(t *testing.T) {
		t.Setenv("STRICT_ENV_TRESHOLD", "2")
		file := write(t, "c.yaml", "threshold: 1\n")

		cfg, _, err := config.Load[*strictConfig](config.WithName("strict-env"), config.WithFile(file), config.StrictFile)
		require.NoError(t, err)
		assert.Equal(t, 1, cfg.Threshold)
	})

	// types with their own unmarshal method have to check their keys themselves
	for name, content := range map[string]string{
		"c.yaml": "custom:\n  nmae: x\n",
		"c.json": `{"Custom": {"nmae": "x"}}`,
	} {
		t.Run("custom unmarshaler "+name, func(t *testing.T) {
			type Config struct {
				Custom strictCustom
			}

			_, _, err := config.Load[*Config](config.WithFile(write(t, name, content)), config.StrictFile)
			assert.NoError(t, err)
		})
	}
}
