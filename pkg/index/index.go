// Copyright 2026 Zauberhaus
// Licensed to Zauberhaus under one or more agreements.
// Zauberhaus licenses this file to you under the Apache 2.0 License.
// See the LICENSE file in the project root for more information.

package index

import (
	"encoding"
	"fmt"
	"maps"
	"reflect"
	"regexp"
	"slices"
	"sort"
	"strings"

	"github.com/gobeam/stringy"
	"go.yaml.in/yaml/v3"
)

var (
	braces = regexp.MustCompile(`\[([^\]]*)\]`)
	tm     = reflect.TypeFor[encoding.TextUnmarshaler]()
)

type Item struct {
	Path string
	// Setting is the key of the value in a config file, by the yaml tags,
	// e.g. "server.api-url" or "server.settings[].name"; empty if a field on
	// the way has the yaml tag "-".
	Setting  string
	Type     reflect.Type
	Optional bool
	Flag     string
	// Readonly is true if the field, or one it is below, has the tag
	// readonly:"true".
	Readonly bool
	// NoEnv is true for a list or map with the tag env:"-", and the items
	// below it: no environment variable sets them, while flags and files
	// do. Their keys in the index start with NoEnvKey, which no variable
	// name has.
	NoEnv bool
}

// NoEnvKey starts the keys of the items no environment variable sets
// (Item.NoEnv).
const NoEnvKey = "-"

type Index map[string]Item

func New[T any](d map[string]string) (Index, error) {
	v := reflect.TypeFor[T]()

	for v.Kind() == reflect.Pointer {
		v = v.Elem()
	}

	if v.Kind() != reflect.Struct {
		return nil, nil
	}

	m, err := collect(v, nil, nil, nil, false, d)
	if err != nil {
		return m, err
	}

	flags := map[string]string{}
	for _, item := range m {
		if item.Flag == "" || item.Flag == "-" {
			continue
		}

		if p, ok := flags[item.Flag]; ok && p != item.Path {
			return nil, fmt.Errorf("flag %q is used by %s and %s", item.Flag, min(p, item.Path), max(p, item.Path))
		}

		flags[item.Flag] = item.Path
	}

	return m, nil
}

func (v Index) String() string {
	var items []any

	keys := slices.Collect(maps.Keys(v))
	sort.Strings(keys)

	for _, k := range keys {
		v := v[k]
		items = append(items, map[string]any{k: map[string]any{v.Path: fmt.Sprintf("%v", v.Type)}})
	}

	data, err := yaml.Marshal(items)
	if err != nil {
		return err.Error()
	}

	return string(data)
}

// Split splits a variable name, without the prefix, into its key in the index
// and the indices in its brackets: "A[1]_B[x]" is "A[]_B[]" and [1 x].
func Split(name string) (string, []string) {
	var params []string

	for _, m := range braces.FindAllStringSubmatch(name, -1) {
		params = append(params, m[1])
	}

	return braces.ReplaceAllString(name, "[]"), params
}

// Find returns the field path of name, e.g. "MEMBERS[P1]_ADDRESS" is
// "members[p1].addr". Map keys are lower-cased: lookup matches them
// case-sensitively and config files have them in lower case.
func (v Index) Find(name string) (string, bool) {
	name, params := Split(name)

	if r, ok := v[name]; ok && !r.NoEnv {
		for _, p := range params {
			r.Path = strings.Replace(r.Path, "[]", "["+strings.ToLower(p)+"]", 1)
		}

		return r.Path, true
	}

	return "", false
}

// SettingKey is the key in a config file of the setting at the field path
// (as Find gives it), e.g. "members[P1].addr" is "members.p1.addr" and
// "sinks[0].type" "sinks[0].type": a map key in lower case, as lookup sets
// it. It is false if the path isn't in the index or the field isn't read
// from a file.
func (v Index) SettingKey(path string) (string, bool) {
	path = strings.ToLower(path)
	generic, params := Split(path)

	var item *Item
	containers := map[string]reflect.Kind{}

	for _, it := range v {
		if it.Path == generic {
			item = &it
		}

		t := it.Type
		for t != nil && t.Kind() == reflect.Pointer {
			t = t.Elem()
		}

		if t != nil {
			containers[it.Path] = t.Kind()
		}
	}

	if item == nil || item.Setting == "" {
		return "", false
	}

	var b strings.Builder

	setting := item.Setting
	pathPos := 0

	for _, p := range params {
		i := strings.Index(setting, "[]")
		j := strings.Index(generic[pathPos:], "[]")

		if i < 0 || j < 0 {
			return "", false
		}

		b.WriteString(setting[:i])

		if containers[generic[:pathPos+j]] == reflect.Map {
			b.WriteString("." + p)
		} else {
			b.WriteString("[" + p + "]")
		}

		setting = setting[i+2:]
		pathPos += j + 2
	}

	b.WriteString(setting)

	return b.String(), true
}

func (v Index) Exists(name string) bool {
	name = braces.ReplaceAllString(name, "[]")

	_, ok := v[name]

	return ok
}

func (v Index) PathExists(name string) bool {
	name = braces.ReplaceAllString(name, "[]")

	for _, v := range v {
		if name == v.Path {
			return true
		}
	}

	return false
}

func (d Index) Keys() []string {
	keys := slices.Collect(maps.Keys(d))
	sort.Strings(keys)
	return keys
}

func (d Index) Items() []Item {
	items := slices.Collect(maps.Values(d))

	sort.Slice(items, func(i int, j int) bool {
		v1 := items[i]
		v2 := items[j]

		return strings.Compare(v1.Path, v2.Path) < 0
	})

	return items
}

func collect(v reflect.Type, tag []string, path []string, setting []string, skip bool, d map[string]string) (map[string]Item, error) {
	m := map[string]Item{}
	isPtr := false

	for v.Kind() == reflect.Pointer {
		isPtr = true
		v = v.Elem()
	}

	switch v.Kind() {
	case reflect.Array, reflect.Slice, reflect.Map:
		e := v.Elem()
		ma := false

		if e.Kind() == reflect.Pointer {
			ma = e.Implements(tm)
			e = e.Elem()
		} else {
			v := reflect.New(e)
			ma = v.Type().Implements(tm)
		}

		if !skip {
			m[strings.Join(tag, "_")] = Item{
				Path:     strings.Join(path, "."),
				Setting:  settingOf(setting),
				Type:     v,
				Optional: isPtr,
			}

			tag[len(tag)-1] += "[]"
			path[len(path)-1] += "[]"
			setting[len(setting)-1] += "[]"

			if ma {
				m[strings.Join(tag, "_")] = Item{
					Path:     strings.Join(path, "."),
					Setting:  settingOf(setting),
					Type:     e,
					Optional: isPtr,
				}
			} else {
				tmp, err := collect(e, tag, path, setting, false, d)
				if err != nil {
					return tmp, err
				}

				maps.Insert(m, maps.All(tmp))
			}
		} else if !ma {
			tmp, err := collect(e, tag, path, setting, skip, d)
			if err != nil {
				return tmp, err
			}

			if len(tmp) > 0 {
				return nil, fmt.Errorf("can't skip slice, array or map: %v", strings.Join(path, "."))
			}

			return m, nil
		}

	case reflect.Struct:
		if !skip && len(path) > 0 {
			m[strings.Join(tag, "_")] = Item{
				Path:     strings.Join(path, "."),
				Setting:  settingOf(setting),
				Type:     v,
				Optional: isPtr,
			}
		}

		for i := range v.NumField() {
			field := v.Field(i)

			if field.IsExported() {
				env := field.Tag.Get("env")
				key := yamlKey(field)

				if env == "--" {
					continue
				} else if env == "-" && isContainer(field.Type) {
					// a list or map can't give its items to its parent, as
					// a struct does: no variable sets them
					tag := append(tag, SnakeCase(field.Name))
					path := append(path, strings.ToLower(field.Name))
					setting := append(setting, key)
					fieldPath := strings.Join(path, ".")

					tmp, err := collect(field.Type, tag, path, setting, false, d)
					if err != nil {
						return tmp, err
					}

					markReadonly(tmp, field)

					noEnv := make(map[string]Item, len(tmp))
					for k, item := range tmp {
						item.NoEnv = true
						if flag := field.Tag.Get("flag"); flag != "" && item.Path == fieldPath {
							item.Flag = flag
						}
						noEnv[NoEnvKey+k] = item
					}

					if err := insert(m, noEnv); err != nil {
						return nil, err
					}
				} else if env == "-" {

					path := append(path, strings.ToLower(field.Name))
					setting := append(setting, key)
					tmp, err := collect(field.Type, tag, path, setting, true, d)
					if err != nil {
						return tmp, err
					}

					markReadonly(tmp, field)

					if err := insert(m, tmp); err != nil {
						return nil, err
					}
				} else {
					if len(env) == 0 {
						env = field.Name

						for k, v := range d {
							env = strings.ReplaceAll(env, k, v)
						}
					}

					tag := append(tag, SnakeCase(env))
					path := append(path, strings.ToLower(field.Name))
					setting := append(setting, key)
					fieldPath := strings.Join(path, ".") // collect appends [] to path for slices

					tmp, err := collect(field.Type, tag, path, setting, false, d)
					if err != nil {
						return tmp, err
					}

					markReadonly(tmp, field)

					if flag := field.Tag.Get("flag"); flag != "" {
						for k, item := range tmp {
							if item.Path == fieldPath {
								item.Flag = flag
								tmp[k] = item
							}
						}
					}

					if err := insert(m, tmp); err != nil {
						return nil, err
					}
				}

			}
		}
	default:
		if !skip {
			m[strings.Join(tag, "_")] = Item{
				Path:     strings.Join(path, "."),
				Setting:  settingOf(setting),
				Type:     v,
				Optional: isPtr,
			}
		}
	}

	return m, nil
}

// isContainer says whether t is a list, an array or a map, through
// pointers.
func isContainer(t reflect.Type) bool {
	for t.Kind() == reflect.Pointer {
		t = t.Elem()
	}

	switch t.Kind() {
	case reflect.Array, reflect.Slice, reflect.Map:
		return true
	default:
		return false
	}
}

// markReadonly marks the items of field, and those below it, as read-only if
// field has the tag readonly:"true".
func markReadonly(items map[string]Item, field reflect.StructField) {
	if !IsReadonlyField(field) {
		return
	}

	for k, item := range items {
		item.Readonly = true
		items[k] = item
	}
}

// yamlKey is the key of the field in a config file: its yaml name, the
// field name in lower case without one, "" if it's inlined and "-" if it's
// skipped.
func yamlKey(field reflect.StructField) string {
	name, opts, _ := strings.Cut(field.Tag.Get("yaml"), ",")
	if name == "" {
		if slices.Contains(strings.Split(opts, ","), "inline") {
			return ""
		}

		return strings.ToLower(field.Name)
	}

	return name
}

// settingOf joins the yaml keys of a path, "" if one of them is skipped.
func settingOf(keys []string) string {
	var parts []string

	for _, k := range keys {
		switch strings.TrimSuffix(k, "[]") {
		case "-":
			return ""
		case "":
			// inlined: the field's settings are its parent's
			if k != "" && len(parts) > 0 {
				parts[len(parts)-1] += k
			} else if k != "" {
				parts = append(parts, k)
			}
		default:
			parts = append(parts, k)
		}
	}

	return strings.Join(parts, ".")
}

// insert adds the items of src to dst. Two fields with the same environment
// variable name are an error, otherwise one of them couldn't be set.
func insert(dst map[string]Item, src map[string]Item) error {
	for _, k := range slices.Sorted(maps.Keys(src)) {
		item := src[k]

		if p, ok := dst[k]; ok && p.Path != item.Path {
			return fmt.Errorf("environment variable %q is used by %s and %s",
				k,
				min(p.Path, item.Path),
				max(p.Path, item.Path),
			)
		}

		dst[k] = item
	}

	return nil
}

func SnakeCase(s string) string {
	if strings.ToUpper(s) == s || strings.ToLower(s) == s {
		return s
	}

	return stringy.New(s).SnakeCase("?", "").ToUpper()
}
