// Copyright 2026 Zauberhaus
// Licensed to Zauberhaus under one or more agreements.
// Zauberhaus licenses this file to you under the Apache 2.0 License.
// See the LICENSE file in the project root for more information.

package config_test

import (
	"os"
	"path/filepath"
	"runtime"
	"syscall"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/zauberhaus/config"
	"github.com/zauberhaus/config/pkg/types"
)

// chdir changes the working directory for the duration of the test.
func chdir(t *testing.T, dir string) {
	t.Helper()

	old, err := os.Getwd()
	require.NoError(t, err)
	require.NoError(t, os.Chdir(dir))

	t.Cleanup(func() { _ = os.Chdir(old) })
}

func TestLoad_FindConfigFile(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("CONFIG", "")

	chdir(t, t.TempDir())

	t.Run("ignores entries that can't be a config file", func(t *testing.T) {
		noise := t.TempDir()

		// None of these may be picked up, although the name matches.
		require.NoError(t, os.Mkdir(filepath.Join(noise, "find-app.json"), 0755))
		require.NoError(t, os.WriteFile(filepath.Join(noise, ".find-app.json"), []byte(`{"host": "dotfile"}`), 0644))
		require.NoError(t, os.WriteFile(filepath.Join(noise, "find-app..json"), []byte(`{"host": "dots"}`), 0644))
		require.NoError(t, os.WriteFile(filepath.Join(noise, "find-app"), []byte(`{"host": "no-ext"}`), 0644))
		require.NoError(t, os.WriteFile(filepath.Join(noise, "a.b"), []byte(`{"host": "short"}`), 0644))
		require.NoError(t, os.WriteFile(filepath.Join(noise, "other.json"), []byte(`{"host": "other"}`), 0644))

		real := t.TempDir()
		want := filepath.Join(real, "find-app.json")
		require.NoError(t, os.WriteFile(want, []byte(`{"host": "real.host.com"}`), 0644))

		cfg, f, err := config.Load[*TestLoadConfig](config.WithName("find-app"), config.WithPaths(noise, real))
		require.NoError(t, err)
		assert.Equal(t, want, f)
		assert.Equal(t, "real.host.com", cfg.Host)
	})

	t.Run("takes the extensions in their order", func(t *testing.T) {
		dir := t.TempDir()
		require.NoError(t, os.WriteFile(filepath.Join(dir, "find-app.json"), []byte(`{"host": "json"}`), 0644))
		require.NoError(t, os.WriteFile(filepath.Join(dir, "find-app.yaml"), []byte("host: yaml\n"), 0644))

		cfg, f, err := config.Load[*TestLoadConfig](config.WithName("find-app"), config.WithPaths(dir))
		require.NoError(t, err)
		assert.Equal(t, filepath.Join(dir, "find-app.json"), f, ".json comes first by default")
		assert.Equal(t, "json", cfg.Host)

		yamlFirst := config.WithExtensions([]types.Extension{{Name: ".yaml", FileType: types.YAML}, {Name: ".json", FileType: types.JSON}})

		cfg, f, err = config.Load[*TestLoadConfig](config.WithName("find-app"), config.WithPaths(dir), yamlFirst)
		require.NoError(t, err)
		assert.Equal(t, filepath.Join(dir, "find-app.yaml"), f)
		assert.Equal(t, "yaml", cfg.Host)
	})

	t.Run("ignores files with an unknown extension", func(t *testing.T) {
		noise := t.TempDir()
		require.NoError(t, os.WriteFile(filepath.Join(noise, "find-app.txt"), []byte(`{"host": "txt"}`), 0644))

		cfg, f, err := config.Load[*TestLoadConfig](config.WithName("find-app"), config.WithPaths(noise))
		require.NoError(t, err)
		assert.Empty(t, f) // not picked up, defaults are used
		assert.Equal(t, "localhost", cfg.Host)
	})

	t.Run("skips search paths that can't be read", func(t *testing.T) {
		real := t.TempDir()
		want := filepath.Join(real, "find-app.yaml")
		require.NoError(t, os.WriteFile(want, []byte("host: real.host.com\n"), 0644))

		missing := filepath.Join(t.TempDir(), "does-not-exist")

		cfg, f, err := config.Load[*TestLoadConfig](config.WithName("find-app"), config.WithPaths(missing, real))
		require.NoError(t, err)
		assert.Equal(t, want, f)
		assert.Equal(t, "real.host.com", cfg.Host)
	})

	t.Run("no config file found", func(t *testing.T) {
		cfg, f, err := config.Load[*TestLoadConfig](config.WithName("find-app"), config.WithPaths(t.TempDir()))
		require.NoError(t, err)
		assert.Empty(t, f)
		assert.Equal(t, "localhost", cfg.Host)
	})

	t.Run("error if the home directory is unknown", func(t *testing.T) {
		if runtime.GOOS == "windows" || runtime.GOOS == "plan9" {
			t.Skip("home directory is not taken from $HOME")
		}

		t.Setenv("HOME", "")
		t.Setenv("XDG_CONFIG_HOME", "")

		cfg, _, err := config.Load[*TestLoadConfig](config.WithName("find-app"))
		assert.Nil(t, cfg)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "get config dir failed") // the config dir is below home too
	})

	t.Run("error if the working directory is gone", func(t *testing.T) {
		if runtime.GOOS == "windows" {
			t.Skip("a working directory can't be removed on windows")
		}

		gone := t.TempDir()
		chdir(t, gone)
		require.NoError(t, os.Remove(gone))

		if _, err := os.Getwd(); err == nil {
			t.Skip("os.Getwd still works after removing the working directory")
		}

		cfg, _, err := config.Load[*TestLoadConfig](config.WithName("find-app"), config.WithWorkingDir(true))
		assert.Nil(t, cfg)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "get working dir failed")
	})
}

func TestLoad_OptionalPointerFromJSON(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("CONFIG", "")

	chdir(t, t.TempDir())

	file := filepath.Join(t.TempDir(), "sub2.json")
	require.NoError(t, os.WriteFile(file, []byte(`{"sub2": {"name": "json name"}}`), 0644))

	cfg, f, err := config.Load[*TestLoadConfig](config.WithFile(file))
	require.NoError(t, err)
	assert.Equal(t, file, f)

	if assert.NotNil(t, cfg.Sub2) {
		assert.Equal(t, "json name", cfg.Sub2.Name)
		assert.Equal(t, "sub2-default", cfg.Sub2.Other) // default survives the reload
	}
}

func TestLoad_WorkingDir(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("CONFIG", "")

	wd, err := filepath.EvalSymlinks(t.TempDir()) // as reported by os.Getwd
	require.NoError(t, err)
	chdir(t, wd)

	wdFile := filepath.Join(wd, "wd-app.yaml")
	require.NoError(t, os.WriteFile(wdFile, []byte("host: wd.host.com\n"), 0644))

	t.Run("not searched by default", func(t *testing.T) {
		cfg, f, err := config.Load[*TestLoadConfig](config.WithName("wd-app"))
		require.NoError(t, err)
		assert.Empty(t, f)
		assert.Equal(t, "localhost", cfg.Host)
	})

	t.Run("searched when enabled", func(t *testing.T) {
		cfg, f, err := config.Load[*TestLoadConfig](config.WithName("wd-app"), config.WithWorkingDir(true))
		require.NoError(t, err)
		assert.Equal(t, wdFile, f)
		assert.Equal(t, "wd.host.com", cfg.Host)
	})

	t.Run("home directory is still searched", func(t *testing.T) {
		homeFile := filepath.Join(home, "wd-app.json")
		require.NoError(t, os.WriteFile(homeFile, []byte(`{"host": "home.host.com"}`), 0644))
		t.Cleanup(func() { _ = os.Remove(homeFile) })

		cfg, f, err := config.Load[*TestLoadConfig](config.WithName("wd-app"))
		require.NoError(t, err)
		assert.Equal(t, homeFile, f)
		assert.Equal(t, "home.host.com", cfg.Host)

		// the working directory comes before the home directory
		cfg, f, err = config.Load[*TestLoadConfig](config.WithName("wd-app"), config.WithWorkingDir(true))
		require.NoError(t, err)
		assert.Equal(t, wdFile, f)
		assert.Equal(t, "wd.host.com", cfg.Host)
	})
}

func TestLoad_PathTraversal(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("CONFIG", "")

	dir := t.TempDir()
	chdir(t, dir)

	t.Run("dots inside a name are fine", func(t *testing.T) {
		file := filepath.Join(dir, "app..v2.json")
		require.NoError(t, os.WriteFile(file, []byte(`{"host": "dots.host.com"}`), 0644))

		cfg, _, err := config.Load[*TestLoadConfig](config.WithFile(file))
		require.NoError(t, err)
		assert.Equal(t, "dots.host.com", cfg.Host)

		t.Setenv("CONFIG", file)

		cfg, _, err = config.Load[*TestLoadConfig]()
		require.NoError(t, err)
		assert.Equal(t, "dots.host.com", cfg.Host)
	})

	for _, p := range []string{"..", "../app.json", "sub/../../app.json", dir + "/../app.json"} {
		t.Run(p, func(t *testing.T) {
			_, _, err := config.Load[*TestLoadConfig](config.WithFile(p))
			assert.ErrorContains(t, err, "path traversal attempt")

			t.Setenv("CONFIG", p)

			_, _, err = config.Load[*TestLoadConfig]()
			assert.ErrorContains(t, err, "path traversal attempt")
		})
	}
}

func TestLoad_FileChecks(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("file modes and symlinks work differently on windows")
	}

	t.Setenv("HOME", t.TempDir())
	t.Setenv("CONFIG", "")

	chdir(t, t.TempDir())

	writeFile := func(t *testing.T, dir string, name string, mode os.FileMode) string {
		t.Helper()

		file := filepath.Join(dir, name)
		require.NoError(t, os.WriteFile(file, []byte(`{"host": "file.host.com"}`), 0600))
		require.NoError(t, os.Chmod(file, mode)) // not affected by the umask

		return file
	}

	t.Run("world-writable file is rejected", func(t *testing.T) {
		dir := t.TempDir()
		file := writeFile(t, dir, "ww-app.json", 0666)

		_, _, err := config.Load[*TestLoadConfig](config.WithFile(file))
		assert.ErrorContains(t, err, "is writable by others")

		_, _, err = config.Load[*TestLoadConfig](config.WithName("ww-app"), config.WithPaths(dir))
		assert.ErrorContains(t, err, "is writable by others")
	})

	t.Run("world-writable file is allowed if enabled", func(t *testing.T) {
		file := writeFile(t, t.TempDir(), "ww-app.json", 0666)

		cfg, _, err := config.Load[*TestLoadConfig](config.WithFile(file), config.WithWorldWritable(true))
		require.NoError(t, err)
		assert.Equal(t, "file.host.com", cfg.Host)
	})

	t.Run("group-writable file is fine", func(t *testing.T) {
		file := writeFile(t, t.TempDir(), "gw-app.json", 0664)

		cfg, _, err := config.Load[*TestLoadConfig](config.WithFile(file))
		require.NoError(t, err)
		assert.Equal(t, "file.host.com", cfg.Host)
	})

	t.Run("FIFO is rejected without blocking", func(t *testing.T) {
		file := filepath.Join(t.TempDir(), "fifo-app.json")
		require.NoError(t, syscall.Mkfifo(file, 0600))

		_, _, err := config.Load[*TestLoadConfig](config.WithFile(file))
		assert.ErrorContains(t, err, "is not a regular file")
	})

	t.Run("unreadable file is an error", func(t *testing.T) {
		if os.Geteuid() == 0 {
			t.Skip("root can read any file")
		}

		file := writeFile(t, t.TempDir(), "unreadable-app.json", 0o000)

		cfg, _, err := config.Load[*TestLoadConfig](config.WithFile(file))
		assert.Nil(t, cfg)
		assert.ErrorIs(t, err, os.ErrPermission)
	})

	t.Run("symlink inside the search directory is followed", func(t *testing.T) {
		dir := t.TempDir()
		target := writeFile(t, dir, "target.json", 0644)
		require.NoError(t, os.Symlink(filepath.Base(target), filepath.Join(dir, "link-app.json")))

		cfg, _, err := config.Load[*TestLoadConfig](config.WithName("link-app"), config.WithPaths(dir))
		require.NoError(t, err)
		assert.Equal(t, "file.host.com", cfg.Host)
	})

	t.Run("symlink out of the search directory is rejected", func(t *testing.T) {
		target := writeFile(t, t.TempDir(), "target.json", 0644)

		dir := t.TempDir()
		link := filepath.Join(dir, "link-app.json")
		require.NoError(t, os.Symlink(target, link))

		_, _, err := config.Load[*TestLoadConfig](config.WithName("link-app"), config.WithPaths(dir))
		assert.Error(t, err)

		// an explicitly given file may be a symlink to anywhere
		cfg, _, err := config.Load[*TestLoadConfig](config.WithFile(link))
		require.NoError(t, err)
		assert.Equal(t, "file.host.com", cfg.Host)

		t.Setenv("CONFIG", link)

		cfg, _, err = config.Load[*TestLoadConfig]()
		require.NoError(t, err)
		assert.Equal(t, "file.host.com", cfg.Host)
	})
}

func TestDefaultConfigFile(t *testing.T) {
	setup := func(t *testing.T) (string, string) {
		t.Setenv("HOME", t.TempDir())
		t.Setenv("CONFIG", "")

		dir := t.TempDir()
		file := filepath.Join(dir, "default-test.yaml")
		require.NoError(t, os.WriteFile(file, []byte("a: 1\n"), 0o600))

		return dir, file
	}

	t.Run("searched file", func(t *testing.T) {
		dir, file := setup(t)

		got, err := config.DefaultConfigFile(config.WithName("default-test"), config.WithPaths(dir))
		require.NoError(t, err)
		assert.Equal(t, file, got)
	})

	t.Run("nothing found", func(t *testing.T) {
		setup(t)

		got, err := config.DefaultConfigFile(config.WithName("default-test"))
		require.NoError(t, err)
		assert.Empty(t, got)
	})

	t.Run("--config wins over CONFIG", func(t *testing.T) {
		dir, _ := setup(t)
		other := filepath.Join(t.TempDir(), "other.json")
		t.Setenv("DEFAULT_TEST_CONFIG", other)

		flagFile := writeConfig(t, "flag.yaml", "flag")

		got, err := config.DefaultConfigFile(config.WithName("default-test"), config.WithPaths(dir),
			config.WithFlags(configFlag(t, flagFile, true)))
		require.NoError(t, err)
		assert.Equal(t, flagFile, got)

		// without the flag being set, CONFIG is used again
		got, err = config.DefaultConfigFile(config.WithName("default-test"), config.WithPaths(dir),
			config.WithFlags(configFlag(t, "", false)))
		require.NoError(t, err)
		assert.Equal(t, other, got)
	})

	t.Run("CONFIG wins over the search", func(t *testing.T) {
		dir, _ := setup(t)
		other := filepath.Join(t.TempDir(), "other.json")
		t.Setenv("DEFAULT_TEST_CONFIG", other)

		got, err := config.DefaultConfigFile(config.WithName("default-test"), config.WithPaths(dir))
		require.NoError(t, err)
		assert.Equal(t, other, got)
	})

	t.Run("WithFile wins over CONFIG", func(t *testing.T) {
		setup(t)
		t.Setenv("CONFIG", "other.json")

		got, err := config.DefaultConfigFile(config.WithFile("missing.yaml"))
		require.NoError(t, err)
		assert.Equal(t, "missing.yaml", got)
	})

	t.Run("path traversal", func(t *testing.T) {
		setup(t)

		got, err := config.DefaultConfigFile(config.WithFile("../app.yaml"))
		assert.ErrorContains(t, err, "path traversal")
		assert.Empty(t, got)

		t.Setenv("CONFIG", "../app.yaml")

		got, err = config.DefaultConfigFile()
		assert.ErrorContains(t, err, "path traversal")
		assert.Empty(t, got)
	})
}

func TestConfigPaths(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", "") // Linux: the config dir is then below home

	configDir, err := os.UserConfigDir()
	require.NoError(t, err)

	cwd := t.TempDir()
	chdir(t, cwd)

	cwd, err = os.Getwd() // resolves symlinks in the temp dir
	require.NoError(t, err)

	t.Run("home only", func(t *testing.T) {
		got, err := config.ConfigPaths(nil)
		require.NoError(t, err)
		assert.Equal(t, []string{home}, got, "no app folder without a name")
	})

	t.Run("app folder with a name", func(t *testing.T) {
		got, err := config.ConfigPaths(config.GetConfigOptions(config.WithName("my-app")))
		require.NoError(t, err)
		assert.Equal(t, []string{filepath.Join(configDir, "my-app"), home}, got)
	})

	t.Run("search order, absolute and clean", func(t *testing.T) {
		paths := []string{"/etc/app/", "missing"}

		opts := config.GetConfigOptions(config.WithName("my-app"), config.WithPaths(paths...), config.WithWorkingDir(true))

		got, err := config.ConfigPaths(opts)
		require.NoError(t, err)
		assert.Equal(t, []string{"/etc/app", filepath.Join(cwd, "missing"), filepath.Join(configDir, "my-app"), cwd, home}, got)
		assert.Equal(t, []string{"/etc/app/", "missing"}, paths, "the options must not be changed")
	})

	t.Run("listed with CONFIG set", func(t *testing.T) {
		t.Setenv("CONFIG", "other.yaml")

		got, err := config.ConfigPaths(nil)
		require.NoError(t, err)
		assert.Equal(t, []string{home}, got)
	})

	t.Run("found in the app folder", func(t *testing.T) {
		type Config struct{ Host string }

		dir := filepath.Join(configDir, "my-app")
		require.NoError(t, os.MkdirAll(dir, 0o700))

		file := filepath.Join(dir, "my-app.yaml")
		require.NoError(t, os.WriteFile(file, []byte("host: from-app-folder\n"), 0o600))

		cfg, used, err := config.Load[*Config](config.WithName("my-app"))
		require.NoError(t, err)
		assert.Equal(t, file, used)
		assert.Equal(t, "from-app-folder", cfg.Host)
	})

	t.Run("no home directory", func(t *testing.T) {
		t.Setenv("HOME", "")

		got, err := config.ConfigPaths(nil)
		assert.ErrorContains(t, err, "get homedir failed")
		assert.Nil(t, got)

		got, err = config.ConfigPaths(config.GetConfigOptions(config.WithName("my-app")))
		assert.ErrorContains(t, err, "get config dir failed")
		assert.Nil(t, got)
	})
}

func TestSkipPathErrors(t *testing.T) {
	type Config struct{ Host string }

	setup := func(t *testing.T) (string, string) {
		t.Setenv("HOME", "")
		t.Setenv("XDG_CONFIG_HOME", "")
		t.Setenv("CONFIG", "")

		dir := t.TempDir()
		file := filepath.Join(dir, "skip-test.yaml")
		require.NoError(t, os.WriteFile(file, []byte("host: from-file\n"), 0o600))

		return dir, file
	}

	name := config.WithName("skip-test")

	t.Run("fails without the option", func(t *testing.T) {
		dir, _ := setup(t)

		_, _, err := config.Load[*Config](name, config.WithPaths(dir))
		assert.ErrorContains(t, err, "get config dir failed")
	})

	t.Run("uses the other paths", func(t *testing.T) {
		dir, file := setup(t)
		opts := []config.Option{name, config.WithPaths(filepath.Join(dir, "missing"), dir), config.SkipPathErrors}

		cfg, used, err := config.Load[*Config](opts...)
		require.NoError(t, err)
		assert.Equal(t, file, used)
		assert.Equal(t, "from-file", cfg.Host)

		used, err = config.DefaultConfigFile(opts...)
		require.NoError(t, err)
		assert.Equal(t, file, used)

		options := config.GetConfigOptions(opts...)

		dirs, err := config.ConfigPaths(options)
		require.NoError(t, err)
		assert.Equal(t, []string{filepath.Join(dir, "missing"), dir}, dirs)
	})

	t.Run("usable path without a config file", func(t *testing.T) {
		setup(t)

		_, used, err := config.Load[*Config](name, config.WithPaths(t.TempDir()), config.SkipPathErrors)
		require.NoError(t, err)
		assert.Empty(t, used)
	})

	t.Run("no path can be read", func(t *testing.T) {
		dir, _ := setup(t)

		_, _, err := config.Load[*Config](name, config.WithPaths(filepath.Join(dir, "missing")), config.SkipPathErrors)
		assert.ErrorContains(t, err, "no usable config search path")
		assert.ErrorContains(t, err, "get config dir failed")
		assert.ErrorContains(t, err, "get homedir failed")
		assert.ErrorIs(t, err, os.ErrNotExist)
	})

	t.Run("no path at all", func(t *testing.T) {
		setup(t)

		opts := config.GetConfigOptions(config.SkipPathErrors)

		dirs, err := config.ConfigPaths(opts)
		assert.ErrorContains(t, err, "no usable config search path")
		assert.Nil(t, dirs)

		_, err = config.DefaultConfigFile(config.SkipPathErrors)
		assert.ErrorContains(t, err, "get homedir failed")
	})
}
