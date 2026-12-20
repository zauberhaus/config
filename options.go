// Copyright 2026 Zauberhaus
// Licensed to Zauberhaus under one or more agreements.
// Zauberhaus licenses this file to you under the Apache 2.0 License.
// See the LICENSE file in the project root for more information.

package config

import (
	"context"

	"github.com/zauberhaus/config/pkg/defaults"
	"github.com/zauberhaus/config/pkg/flags"
	"github.com/zauberhaus/config/pkg/index"
	"github.com/zauberhaus/config/pkg/source"
	"github.com/zauberhaus/config/pkg/types"
	"github.com/zauberhaus/lookup"
)

type ConfigOptions struct {
	File       string
	FileType   types.FileType
	Storage    types.Storage
	Name       string
	Paths      []string
	Strict     bool
	StrictFile bool
	OmitEmpty  bool
	// OptionalFile: see the option OptionalFile.
	OptionalFile bool
	Index        index.Index
	Flags        *flags.Flags
	Extensions   []types.Extension
	Replacer     map[string]string
	Hooks        []lookup.ParserHook
	Sources      *source.Sources
	Defaults     defaults.Setter
	Finalizer    defaults.Setter

	WorkingDir     bool
	WorldWritable  bool
	SkipPathErrors bool

	ctx context.Context
}

type Option interface {
	Set(*ConfigOptions)
}

type optionFunc func(o *ConfigOptions)

func (f optionFunc) Set(o *ConfigOptions) {
	f(o)
}

func GetConfigOptions(options ...Option) *ConfigOptions {
	o := &ConfigOptions{}

	err := defaults.Set(o)
	if err != nil {
		panic(err)
	}

	for _, opt := range options {
		opt.Set(o)
	}

	return o
}

// WithParserHooks parses the values of the storage, the environment and the
// flags into types the parser doesn't know, such as an interface type. It
// adds to the hooks of an earlier WithParserHooks.
func WithParserHooks(hooks ...lookup.ParserHook) Option {
	return optionFunc(func(o *ConfigOptions) {
		o.Hooks = append(o.Hooks, hooks...)
	})
}

// WithFile sets the config file to load and disables the search for one,
// including the --config flag and the <NAME>_CONFIG variable. The type is
// taken from the extension (.json, .yaml or .yml) and a path with a ".."
// element is rejected.
func WithFile(val string) Option {
	return optionFunc(func(o *ConfigOptions) {
		o.File = val
	})
}

// WithStorage merges all values from val after the config file and before
// environment variables. Load calls only val.All(); keys are lower-case,
// dot-separated field paths such as "sub.name".
func WithStorage(val types.Storage) Option {
	return optionFunc(func(o *ConfigOptions) {
		o.Storage = val
	})
}

// WithPaths sets the directories searched for a config file before the app
// folder in the user config directory, the working directory (see
// WithWorkingDir) and the home directory. It replaces the paths of an earlier
// WithPaths.
func WithPaths(val ...string) Option {
	return optionFunc(func(o *ConfigOptions) {
		o.Paths = val
	})
}

// WithName sets the base name of the config file (default "config") and the
// prefix of environment variables, e.g. "my-app" reads MY_APP_HOST.
// Environment variables are only read when a name is set.
func WithName(val string) Option {
	return optionFunc(func(o *ConfigOptions) {
		o.Name = val
	})
}

// WithIndex sets the index that maps environment variable names to field
// paths. Without it, the index is built from the config struct, so this is
// only needed for custom mappings.
func WithIndex(val index.Index) Option {
	return optionFunc(func(o *ConfigOptions) {
		o.Index = val
	})
}

// WithReplacer replaces parts of field names when the environment variable
// names are built, e.g. {"Sub": "Section"} maps Sub.Name to SECTION_NAME.
// It has no effect together with WithIndex.
func WithReplacer(m map[string]string) Option {
	return optionFunc(func(o *ConfigOptions) {
		o.Replacer = m
	})
}

// WithFlags applies the bound command-line flags that were set by the user.
// They are applied last, so they override all other sources.
func WithFlags(val *flags.Flags) Option {
	return optionFunc(func(o *ConfigOptions) {
		o.Flags = val
	})
}

// WithExtension restricts the config file search, including the --config flag
// and the <NAME>_CONFIG variable, to a single extension and file type. It
// replaces any earlier extension options but doesn't affect a file given with
// WithFile.
func WithExtension(ext string, fileType types.FileType) Option {
	return optionFunc(func(o *ConfigOptions) {
		o.Extensions = []types.Extension{
			{
				Name:     ext,
				FileType: fileType,
			},
		}
	})
}

// WithExtensions sets the extensions and file types accepted by the config
// file search, including the --config flag and the <NAME>_CONFIG variable. It
// replaces any earlier extension options but doesn't affect a file given with
// WithFile.
func WithExtensions(val []types.Extension) Option {
	return optionFunc(func(o *ConfigOptions) {
		o.Extensions = val
	})
}

// WithWorkingDir adds the working directory to the config file search,
// between the app folder in the user config directory and the home
// directory. It is off by default, because a file in an untrusted directory
// would change the settings.
func WithWorkingDir(val bool) Option {
	return optionFunc(func(o *ConfigOptions) {
		o.WorkingDir = val
	})
}

// WithWorldWritable allows config files that are writable by others. They
// are rejected by default, because anybody could change them. It has no
// effect on Windows.
func WithWorldWritable(val bool) Option {
	return optionFunc(func(o *ConfigOptions) {
		o.WorldWritable = val
	})
}

// WithContext sets the context Load passes to the storage of WithStorage.
// Without it, or with nil, Load uses context.Background().
func WithContext(val context.Context) Option {
	return optionFunc(func(o *ConfigOptions) {
		o.ctx = val
	})
}

// Strict makes Load fail on environment variables with the name prefix (see
// WithName) that don't match a field, instead of ignoring them.
var Strict Option = optionFunc(func(o *ConfigOptions) {
	o.Strict = true
})

// StrictFile makes Load fail on keys in the config file that don't match a
// field, instead of ignoring them. It also fails on YAML files with more than
// one document, of which only the first is read. JSON files are matched by the
// json tags and YAML files by the yaml tags. Types with their own
// UnmarshalJSON or UnmarshalYAML method have to check their keys themselves.
// It doesn't affect environment variables (see Strict).
var StrictFile Option = optionFunc(func(o *ConfigOptions) {
	o.StrictFile = true
})

// OmitEmpty makes Set of the file storage leave an empty value out of the
// file if its default is empty too. An empty value over a non-empty default
// is written; Delete resets a setting to its default.
var OmitEmpty Option = optionFunc(func(o *ConfigOptions) {
	o.OmitEmpty = true
})

// OptionalFile lets the file given with WithFile be missing: Load then
// gives the config without it (the defaults and the other sources), and
// the first Set of the file storage creates it, with its directory (mode
// 0700). Such a file is a config to be, as an app's own settings file before
// the first change.
var OptionalFile Option = optionFunc(func(o *ConfigOptions) {
	o.OptionalFile = true
})

// SkipPathErrors skips search directories that can't be determined, such as
// the home directory and the app folder if $HOME isn't set, instead of failing.
// Load then only fails if none of the directories can be read. Without it,
// directories that can't be read are ignored too, even if that is all of
// them. It doesn't affect a file given with WithFile, --config or
// <NAME>_CONFIG, nor the checks on a file that is found.
var SkipPathErrors Option = optionFunc(func(o *ConfigOptions) {
	o.SkipPathErrors = true
})

// WithSources makes Load record in s where each setting comes from: the
// config file (each key it has), the storage, an environment variable or a
// flag, the last one applied for a setting winning. A setting none of them
// sets has its default. Pass s to view.WithSources to show it.
func WithSources(s *source.Sources) Option {
	return optionFunc(func(o *ConfigOptions) {
		o.Sources = s
	})
}

// WithDefaults sets defaults that a default tag can't express: s gets the
// pointer to the config after its default tags are applied, before the config
// file, storages, environment variables and flags. Load can call s more than
// once, each time on a new config, so it must not have side effects.
func WithDefaults(s defaults.Setter) Option {
	return optionFunc(func(o *ConfigOptions) {
		o.Defaults = s
	})
}

// WithFinalizer sets s to run once on the loaded config, after the config
// file, storages, environment variables and flags are applied: to derive
// settings from the final values or to validate them. An error s returns is
// returned by Load.
func WithFinalizer(s defaults.Setter) Option {
	return optionFunc(func(o *ConfigOptions) {
		o.Finalizer = s
	})
}

func WithOptions(s *ConfigOptions) Option {
	return optionFunc(func(o *ConfigOptions) {
		if s == nil {
			return
		}

		*o = *s
	})
}
