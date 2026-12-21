// Copyright 2026 Zauberhaus
// Licensed to Zauberhaus under one or more agreements.
// Zauberhaus licenses this file to you under the Apache 2.0 License.
// See the LICENSE file in the project root for more information.

package env

import (
	"encoding"
	"reflect"
	"slices"
	"strings"

	"github.com/zauberhaus/config/pkg/index"
)

// EnvVar is an environment variable that sets a setting of the config.
type EnvVar struct {
	// Name is the variable, with the prefix. One with [NAME] or [N] in it
	// stands for one per key of a map or index of a list, e.g.
	// APP_MEMBERS[NAME]_ADDRESS.
	Name string
	// Setting is the setting it sets, as a config file names it, e.g.
	// members.NAME.address or sinks[N].type; empty if the field isn't read
	// from a file (yaml:"-").
	Setting string
	// Value is its value if it is set; Set says whether it is. Of a variable
	// with [NAME] or [N], the values of all the variables it stands for, one
	// per line, as KEY=value: KEY is the part in brackets as the variable
	// names it, the parts joined by "." if there is more than one.
	Value string
	Set   bool
}

// Masked is what Values shows for the value of a secret.
const Masked = "*****"

// Values are the environment variables that set the fields of T, ordered by
// the paths of the fields, with the values of those that are set. It takes
// the options of Set, so it finds the variables Set would apply, and
// WithMask to hide values. Values of secrets, such as those of
// github.com/zauberhaus/secrets, and lists and maps of them, are always
// shown as Masked. Variables that set a whole struct, or a whole list
// or map of structs, are left out: Set can't parse them.
func Values[T any](value T, options ...Option) ([]EnvVar, error) {
	o, err := newOptions[T](options)
	if err != nil {
		return nil, err
	}

	var keys []string

	for k, it := range o.Index {
		if !it.NoEnv && settable(it.Type) && !inText(o.Index, k) {
			keys = append(keys, k)
		}
	}

	slices.SortFunc(keys, func(a string, b string) int {
		return strings.Compare(o.Index[a].Path, o.Index[b].Path)
	})

	out := make([]EnvVar, len(keys))
	at := make(map[string]int, len(keys))

	for i, k := range keys {
		name, setting := placeholders(o.Index, k, o.Index[k].Setting)
		out[i] = EnvVar{Name: o.Prefix + name, Setting: setting}
		at[k] = i
	}

	for e := range environ(o.Prefix) {
		k, _ := index.Split(e.Key)

		i, ok := at[k]
		if !ok {
			continue
		}

		ev := &out[i]

		v := e.Value
		switch {
		case v != "" && isSecret(o.Index[k].Type):
			v = Masked
		case o.Mask != nil:
			v = o.Mask(ev.Setting, v)
		}

		if _, params := index.Split(e.Raw); len(params) > 0 {
			v = strings.Join(params, ".") + "=" + v
		}

		if ev.Set {
			ev.Value += "\n"
		}

		ev.Value += v
		ev.Set = true
	}

	return out, nil
}

// placeholders replaces each [] in the index key k with [NAME] for the
// items of a map or [N] for those of a list, and in its setting with .NAME
// or [N].
func placeholders(idx index.Index, k string, setting string) (string, string) {
	var name, set strings.Builder

	for pos := 0; ; {
		i := strings.Index(k[pos:], "[]")
		if i < 0 {
			name.WriteString(k[pos:])
			break
		}

		isMap := false
		if it, ok := idx[k[:pos+i]]; ok {
			isMap = deref(it.Type).Kind() == reflect.Map
		}

		name.WriteString(k[pos : pos+i])

		j := strings.Index(setting, "[]")
		if j >= 0 {
			set.WriteString(setting[:j])
			setting = setting[j+2:]
		}

		if isMap {
			name.WriteString("[NAME]")
			if j >= 0 {
				set.WriteString(".NAME")
			}
		} else {
			name.WriteString("[N]")
			if j >= 0 {
				set.WriteString("[N]")
			}
		}

		pos += i + 2
	}

	set.WriteString(setting)

	return name.String(), set.String()
}

// settable says whether Set can parse a value of type t from a variable:
// not a struct, unless it's read from text, nor a list or map of them.
func settable(t reflect.Type) bool {
	t = deref(t)

	switch t.Kind() {
	case reflect.Struct:
		return isText(t)
	case reflect.Array, reflect.Slice, reflect.Map:
		el := deref(t.Elem())
		return el.Kind() != reflect.Struct || isText(el)
	default:
		return true
	}
}

// inText says whether the index key k is of an item of a type read from
// text, such as a byte of a net.IP.
func inText(idx index.Index, k string) bool {
	for i := strings.Index(k, "[]"); i >= 0; {
		if it, ok := idx[k[:i]]; ok && isText(deref(it.Type)) {
			return true
		}

		j := strings.Index(k[i+2:], "[]")
		if j < 0 {
			break
		}

		i += j + 2
	}

	return false
}

var (
	textUnmarshaler = reflect.TypeFor[encoding.TextUnmarshaler]()
	secretMarshaler = reflect.TypeFor[interface{ MarshalSecret() ([]byte, error) }]()
)

// isSecret says whether values of t are secrets, or lists or maps of them:
// types with a MarshalSecret method, as those of
// github.com/zauberhaus/secrets have.
func isSecret(t reflect.Type) bool {
	t = deref(t)
	if t.Implements(secretMarshaler) || reflect.PointerTo(t).Implements(secretMarshaler) {
		return true
	}

	switch t.Kind() {
	case reflect.Array, reflect.Slice, reflect.Map:
		el := deref(t.Elem())
		return el.Implements(secretMarshaler) || reflect.PointerTo(el).Implements(secretMarshaler)
	default:
		return false
	}
}

// isText says whether values of t are read from text, as a struct can be.
func isText(t reflect.Type) bool {
	return t.Implements(textUnmarshaler) || reflect.PointerTo(t).Implements(textUnmarshaler)
}

func deref(t reflect.Type) reflect.Type {
	for t.Kind() == reflect.Pointer {
		t = t.Elem()
	}

	return t
}
