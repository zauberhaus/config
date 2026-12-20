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
	"github.com/zauberhaus/config/pkg/types"
)

type configFlagConfig struct {
	Config string `yaml:"-" json:"-" storage:"-"`
	Host   string `yaml:"host" json:"host" default:"localhost"`
}

// configFlag returns flags with --config bound, set to value if set is true.
func configFlag(t *testing.T, value string, set bool) *flags.Flags {
	t.Helper()

	fs := pflag.NewFlagSet("test", pflag.ContinueOnError)
	fs.StringP("config", "c", "", "config file")

	if set {
		require.NoError(t, fs.Set("config", value))
	}

	fl := flags.NewFlagList(nil)
	require.NoError(t, fl.BindFlag(fs, "config", fs.Lookup("config")))

	return fl
}

// writeConfig writes a config file setting host into a new directory.
func writeConfig(t *testing.T, name string, host string) string {
	t.Helper()

	file := filepath.Join(t.TempDir(), name)
	data := "host: " + host + "\n"

	if filepath.Ext(name) == ".json" {
		data = `{"host": "` + host + `"}`
	}

	require.NoError(t, os.WriteFile(file, []byte(data), 0o600))

	return file
}

func TestLoad_ConfigFlag(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("CONFIG", "")
	t.Setenv("APP_CONFIG", "")

	// found by the search without the flag
	require.NoError(t, os.WriteFile(filepath.Join(home, "app.yaml"), []byte("host: search\n"), 0o600))

	t.Run("flag selects the file", func(t *testing.T) {
		for _, name := range []string{"flag.yaml", "flag.json"} {
			file := writeConfig(t, name, "flag")

			cfg, f, err := config.Load[*configFlagConfig](config.WithName("app"), config.WithFlags(configFlag(t, file, true)))
			require.NoError(t, err, name)

			assert.Equal(t, file, f, name)
			assert.Equal(t, "flag", cfg.Host, name)
			assert.Equal(t, file, cfg.Config, "the flag still sets its field")
		}
	})

	t.Run("flag wins over the env var", func(t *testing.T) {
		file := writeConfig(t, "flag.yaml", "flag")
		t.Setenv("APP_CONFIG", writeConfig(t, "env.yaml", "env"))
		t.Setenv("CONFIG", writeConfig(t, "env.yaml", "env"))

		cfg, f, err := config.Load[*configFlagConfig](config.WithName("app"), config.WithFlags(configFlag(t, file, true)))
		require.NoError(t, err)

		assert.Equal(t, file, f)
		assert.Equal(t, "flag", cfg.Host)
	})

	t.Run("WithFile wins over the flag", func(t *testing.T) {
		file := writeConfig(t, "file.yaml", "file")

		cfg, f, err := config.Load[*configFlagConfig](config.WithFile(file),
			config.WithFlags(configFlag(t, writeConfig(t, "flag.yaml", "flag"), true)))
		require.NoError(t, err)

		assert.Equal(t, file, f)
		assert.Equal(t, "file", cfg.Host)
	})

	t.Run("relative path", func(t *testing.T) {
		file := writeConfig(t, "rel.yaml", "relative")
		t.Chdir(filepath.Dir(file))

		want, err := filepath.EvalSymlinks(file)
		require.NoError(t, err)

		cfg, f, err := config.Load[*configFlagConfig](config.WithName("app"), config.WithFlags(configFlag(t, "rel.yaml", true)))
		require.NoError(t, err)

		got, err := filepath.EvalSymlinks(f)
		require.NoError(t, err)

		assert.True(t, filepath.IsAbs(f), f)
		assert.Equal(t, want, got)
		assert.Equal(t, "relative", cfg.Host)
	})

	t.Run("ignored if not set", func(t *testing.T) {
		cfg, f, err := config.Load[*configFlagConfig](config.WithName("app"), config.WithFlags(configFlag(t, "", false)))
		require.NoError(t, err)

		assert.Equal(t, filepath.Join(home, "app.yaml"), f)
		assert.Equal(t, "search", cfg.Host)
	})

	t.Run("ignored if empty", func(t *testing.T) {
		cfg, f, err := config.Load[*configFlagConfig](config.WithName("app"), config.WithFlags(configFlag(t, "", true)))
		require.NoError(t, err)

		assert.Equal(t, filepath.Join(home, "app.yaml"), f)
		assert.Equal(t, "search", cfg.Host)
	})

	t.Run("ignored if not a string flag", func(t *testing.T) {
		type intConfig struct {
			Config int    `yaml:"-"`
			Host   string `yaml:"host"`
		}

		fs := pflag.NewFlagSet("test", pflag.ContinueOnError)
		fs.Int("config", 0, "")
		require.NoError(t, fs.Set("config", "1"))

		fl := flags.NewFlagList(nil)
		require.NoError(t, fl.BindFlag(fs, "config", fs.Lookup("config")))

		cfg, f, err := config.Load[*intConfig](config.WithName("app"), config.WithFlags(fl))
		require.NoError(t, err)

		assert.Equal(t, filepath.Join(home, "app.yaml"), f)
		assert.Equal(t, "search", cfg.Host)
		assert.Equal(t, 1, cfg.Config)
	})

	t.Run("DefaultConfigFile", func(t *testing.T) {
		file := writeConfig(t, "flag.yaml", "flag")

		f, err := config.DefaultConfigFile(config.WithName("app"), config.WithFlags(configFlag(t, file, true)))
		require.NoError(t, err)
		assert.Equal(t, file, f)
	})
}

// The flag is found by the field it's bound to, "config", not by its name.
func TestLoad_ConfigFlagWithoutField(t *testing.T) {
	t.Setenv("HOME", t.TempDir())

	type noField struct {
		Host string `yaml:"host"`
	}

	file := writeConfig(t, "flag.yaml", "flag")

	_, _, err := config.Load[*noField](config.WithName("app"), config.WithFlags(configFlag(t, file, true)))
	require.Error(t, err)
	assert.Contains(t, err.Error(), "field not found: config")
}

func TestLoad_ConfigEnvName(t *testing.T) {
	t.Setenv("HOME", t.TempDir())

	for name, envVar := range map[string]string{
		"":       "CONFIG",
		"app":    "APP_CONFIG",
		"my-app": "MY_APP_CONFIG",
		"myApp":  "MY_APP_CONFIG",
		"MY_APP": "MY_APP_CONFIG",
	} {
		t.Run(envVar, func(t *testing.T) {
			file := writeConfig(t, "env.yaml", "env")

			// only the variable of the name counts
			for _, v := range []string{"CONFIG", "APP_CONFIG", "MY_APP_CONFIG"} {
				t.Setenv(v, "")
			}

			t.Setenv(envVar, file)

			var opts []config.Option
			if name != "" {
				opts = append(opts, config.WithName(name))
			}

			got, err := config.DefaultConfigFile(opts...)
			require.NoError(t, err)
			assert.Equal(t, file, got)
		})
	}

	t.Run("CONFIG is ignored with a name", func(t *testing.T) {
		t.Setenv("APP_CONFIG", "")
		t.Setenv("CONFIG", writeConfig(t, "env.yaml", "env"))

		got, err := config.DefaultConfigFile(config.WithName("app"))
		require.NoError(t, err)
		assert.Empty(t, got)
	})
}

func TestLoad_ConfigFlagExtension(t *testing.T) {
	t.Setenv("HOME", t.TempDir())

	conf := writeConfig(t, "app.conf", "conf")

	t.Run("accepted extension", func(t *testing.T) {
		cfg, f, err := config.Load[*configFlagConfig](config.WithExtension(".conf", types.YAML),
			config.WithFlags(configFlag(t, conf, true)))
		require.NoError(t, err)
		assert.Equal(t, conf, f)
		assert.Equal(t, "conf", cfg.Host)
	})

	t.Run("other extension detected by content", func(t *testing.T) {
		file := writeConfig(t, "app.yaml", "yaml")

		cfg, f, err := config.Load[*configFlagConfig](config.WithExtension(".json", types.JSON),
			config.WithFlags(configFlag(t, file, true)))
		require.NoError(t, err)
		assert.Equal(t, file, f)
		assert.Equal(t, "yaml", cfg.Host)
	})

	t.Run("missing file with other extension", func(t *testing.T) {
		missing := filepath.Join(t.TempDir(), "app.yaml")

		_, _, err := config.Load[*configFlagConfig](config.WithExtension(".json", types.JSON),
			config.WithFlags(configFlag(t, missing, true)))
		require.Error(t, err)
		assert.Contains(t, err.Error(), "unknown file type")
	})
}

// <NAME>_CONFIG only selects the config file: it doesn't set a field.
func TestLoad_ConfigEnvNotAField(t *testing.T) {
	t.Setenv("HOME", t.TempDir())

	file := writeConfig(t, "env.yaml", "env")
	t.Setenv("APP_CONFIG", file)

	t.Run("strict without a Config field", func(t *testing.T) {
		type noField struct {
			Host string `yaml:"host"`
		}

		cfg, f, err := config.Load[*noField](config.WithName("app"), config.Strict)
		require.NoError(t, err)
		assert.Equal(t, file, f)
		assert.Equal(t, "env", cfg.Host)
	})

	t.Run("Config field of another type", func(t *testing.T) {
		type intField struct {
			Config int    `yaml:"-"`
			Host   string `yaml:"host"`
		}

		cfg, f, err := config.Load[*intField](config.WithName("app"), config.Strict)
		require.NoError(t, err)
		assert.Equal(t, file, f)
		assert.Equal(t, 0, cfg.Config)
		assert.Equal(t, "env", cfg.Host)
	})

	t.Run("string Config field isn't set by it", func(t *testing.T) {
		var src source.Sources

		cfg, _, err := config.Load[*configFlagConfig](config.WithName("app"), config.WithSources(&src))
		require.NoError(t, err)
		assert.Empty(t, cfg.Config)

		_, ok := src.Get("config")
		assert.False(t, ok, "no source recorded for the field")
	})

	t.Run("--config still sets the field", func(t *testing.T) {
		flagFile := writeConfig(t, "flag.yaml", "flag")

		cfg, f, err := config.Load[*configFlagConfig](config.WithName("app"), config.Strict,
			config.WithFlags(configFlag(t, flagFile, true)))
		require.NoError(t, err)
		assert.Equal(t, flagFile, f)
		assert.Equal(t, flagFile, cfg.Config)
		assert.Equal(t, "flag", cfg.Host)
	})

	t.Run("other variables still set fields", func(t *testing.T) {
		t.Setenv("APP_HOST", "from-env")

		cfg, _, err := config.Load[*configFlagConfig](config.WithName("app"), config.Strict)
		require.NoError(t, err)
		assert.Equal(t, "from-env", cfg.Host)
	})
}

func TestConfigEnv(t *testing.T) {
	for name, want := range map[string]string{
		"":       "CONFIG",
		"app":    "APP_CONFIG",
		"my-app": "MY_APP_CONFIG",
		"myApp":  "MY_APP_CONFIG",
		"MY_APP": "MY_APP_CONFIG",
	} {
		assert.Equal(t, want, config.ConfigEnv(name), name)
	}
}
