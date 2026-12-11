// Copyright 2026 Zauberhaus
// Licensed to Zauberhaus under one or more agreements.
// Zauberhaus licenses this file to you under the Apache 2.0 License.
// See the LICENSE file in the project root for more information.

package config

import (
	"bytes"
	"context"
	"encoding/json"
	std_errors "errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"

	"github.com/creasty/defaults"
	"github.com/zauberhaus/config/pkg/env"
	"github.com/zauberhaus/config/pkg/errors"
	"github.com/zauberhaus/config/pkg/flags"
	"github.com/zauberhaus/config/pkg/index"
	"github.com/zauberhaus/config/pkg/source"
	"github.com/zauberhaus/lookup"
	"go.yaml.in/yaml/v3"
)

var (
	extensions = []Extension{
		{
			Name:     ".json",
			FileType: JSON,
		},
		{
			Name:     ".yaml",
			FileType: YAML,
		},
		{
			Name:     ".yml",
			FileType: YAML,
		},
	}
)

// DefaultConfigFile returns the config file Load would read with the same
// options, without reading it: the WithFile path, else $CONFIG, else the first
// match in the search directories. It returns "" if the search finds nothing.
// A file named by WithFile or $CONFIG is returned even if it doesn't exist.
func DefaultConfigFile(options ...Option) (string, error) {
	o := &ConfigOptions{}
	for _, opt := range options {
		opt.Set(o)
	}

	if _, err := resolveConfigFile(o); err != nil {
		return "", err
	}

	return o.File, nil
}

// ConfigPaths returns the directories Load searches for a config file with the
// same options, as absolute paths in search order: the WithPaths directories,
// the working directory with WithWorkingDir, and the home directory. They are
// listed whether they exist or not. Load doesn't search them if the file is
// given with WithFile or $CONFIG (see DefaultConfigFile).
func ConfigPaths(options ...Option) ([]string, error) {
	o := &ConfigOptions{}
	for _, opt := range options {
		opt.Set(o)
	}

	paths, _, err := searchPaths(o)

	return paths, err
}

func Load[P ~*T, T any](options ...Option) (P, string, error) {
	o := &ConfigOptions{}
	for _, opt := range options {
		opt.Set(o)
	}

	if o.ctx == nil {
		o.ctx = context.Background()
	}

	searched, err := resolveConfigFile(o)
	if err != nil {
		return nil, "", err
	}

	np := *new(T)
	cfg := &np

	err = defaults.Set(cfg)
	if err != nil {
		return nil, "", err
	}

	if len(o.Index) == 0 {
		d, err := index.New[T](o.Replacer)
		if err != nil {
			return *new(P), "", err
		}

		o.Index = d
	}

	optional := []string{}

	for _, v := range o.Index {
		if v.Optional {
			optional = append(optional, v.Path)
		}
	}

	if len(o.File) > 0 {
		data, err := readConfigFile(o.File, searched, o.WorldWritable)
		if err != nil {
			return nil, o.File, err
		}

		switch o.FileType {
		case JSON:
			err = json.Unmarshal(data, cfg)
		case YAML:
			err = yaml.Unmarshal(data, cfg)
		default:
			return nil, o.File, fmt.Errorf("unknown file type: %s (%v)", o.File, o.FileType)
		}

		if err != nil {
			return nil, o.File, err
		}

		if o.StrictFile {
			if err := checkKnownFields[T](data, o.FileType); err != nil {
				return nil, o.File, fmt.Errorf("config file %s: %w", o.File, err)
			}
		}

		if o.Sources != nil {
			if err := recordFile(o.Sources, o.File, data); err != nil {
				return nil, o.File, err
			}
		}

		// set default values for struct pointer if set by config file
		if len(optional) > 0 {
			var changed []string

			for _, v := range optional {
				ok, err := lookup.Exists(cfg, v)
				if err != nil {
					return nil, "", err
				}

				if ok {
					changed = append(changed, v)
				}
			}

			// set defaults and reload config file
			if len(changed) > 0 {
				np := *new(T)
				tmp := &np

				err = defaults.Set(tmp)
				if err != nil {
					return nil, "", err
				}

				for _, v := range changed {
					_, err := lookup.Create(tmp, v)
					if err != nil {
						return nil, "", err
					}
				}

				switch o.FileType {
				case JSON:
					err = json.Unmarshal(data, tmp)
				case YAML:
					err = yaml.Unmarshal(data, tmp)
				default:
					return nil, o.File, fmt.Errorf("unknown file type: %s (%v)", o.File, o.FileType)
				}

				if err != nil {
					return nil, o.File, err
				}

				cfg = tmp
			}
		}
	}

	if o.Storage != nil {
		all, err := o.Storage.All(o.ctx)
		if err != nil {
			return nil, o.File, err
		}

		for k, v := range all {
			_, err := lookup.Set(&cfg, k, v, o.Hooks...)
			if err != nil {
				return nil, o.File, errors.Wrap("storage", k, v, err)
			}

			o.record(k, source.Source{Kind: source.Storage, Name: k})
		}
	}

	if len(o.Name) > 0 {
		_, err = env.Set(cfg, env.WithName(o.Name), env.WithStrict(o.Strict), env.WithIndex(o.Index), env.WithParserHooks(o.Hooks...),
			env.WithCallback(func(path, name string) {
				o.record(path, source.Source{Kind: source.Env, Name: name})
			}))
		if err != nil {
			return nil, o.File, err
		}
	}

	if o.Flags != nil {
		err = flags.SetFlags(cfg, o.Flags, flags.WithParserHooks(o.Hooks...),
			flags.WithCallback(func(path, flag string) {
				o.record(path, source.Source{Kind: source.Flag, Name: flag})
			}))
		if err != nil {
			return nil, o.File, err
		}
	}

	return cfg, o.File, nil
}

// record records src as the source of the setting at the field path, if
// Load records sources.
func (o *ConfigOptions) record(path string, src source.Source) {
	if o.Sources == nil {
		return
	}

	if key, ok := o.Index.SettingKey(path); ok {
		o.Sources.Set(key, src)
	}
}

// recordFile records the config file as the source of each setting it has:
// its values and empty lists. An empty mapping sets nothing below it. JSON is
// read as YAML.
func recordFile(s *source.Sources, file string, data []byte) error {
	var doc yaml.Node
	if err := yaml.Unmarshal(data, &doc); err != nil {
		return err
	}

	src := source.Source{Kind: source.File, Name: file}

	var walk func(n *yaml.Node, key string)
	walk = func(n *yaml.Node, key string) {
		switch {
		case n.Kind == yaml.DocumentNode && len(n.Content) > 0:
			walk(n.Content[0], key)
		case n.Kind == yaml.AliasNode && n.Alias != nil:
			walk(n.Alias, key)
		case n.Kind == yaml.MappingNode && len(n.Content) > 0:
			for i := 0; i+1 < len(n.Content); i += 2 {
				walk(n.Content[i+1], strings.TrimPrefix(key+"."+n.Content[i].Value, "."))
			}
		case n.Kind == yaml.SequenceNode && len(n.Content) > 0:
			for i, item := range n.Content {
				walk(item, fmt.Sprintf("%s[%d]", key, i))
			}
		case n.Kind == yaml.MappingNode:
			// {}: the settings below it aren't the file's
		case key != "":
			s.Set(key, src)
		}
	}

	walk(&doc, "")

	return nil
}

// checkKnownFields fails on keys in data that don't match a field of T, and on
// YAML documents after the first one, which Load doesn't read. It decodes into
// a throwaway value, so data must already have been unmarshalled successfully:
// the JSON decoder doesn't check what follows the first value.
func checkKnownFields[T any](data []byte, fileType FileType) error {
	tmp := new(T)
	if err := defaults.Set(tmp); err != nil {
		return err
	}

	var err error

	switch fileType {
	case JSON:
		d := json.NewDecoder(bytes.NewReader(data))
		d.DisallowUnknownFields()
		err = d.Decode(tmp)
	case YAML:
		d := yaml.NewDecoder(bytes.NewReader(data))
		d.KnownFields(true)
		if err = d.Decode(tmp); err == nil {
			err = checkNoMoreDocuments(d)
		}
	}

	// an empty YAML file has no keys
	if std_errors.Is(err, io.EOF) {
		return nil
	}

	return err
}

// checkNoMoreDocuments fails if a document with content is left in d. Empty
// ones, such as after a trailing "---", are accepted.
func checkNoMoreDocuments(d *yaml.Decoder) error {
	for {
		var doc any
		if err := d.Decode(&doc); err != nil {
			return err
		}

		if doc != nil {
			return std_errors.New("only one YAML document is allowed")
		}
	}
}

// resolveConfigFile sets o.File and o.FileType. searched is true if the file
// was found by searching a directory; it is then read without following
// symlinks out of that directory.
func resolveConfigFile(o *ConfigOptions) (searched bool, err error) {
	if o.File != "" {
		if hasParentRef(o.File) {
			return false, fmt.Errorf("path traversal attempt: '%s'", o.File)
		}

		o.FileType = GetFileType(o.File, extensions...)

		return false, nil
	}

	f, ft, searched, err := findConfigFile(o)
	if err != nil {
		return false, err
	}

	o.File = f
	o.FileType = ft

	return searched, nil
}

// findConfigFile returns the config file from $CONFIG or the first matching
// file in the search directories, and whether it was found by searching.
func findConfigFile(o *ConfigOptions) (string, FileType, bool, error) {
	if len(o.Extensions) == 0 {
		o.Extensions = extensions
	}

	if o.Name == "" {
		o.Name = "config"
	}

	tmp := os.Getenv("CONFIG")
	if tmp != "" {
		if hasParentRef(tmp) {
			return "", UnknownFileType, false, fmt.Errorf("path traversal attempt: '%s'", tmp)
		}
		fp := filepath.Clean(tmp)

		name, err := filepath.Abs(fp)
		if err != nil {
			return "", UnknownFileType, false, fmt.Errorf("invalid path '%s': %w", fp, err)
		}

		ft := GetFileType(name, o.Extensions...)
		if ft == UnknownFileType {
			return "", UnknownFileType, false, fmt.Errorf("unknown file type: %s", name)
		}

		return name, ft, false, nil
	}

	paths, skipped, err := searchPaths(o)
	if err != nil {
		return "", UnknownFileType, false, err
	}

	usable := false

	for _, fp := range paths {
		entries, err := os.ReadDir(fp)
		if err != nil {
			skipped = append(skipped, err)
			continue
		}

		usable = true

		for _, e := range entries {
			filename := e.Name()

			if e.IsDir() || len(filename) < 4 || filename[0] == '.' {
				continue
			}

			ext := filepath.Ext(filename)
			if ext == "" {
				continue
			}

			base := strings.TrimSuffix(filename, ext)
			if base != o.Name {
				continue
			}

			ft := GetFileType(filename, o.Extensions...)
			if ft == UnknownFileType {
				continue
			}

			return filepath.Join(fp, filename), ft, true, nil
		}
	}

	if o.SkipPathErrors && !usable {
		return "", UnknownFileType, false, noUsablePath(skipped)
	}

	return "", UnknownFileType, false, nil
}

func noUsablePath(errs []error) error {
	return fmt.Errorf("no usable config search path: %w", std_errors.Join(errs...))
}

// searchPaths returns the absolute directories searched for a config file.
// With SkipPathErrors, the errors of the directories left out are returned in
// skipped, and err is only set if none is left.
func searchPaths(o *ConfigOptions) (paths []string, skipped []error, err error) {
	// skip records the error of a directory and returns nil, or returns the
	// error if it has to be reported.
	skip := func(err error) error {
		if !o.SkipPathErrors {
			return err
		}

		skipped = append(skipped, err)

		return nil
	}

	dirs := slices.Clone(o.Paths)

	// The working directory is opt-in: a config file in an untrusted directory
	// would otherwise silently change the settings of every tool run there.
	if o.WorkingDir {
		cwd, err := os.Getwd()
		if err == nil {
			dirs = append(dirs, cwd)
		} else if err = skip(fmt.Errorf("get current index failed: %v", err)); err != nil {
			return nil, nil, err
		}
	}

	// Find home index.
	home, err := os.UserHomeDir()
	if err == nil {
		dirs = append(dirs, home)
	} else if err = skip(fmt.Errorf("get homedir failed: %v", err)); err != nil {
		return nil, nil, err
	}

	for _, dir := range dirs {
		fp, err := filepath.Abs(dir) // also cleans the path
		if err == nil {
			paths = append(paths, fp)
		} else if err = skip(fmt.Errorf("invalid path '%s': %w", dir, err)); err != nil {
			return nil, nil, err
		}
	}

	if o.SkipPathErrors && len(paths) == 0 {
		return nil, nil, noUsablePath(skipped)
	}

	return paths, skipped, nil
}

// hasParentRef reports whether path contains a ".." element.
func hasParentRef(path string) bool {
	return slices.Contains(strings.Split(filepath.ToSlash(path), "/"), "..")
}

// readConfigFile reads a config file. A file found in a search directory is
// opened in that directory as root, so a symlink can't point outside of it.
// The file must be a regular file and, unless worldWritable is set, must not
// be writable by others.
func readConfigFile(name string, rooted bool, worldWritable bool) ([]byte, error) {
	var (
		stat = os.Stat
		open = os.Open
	)

	if rooted {
		root, err := os.OpenRoot(filepath.Dir(name))
		if err != nil {
			return nil, err
		}

		defer func() { _ = root.Close() }()

		base := filepath.Base(name)
		stat = func(string) (os.FileInfo, error) { return root.Stat(base) }
		open = func(string) (*os.File, error) { return root.Open(base) }
	}

	// Check before opening: opening e.g. a FIFO would block.
	fi, err := stat(name)
	if err != nil {
		return nil, err
	}

	if err := checkConfigFile(name, fi, worldWritable); err != nil {
		return nil, err
	}

	f, err := open(name)
	if err != nil {
		return nil, err
	}

	defer func() { _ = f.Close() }()

	// The file may have been replaced since the check.
	ofi, err := f.Stat()
	if err != nil {
		return nil, err
	}

	if !os.SameFile(fi, ofi) {
		return nil, fmt.Errorf("config file %s changed while opening it", name)
	}

	if err := checkConfigFile(name, ofi, worldWritable); err != nil {
		return nil, err
	}

	return io.ReadAll(f)
}

func checkConfigFile(name string, fi os.FileInfo, worldWritable bool) error {
	if !fi.Mode().IsRegular() {
		return fmt.Errorf("config file %s is not a regular file", name)
	}

	if !worldWritable && runtime.GOOS != "windows" && fi.Mode().Perm()&0o002 != 0 {
		return fmt.Errorf("config file %s is writable by others (%v)", name, fi.Mode().Perm())
	}

	return nil
}

func GetFileType(name string, ext ...Extension) FileType {
	if len(ext) == 0 {
		ext = extensions
	}

	for _, v := range ext {
		if strings.HasSuffix(name, v.Name) {
			return v.FileType
		}
	}

	return UnknownFileType
}
