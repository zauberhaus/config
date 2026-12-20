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
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"slices"
	"strings"

	"github.com/zauberhaus/config/pkg/defaults"
	"github.com/zauberhaus/config/pkg/env"
	"github.com/zauberhaus/config/pkg/errors"
	"github.com/zauberhaus/config/pkg/flags"
	"github.com/zauberhaus/config/pkg/index"
	"github.com/zauberhaus/config/pkg/source"
	"github.com/zauberhaus/config/pkg/types"
	"github.com/zauberhaus/lookup"
	"go.yaml.in/yaml/v3"
)

// DefaultConfigFile returns the config file Load would read with the same
// options, without reading it: the WithFile path, else the --config flag, else
// the <NAME>_CONFIG variable, else the first match in the search directories.
// It returns "" if the search finds nothing. A file named by WithFile,
// --config or <NAME>_CONFIG is returned even if it doesn't exist.
func DefaultConfigFile(options ...Option) (string, error) {
	o := &ConfigOptions{}
	for _, opt := range options {
		opt.Set(o)
	}

	if _, err := o.resolveConfigFile(); err != nil {
		return "", err
	}

	return o.File, nil
}

// ConfigPaths returns the directories Load searches for a config file with the
// same options, as absolute paths in search order: the WithPaths directories,
// the app folder in the user config directory (os.UserConfigDir, joined
// with the WithName name; none without a name), the working directory with
// WithWorkingDir, and the home directory. They are listed whether they exist
// or not. Load doesn't search them if the file is given with WithFile,
// --config or <NAME>_CONFIG (see DefaultConfigFile).
func ConfigPaths(options *ConfigOptions) ([]string, error) {
	if options == nil {
		options = GetConfigOptions()
	}

	paths, _, err := options.searchPaths()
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

	searched, err := o.resolveConfigFile()
	if err != nil {
		return nil, "", err
	}

	np := *new(T)
	cfg := &np

	err = defaults.Set(cfg, o.Defaults)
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

	// an optional file that is missing is skipped
	if len(o.File) > 0 && (!o.OptionalFile || !missing(o.File)) {
		data, err := readConfigFile(o.File, searched, o.WorldWritable)
		if err != nil {
			return nil, o.File, err
		}

		switch o.FileType {
		case types.JSON:
			err = json.Unmarshal(data, cfg)
		case types.YAML:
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
			if err := recordFile(o.Sources, reflect.TypeFor[T](), o.File, data); err != nil {
				return nil, o.File, err
			}
		}

		var changed []string

		// set default values for struct pointer if set by config file
		if len(optional) > 0 {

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
				tmp, err := newConfig[T](o.Defaults, changed...)
				if err != nil {
					return nil, "", err
				}

				switch o.FileType {
				case types.JSON:
					err = json.Unmarshal(data, tmp)
				case types.YAML:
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

		// fields with the tag storage:"-" keep their defaults
		ref, err := newConfig[T](o.Defaults, changed...)
		if err != nil {
			return nil, "", err
		}

		resetUnstored(reflect.ValueOf(cfg), reflect.ValueOf(ref))
	}

	if o.Storage != nil {
		all, err := o.Storage.All(o.ctx)
		if err != nil {
			return nil, o.File, err
		}

		// sorted: a list (tags) is set before its items (tags[0])
		for _, k := range slices.Sorted(maps.Keys(all)) {
			if index.IsUnstored(reflect.TypeFor[T](), k) {
				continue
			}

			v, err := fit(o.Index, k, all[k])
			if err == nil {
				_, err = lookup.Set(&cfg, k, v, o.Hooks...)
			}

			if err != nil {
				return nil, o.File, errors.Wrap("storage", k, all[k], err)
			}

			o.record(k, source.Source{Kind: source.Storage, Name: k})
		}
	}

	if len(o.Name) > 0 {
		// the variable of the config file doesn't set a field
		_, err = env.Set(cfg, env.WithName(o.Name), env.WithStrict(o.Strict), env.WithIndex(o.Index), env.WithParserHooks(o.Hooks...),
			env.WithIgnore(ConfigEnv(o.Name)),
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

	if o.Finalizer != nil {
		if err := o.finalize(cfg); err != nil {
			return nil, o.File, err
		}
	}

	return cfg, o.File, nil
}

// newConfig is a config with the defaults and the struct pointers at the
// paths created.
func newConfig[T any](setter defaults.Setter, created ...string) (*T, error) {
	cfg := new(T)

	if err := defaults.Set(cfg, setter); err != nil {
		return nil, err
	}

	for _, v := range created {
		if _, err := lookup.Create(cfg, v); err != nil {
			return nil, err
		}
	}

	return cfg, nil
}

// fit converts a list or mapping of a storage, as a file decodes it ([]any,
// map[string]any), to the type of the field at path, through YAML, as a
// config file would set it: a pointer to it if the field, or the item of a
// list or map, is one. Other values, and those of paths the index doesn't
// have, are returned as they are: lookup sets them. The error doesn't show
// the value, which can be a secret.
func fit(idx index.Index, path string, v any) (any, error) {
	switch v.(type) {
	case []any, map[string]any:
	default:
		return v, nil
	}

	key, _ := index.Split(strings.ToLower(path))

	var (
		item  index.Item
		found bool
	)

	ptr := false

	for _, it := range idx {
		if it.Path == key && it.Type != nil {
			item, found = it, true
			ptr = it.Optional
		}
	}

	if !found {
		return v, nil
	}

	// an item: a pointer if the list or map holds pointers
	if parent, ok := strings.CutSuffix(key, "[]"); ok {
		ptr = false

		for _, it := range idx {
			if it.Path == parent && it.Type != nil {
				t := it.Type
				for t.Kind() == reflect.Pointer {
					t = t.Elem()
				}

				switch t.Kind() {
				case reflect.Slice, reflect.Array, reflect.Map:
					ptr = t.Elem().Kind() == reflect.Pointer
				}
			}
		}
	}

	p := reflect.New(item.Type)

	data, err := yaml.Marshal(v)
	if err == nil {
		err = yaml.Unmarshal(data, p.Interface())
	}

	if err != nil {
		return nil, fmt.Errorf("storage %s: can't set a %T to a %v", path, v, item.Type)
	}

	if ptr {
		return p.Interface(), nil
	}

	return p.Elem().Interface(), nil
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

// finalize applies the finalizer to cfg and, if Load records sources, records
// it as the source of the settings it changed.
func (o *ConfigOptions) finalize(cfg any) error {
	if o.Sources == nil {
		return o.Finalizer(cfg)
	}

	var before yaml.Node
	if err := before.Encode(cfg); err != nil {
		return err
	}

	if err := o.Finalizer(cfg); err != nil {
		return err
	}

	var after yaml.Node
	if err := after.Encode(cfg); err != nil {
		return err
	}

	recordChanges(o.Sources, source.Source{Kind: source.Finalizer}, &before, &after, "")

	return nil
}

// recordChanges records src as the source of the settings below key that
// differ between the YAML nodes a, before, and b, after: the values, and
// empty mappings and lists, that changed or are new. A list whose length
// changed is recorded as a whole. Settings that are gone aren't recorded.
func recordChanges(s *source.Sources, src source.Source, a, b *yaml.Node, key string) {
	switch {
	case b.Kind == yaml.MappingNode && len(b.Content) > 0:
		for i := 0; i+1 < len(b.Content); i += 2 {
			recordChanges(s, src, child(a, b.Content[i].Value), b.Content[i+1],
				strings.TrimPrefix(key+"."+b.Content[i].Value, "."))
		}
	case b.Kind == yaml.SequenceNode && len(b.Content) > 0 &&
		a != nil && a.Kind == yaml.SequenceNode && len(a.Content) == len(b.Content):
		for i := range b.Content {
			recordChanges(s, src, a.Content[i], b.Content[i], fmt.Sprintf("%s[%d]", key, i))
		}
	case key == "":
	case a == nil || a.Kind != b.Kind || a.Tag != b.Tag || a.Value != b.Value || len(a.Content) != len(b.Content):
		s.Set(key, src)
	}
}

// child is the value of key in the mapping n; nil if n isn't a mapping or
// hasn't key.
func child(n *yaml.Node, key string) *yaml.Node {
	if n == nil || n.Kind != yaml.MappingNode {
		return nil
	}

	for i := 0; i+1 < len(n.Content); i += 2 {
		if n.Content[i].Value == key {
			return n.Content[i+1]
		}
	}

	return nil
}

// recordFile records the config file as the source of each setting it has:
// its values and empty lists. An empty mapping sets nothing below it. JSON is
// read as YAML. Settings of fields with the tag storage:"-" aren't recorded:
// Load doesn't read them.
func recordFile(s *source.Sources, t reflect.Type, file string, data []byte) error {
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
		case key != "" && !index.IsUnstoredSetting(t, key):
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
func checkKnownFields[T any](data []byte, fileType types.FileType) error {
	tmp := new(T)
	if err := defaults.Set(tmp, nil); err != nil {
		return err
	}

	var err error

	switch fileType {
	case types.JSON:
		d := json.NewDecoder(bytes.NewReader(data))
		d.DisallowUnknownFields()
		err = d.Decode(tmp)
	case types.YAML:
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
func (o *ConfigOptions) resolveConfigFile() (searched bool, err error) {
	if o.File != "" {
		if hasParentRef(o.File) {
			return false, fmt.Errorf("path traversal attempt: '%s'", o.File)
		}

		o.FileType, err = GetFileType(o.File, o.Extensions...)
		return false, err
	}

	f, ft, searched, err := o.findConfigFile()
	if err != nil {
		return false, err
	}

	o.File = f
	o.FileType = ft

	return searched, nil
}

// ConfigEnv is the environment variable Load reads the config file from for
// the name given with WithName: <NAME>_CONFIG in SNAKE_CASE, e.g.
// MY_APP_CONFIG for "my-app", or CONFIG without a name. It doesn't set a
// field of the config.
func ConfigEnv(app string) string {
	if app == "" {
		return "CONFIG"
	}

	return index.SnakeCase(app + "_CONFIG")
}

// findConfigFile returns the config file from the --config flag, the
// <NAME>_CONFIG variable (CONFIG without a name) or the first matching file
// in the search directories, and whether it was found by searching.
func (o *ConfigOptions) findConfigFile() (string, types.FileType, bool, error) {
	if len(o.Extensions) == 0 {
		o.Extensions = types.Extensions
	}

	envVar := ConfigEnv(o.Name)

	// the base name of the file the search looks for; o.Name stays empty, so
	// Load doesn't use "config" as the prefix of the environment variables
	name := o.Name
	if name == "" {
		name = "config"
	}

	if o.Flags != nil && len(o.Flags.Flags()) > 0 {
		flag := o.Flags.Flag("config")
		if flag != nil && flag.Changed() && flag.Type() == flags.String {
			if tmp, ok := flag.Value().(string); ok && len(tmp) > 0 {
				if hasParentRef(tmp) {
					return "", types.UnknownFileType, false, fmt.Errorf("path traversal attempt: '%s'", tmp)
				}
				fp := filepath.Clean(tmp)

				name, err := filepath.Abs(fp)
				if err != nil {
					return "", types.UnknownFileType, false, fmt.Errorf("invalid path '%s': %w", fp, err)
				}

				ft, err := GetFileType(name, o.Extensions...)
				if err != nil || ft == types.UnknownFileType {
					return "", types.UnknownFileType, false, fmt.Errorf("unknown file type: %s", name)
				}

				return name, ft, false, nil
			}
		}
	}

	tmp := os.Getenv(envVar)
	if tmp != "" {
		if hasParentRef(tmp) {
			return "", types.UnknownFileType, false, fmt.Errorf("path traversal attempt: '%s'", tmp)
		}
		fp := filepath.Clean(tmp)

		name, err := filepath.Abs(fp)
		if err != nil {
			return "", types.UnknownFileType, false, fmt.Errorf("invalid path '%s': %w", fp, err)
		}

		ft, err := GetFileType(name, o.Extensions...)
		if err != nil || ft == types.UnknownFileType {
			return "", types.UnknownFileType, false, fmt.Errorf("unknown file type: %s", name)
		}

		return name, ft, false, nil
	}

	paths, skipped, err := o.searchPaths()
	if err != nil {
		return "", types.UnknownFileType, false, err
	}

	usable := false

	for _, dir := range paths {
		// a directory that can't be opened can't be searched
		f, err := os.Open(dir) // #nosec G304 -- a search directory, only opened to check it
		if err != nil {
			skipped = append(skipped, err)
			continue
		}

		_ = f.Close()

		usable = true

		// hidden files aren't config files
		if strings.HasPrefix(name, ".") {
			continue
		}

		// one lookup per extension, in their order, instead of listing the
		// directory, which may be large (the home directory)
		for _, ext := range o.Extensions {
			file := filepath.Join(dir, name+ext.Name)

			// a symlink is checked when the file is read
			if info, err := os.Lstat(file); err == nil && !info.IsDir() {
				return file, ext.FileType, true, nil
			}
		}
	}

	if o.SkipPathErrors && !usable {
		return "", types.UnknownFileType, false, noUsablePath(skipped)
	}

	return "", types.UnknownFileType, false, nil
}

func noUsablePath(errs []error) error {
	return fmt.Errorf("no usable config search path: %w", std_errors.Join(errs...))
}

// searchPaths returns the absolute directories searched for a config file.
// With SkipPathErrors, the errors of the directories left out are returned in
// skipped, and err is only set if none is left.
func (o *ConfigOptions) searchPaths() (paths []string, skipped []error, err error) {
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

	// add adds the directory a lookup found, or handles the lookup's error.
	add := func(what, dir string, err error) error {
		if err != nil {
			return skip(fmt.Errorf("get %s failed: %w", what, err))
		}

		dirs = append(dirs, dir)

		return nil
	}

	// the app's folder in the user config directory, e.g. ~/.config/my-app;
	// without a name there is no app folder
	if o.Name != "" {
		dir, err := os.UserConfigDir()
		if err := add("config dir", filepath.Join(dir, o.Name), err); err != nil {
			return nil, nil, err
		}
	}

	// The working directory is opt-in: a config file in an untrusted directory
	// would otherwise silently change the settings of every tool run there.
	if o.WorkingDir {
		cwd, err := os.Getwd()
		if err := add("working dir", cwd, err); err != nil {
			return nil, nil, err
		}
	}

	home, err := os.UserHomeDir()
	if err := add("homedir", home, err); err != nil {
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
// missing is true if file doesn't exist.
func missing(file string) bool {
	_, err := os.Stat(file)

	return std_errors.Is(err, os.ErrNotExist)
}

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

func GetFileType(name string, ext ...types.Extension) (types.FileType, error) {
	return types.GetFileType(name, ext...)
}
