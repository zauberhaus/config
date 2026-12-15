// Copyright 2026 Zauberhaus
// Licensed to Zauberhaus under one or more agreements.
// Zauberhaus licenses this file to you under the Apache 2.0 License.
// See the LICENSE file in the project root for more information.

package env

import (
	"strings"

	"github.com/zauberhaus/config/pkg/index"
	"github.com/zauberhaus/lookup"
)

type EnvOptions struct {
	Prefix   string
	Strict   bool
	Index    index.Index
	Replacer map[string]string
	Hooks    []lookup.ParserHook
	Mask     func(setting, value string) string
	Callback func(path, name string)
	Ignore   []string
}

type Option interface {
	Set(*EnvOptions)
}

type optionFunc func(o *EnvOptions)

func (f optionFunc) Set(o *EnvOptions) {
	f(o)
}

// WithParserHooks parses the values into types the parser doesn't know, such
// as an interface type. It adds to the hooks of an earlier WithParserHooks
// and has no effect on List.
func WithParserHooks(hooks ...lookup.ParserHook) Option {
	return optionFunc(func(o *EnvOptions) {
		o.Hooks = append(o.Hooks, hooks...)
	})
}

// WithName sets the prefix of the environment variables. The name is
// upper-cased, "." and "-" become "_" and a "_" is appended, e.g. "my-app"
// reads MY_APP_HOST. Variables without the prefix are skipped. An empty name,
// the default, removes the prefix.
func WithName(val string) Option {
	return optionFunc(func(o *EnvOptions) {
		if len(val) != 0 {
			val = strings.ToUpper(val)
			val = strings.ReplaceAll(val, ".", "_")
			val = strings.ReplaceAll(val, "-", "_")
		}

		if len(val) > 0 {
			o.Prefix = val + "_"
		} else {
			o.Prefix = ""
		}
	})
}

// Strict makes Set fail on environment variables that don't match a field,
// instead of ignoring them. Use it with WithName: without a prefix, every
// unrelated variable such as PATH is an error. It has no effect on List.
var Strict = optionFunc(func(o *EnvOptions) {
	o.Strict = true
})

// WithStrict is like Strict, but can also switch strict mode off again.
func WithStrict(val bool) Option {
	return optionFunc(func(o *EnvOptions) {
		o.Strict = val
	})
}

// WithIndex sets the index that maps environment variable names, without the
// prefix, to field paths. Without it, the index is built from the type of the
// value, so this is only needed for custom mappings.
func WithIndex(val index.Index) Option {
	return optionFunc(func(o *EnvOptions) {
		o.Index = val
	})
}

// WithReplacer replaces parts of field names when the environment variable
// names are built, e.g. {"Sub": "Section"} maps Sub.Name to SECTION_NAME.
// It has no effect together with WithIndex.
func WithReplacer(val map[string]string) Option {
	return optionFunc(func(o *EnvOptions) {
		o.Replacer = val
	})
}

// WithMask replaces the values Values returns, e.g. to hide secrets: f gets
// the setting of the variable, as EnvVar.Setting gives it, and its value,
// and returns the value to show. It has no effect on List and Set.
func WithMask(f func(setting, value string) string) Option {
	return optionFunc(func(o *EnvOptions) {
		o.Mask = f
	})
}

// WithIgnore makes Set skip the environment variables with these full
// names, prefix included, e.g. MY_APP_CONFIG, the variable Load reads the
// config file from: they neither set a field nor fail in strict mode. It adds
// to the names of an earlier WithIgnore and has no effect on List and Values.
func WithIgnore(names ...string) Option {
	return optionFunc(func(o *EnvOptions) {
		o.Ignore = append(o.Ignore, names...)
	})
}

// WithCallback calls f for each variable Set applies, with the field path it
// sets and the variable's name, e.g. to record where the settings come from.
// It has no effect on List and Values.
func WithCallback(f func(path, name string)) Option {
	return optionFunc(func(o *EnvOptions) {
		o.Callback = f
	})
}
