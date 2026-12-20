// Copyright 2026 Zauberhaus
// Licensed to Zauberhaus under one or more agreements.
// Zauberhaus licenses this file to you under the Apache 2.0 License.
// See the LICENSE file in the project root for more information.

package storage

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync"

	"go.yaml.in/yaml/v3"

	"github.com/zauberhaus/config"
	"github.com/zauberhaus/config/pkg/defaults"
	"github.com/zauberhaus/config/pkg/index"
	"github.com/zauberhaus/config/pkg/types"
	"github.com/zauberhaus/lookup"
	"github.com/zauberhaus/lookup/pkg/values"
)

// ErrReadOnly is returned by Set and Delete if the config file isn't writable.
var ErrReadOnly = errors.New("config file is read-only")

// ErrInvalid is returned if the config fails to load with the changed file.
// The file is left unchanged.
var ErrInvalid = errors.New("config refused")

// ErrUnstored is returned for a change to a field tagged storage:"-".
var ErrUnstored = errors.New("not stored in the config file")

// FileStorage is a types.Storage of a config file. It has no Save:
// Set and Delete write each change to the file at once, Change several
// fields with one write.
type FileStorage[P ~*T, T any] interface {
	types.Storage

	// Change writes the fields of cfg to the file with one write, validated
	// together. Without fields, it writes nothing.
	Change(ctx context.Context, cfg P, fields ...string) error

	// Load loads the config again, with the file as it is now.
	Load(ctx context.Context) error

	Config() P

	ReadOnly() bool

	// Path is the config file, "" if there is none yet.
	Path() string

	// DefaultPath is the config file the first change creates when there
	// is none: the config name (config.WithName, "config") with the first
	// YAML extension (or else the first one) in the first search directory
	// that exists; "" if there is no such directory.
	DefaultPath() string
}

type fileStorage[P ~*T, T any] struct {
	// wmu serializes the changes and loads, mu guards cfg, file and
	// readOnly, which a load sets holding both
	wmu      sync.Mutex
	mu       sync.Mutex
	options  *config.ConfigOptions
	cfg      P
	file     string // "" until there is one
	readOnly bool
}

// NewFileStorage loads the config with config.Load and the options. Get and
// All return the merged config; Set and Delete edit only the changed keys in
// the file, keeping comments and formatting, and validate before replacing it.
//
// Without a file, the first Set creates one (mode 0600) in the first search
// directory, or the file given with config.OptionalFile.
func NewFileStorage[P ~*T, T any](ctx context.Context, options ...config.Option) (FileStorage[P, T], error) {
	s := &fileStorage[P, T]{options: config.GetConfigOptions(options...)}
	if err := s.Load(ctx); err != nil {
		return nil, err
	}

	return s, nil
}

// Path is the config file, "" if there is none yet.
func (s *fileStorage[P, T]) Path() string {
	s.mu.Lock()
	defer s.mu.Unlock()

	return s.file
}

// DefaultPath is the config file the first change creates when there is
// none; "" if there is nowhere to create it.
func (s *fileStorage[P, T]) DefaultPath() string {
	file, _, err := s.defaultFile()
	if err != nil {
		return ""
	}

	return file
}

// ReadOnly is true if the config file couldn't be written or created when
// the config was loaded.
func (s *fileStorage[P, T]) ReadOnly() bool {
	s.mu.Lock()
	defer s.mu.Unlock()

	return s.readOnly
}

// Config returns a copy of the config as loaded after the last change.
func (s *fileStorage[P, T]) Config() P {
	s.mu.Lock()
	defer s.mu.Unlock()

	return deepCopy(reflect.ValueOf(s.cfg)).Interface().(P)
}

// All returns the config values by path, as values.Marshal returns them.
func (s *fileStorage[P, T]) All(ctx context.Context) (map[string]any, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	return values.Marshal(s.cfg)
}

// Get returns the value at key in the config.
func (s *fileStorage[P, T]) Get(ctx context.Context, key string) (any, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	return lookup.Get(s.cfg, key)
}

// Set writes the value at key to the file and reloads the config.
// Nothing changes if it fails.
func (s *fileStorage[P, T]) Set(ctx context.Context, key string, val any) error {
	return s.change(ctx, key, val, false)
}

// Delete removes key from the file, so it gets its default again,
// and reloads the config.
func (s *fileStorage[P, T]) Delete(ctx context.Context, key string) error {
	return s.change(ctx, key, nil, true)
}

// Load loads the config again, with the file as it is now.
func (s *fileStorage[P, T]) Load(ctx context.Context) error {
	s.wmu.Lock()
	defer s.wmu.Unlock()

	return s.load(ctx)
}

// load loads the config, holding wmu.
func (s *fileStorage[P, T]) load(ctx context.Context) error {
	cfg, file, err := config.Load[P](config.WithOptions(s.options), config.WithContext(ctx))
	if err != nil {
		return err
	}

	var readOnly bool

	switch {
	case file == "":
		def, _, err := s.defaultFile()
		readOnly = err != nil || !canCreateIn(filepath.Dir(def))
	case fileMissing(file): // config.OptionalFile
		readOnly = !canCreateIn(nearestDir(filepath.Dir(file)))
	default:
		readOnly = !canWrite(file)
	}

	s.mu.Lock()
	s.cfg, s.file, s.readOnly = cfg, file, readOnly
	s.mu.Unlock()

	return nil
}

func (s *fileStorage[P, T]) change(ctx context.Context, key string, val any, remove bool) error {
	if err := ctx.Err(); err != nil {
		return err
	}

	s.wmu.Lock()
	defer s.wmu.Unlock()

	if s.readOnly {
		return s.readOnlyError()
	}

	file, ft, err := s.target()
	if err != nil {
		return err
	}

	data, err := s.edit(ctx, file, ft, remove, func(after P) error {
		_, err := lookup.Set(after, key, val)
		return err
	}, key)
	if err != nil {
		return err
	}

	return s.replace(ctx, file, data)
}

// Change writes fields of cfg to the file with one write.
func (s *fileStorage[P, T]) Change(ctx context.Context, cfg P, fields ...string) error {
	if err := ctx.Err(); err != nil {
		return err
	}

	if cfg == nil {
		return fmt.Errorf("%w: no config", ErrInvalid)
	}

	if len(fields) == 0 {
		return nil
	}

	s.wmu.Lock()
	defer s.wmu.Unlock()

	if s.readOnly {
		return s.readOnlyError()
	}

	want, err := values.Marshal(cfg)
	if err != nil {
		return err
	}

	fields = slices.Compact(slices.Sorted(slices.Values(fields)))
	src := deepCopy(reflect.ValueOf(cfg)).Interface().(P)

	file, ft, err := s.target()
	if err != nil {
		return err
	}

	data, err := s.edit(ctx, file, ft, false, func(after P) error {
		for _, f := range fields {
			var v any // nil removes a field cfg doesn't have, such as a map entry

			if hasKey(want, f) {
				if v, err = lookup.Get(src, f); err != nil {
					return err
				}
			}

			if _, err := lookup.Set(after, f, v); err != nil {
				return err
			}
		}

		return nil
	}, fields...)
	if err != nil {
		return err
	}

	return s.replace(ctx, file, data)
}

// hasKey reports whether flat has key or a key below it.
func hasKey(flat map[string]any, key string) bool {
	for k := range flat {
		if k == key || strings.HasPrefix(k, key) && (k[len(key)] == '.' || k[len(key)] == '[') {
			return true
		}
	}

	return false
}

// edit returns file with the change set makes to the config of the file,
// unvalidated. keys are the keys set changes.
func (s *fileStorage[P, T]) edit(ctx context.Context, file string, ft types.FileType, remove bool, set func(after P) error, keys ...string) ([]byte, error) {
	// the config of the file over the defaults, before and after the change
	before, err := s.fileConfig(ctx, file)
	if err != nil {
		return nil, err
	}

	after, err := s.fileConfig(ctx, file)
	if err != nil {
		return nil, err
	}

	if err := set(after); err != nil {
		return nil, err
	}

	if err := checkWritable(before, after, keys...); err != nil {
		return nil, err
	}

	beforeNode, err := toNode(before, ft)
	if err != nil {
		return nil, fmt.Errorf("encode %s: %w", file, err)
	}

	afterNode, err := toNode(after, ft)
	if err != nil {
		return nil, fmt.Errorf("encode %s: %w", file, err)
	}

	doc, err := readDoc(file)
	if err != nil {
		return nil, err
	}

	e := editor{doc: root(doc), ft: ft, omitEmpty: s.options.OmitEmpty, remove: remove}

	if e.omitEmpty {
		// an empty value is only left out if its default is empty too
		def := P(new(T))
		if err := defaults.Set(def, s.options.Defaults); err != nil {
			return nil, err
		}

		if e.defaults, err = toNode(def, ft); err != nil {
			return nil, fmt.Errorf("encode defaults: %w", err)
		}

		e.defaults = root(e.defaults)
	}

	e.edit(beforeNode, afterNode, nil, reflect.TypeFor[T](), false)

	// removed even if its value didn't change, such as an empty value
	if remove {
		for _, k := range keys {
			if path, ok := docKeys(reflect.TypeFor[T](), ft, k); ok {
				removeAt(e.doc, path)
			}
		}
	}

	data, err := writeDoc(doc, ft)
	if err != nil {
		return nil, fmt.Errorf("encode %s: %w", file, err)
	}

	return data, nil
}

// readOnlyError explains why the storage is read-only.
func (s *fileStorage[P, T]) readOnlyError() error {
	if s.file != "" {
		return fmt.Errorf("%w: %s", ErrReadOnly, s.file)
	}

	file, _, err := s.defaultFile()
	if err != nil {
		return fmt.Errorf("%w: %w", ErrReadOnly, err)
	}

	return fmt.Errorf("%w: can't create %s", ErrReadOnly, file)
}

// replace writes data to file if the config loads with it, then reloads.
func (s *fileStorage[P, T]) replace(ctx context.Context, file string, data []byte) error {
	dir := filepath.Dir(file)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}

	mode := fs.FileMode(0o600)
	if fi, err := os.Stat(file); err == nil {
		mode = fi.Mode().Perm()
	}

	// with the extension of file, so it is read as the same file type
	base := filepath.Base(file)
	ext := filepath.Ext(base)

	f, err := os.CreateTemp(dir, "."+strings.TrimSuffix(base, ext)+"-*"+ext)
	if err != nil {
		return err
	}

	tmp := f.Name()
	defer func() { _ = os.Remove(tmp) }()

	_, err = f.Write(data)
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}

	if err == nil {
		err = os.Chmod(tmp, mode)
	}

	if err != nil {
		return err
	}

	opts := []config.Option{config.WithOptions(s.options), config.WithFile(tmp), config.WithContext(ctx)}
	if _, _, err := config.Load[P](opts...); err != nil {
		return fmt.Errorf("%w: %w", ErrInvalid, err)
	}

	if err := os.Rename(tmp, file); err != nil {
		return err
	}

	// a file created is found by the search of the options
	return s.load(ctx)
}

// fileConfig loads file over the defaults only, without environment
// variables, flags or finalizer.
func (s *fileStorage[P, T]) fileConfig(ctx context.Context, file string) (P, error) {
	o := s.options
	opts := []config.Option{
		config.WithFile(file),
		config.OptionalFile,
		config.WithExtensions(o.Extensions),
		config.WithContext(ctx),
	}

	if o.Defaults != nil {
		opts = append(opts, config.WithDefaults(o.Defaults))
	}

	cfg, _, err := config.Load[P](opts...)

	return cfg, err
}

// target returns the config file and its type: the loaded one, or the one
// to create.
func (s *fileStorage[P, T]) target() (string, types.FileType, error) {
	if s.file == "" {
		return s.defaultFile()
	}

	// searched files use the configured extensions, a file from
	// config.WithFile the default ones
	var exts []types.Extension
	if s.options.File == "" {
		exts = s.options.Extensions
	}

	ft, err := config.GetFileType(s.file, exts...)

	return s.file, ft, err
}

// defaultFile returns the config file to create when there is none.
func (s *fileStorage[P, T]) defaultFile() (string, types.FileType, error) {
	name := s.options.Name
	if name == "" {
		name = "config"
	}

	// a new file is YAML, which keeps the comments a user adds, if an
	// extension allows it, else of the first extension
	exts := s.options.Extensions
	if len(exts) == 0 {
		exts = types.Extensions
	}

	ext := exts[0]
	if i := slices.IndexFunc(exts, func(e types.Extension) bool { return e.FileType == types.YAML }); i >= 0 {
		ext = exts[i]
	}

	dirs, err := config.ConfigPaths(s.options)
	if err != nil {
		return "", types.UnknownFileType, err
	}

	for _, dir := range dirs {
		if fi, err := os.Stat(dir); err == nil && fi.IsDir() {
			return filepath.Join(dir, name+ext.Name), ext.FileType, nil
		}
	}

	return "", types.UnknownFileType, fmt.Errorf("no directory to create the config file %s in", name+ext.Name)
}

// checkWritable fails if the change touches a field tagged readonly:"true"
// (except to add or remove it) or storage:"-".
func checkWritable[P ~*T, T any](before P, after P, keys ...string) error {
	t := reflect.TypeFor[T]()
	readonly, unstored := index.HasReadonly(t), index.HasUnstored(t)
	if !readonly && !unstored {
		return nil
	}

	for _, key := range keys {
		if readonly && index.IsReadonly(t, key) {
			return fmt.Errorf("%s is %w", key, ErrReadonlyField)
		}

		if unstored && index.IsUnstored(t, key) {
			return fmt.Errorf("%s is %w", key, ErrUnstored)
		}
	}

	b, err := values.Marshal(before)
	if err != nil {
		return err
	}

	a, err := values.Marshal(after)
	if err != nil {
		return err
	}

	for _, k := range slices.Sorted(maps.Keys(a)) {
		old, had := b[k]
		if had && reflect.DeepEqual(old, a[k]) {
			continue
		}

		if readonly && had && index.IsReadonly(t, k) {
			return fmt.Errorf("%s is %w", k, ErrReadonlyField)
		}

		if unstored && index.IsUnstored(t, k) {
			return fmt.Errorf("%s is %w", k, ErrUnstored)
		}
	}

	return nil
}

// toNode encodes cfg as a YAML node, with the key names of file type ft.
func toNode(cfg any, ft types.FileType) (*yaml.Node, error) {
	var data []byte

	switch ft {
	case types.YAML:
		d, err := yaml.Marshal(cfg)
		if err != nil {
			return nil, err
		}

		data = d
	case types.JSON:
		d, err := json.Marshal(cfg)
		if err != nil {
			return nil, err
		}

		data = d
	default:
		return nil, fmt.Errorf("unknown file type %v", ft)
	}

	var doc yaml.Node
	if err := yaml.Unmarshal(data, &doc); err != nil {
		return nil, err
	}

	return root(&doc), nil
}

// readDoc reads file as a YAML document (JSON is valid YAML). A missing file
// gives an empty document.
func readDoc(file string) (*yaml.Node, error) {
	doc := &yaml.Node{Kind: yaml.DocumentNode}

	data, err := os.ReadFile(file) // #nosec G304 -- the config file
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}

	if len(bytes.TrimSpace(data)) > 0 {
		if err := yaml.Unmarshal(data, doc); err != nil {
			return nil, fmt.Errorf("%s: %w", file, err)
		}
	}

	if r := root(doc); r == nil || r.Kind != yaml.MappingNode {
		doc.Content = []*yaml.Node{{Kind: yaml.MappingNode, Tag: "!!map"}}
	}

	return doc, nil
}

// root returns the content of document n, or nil.
func root(n *yaml.Node) *yaml.Node {
	if n.Kind == yaml.DocumentNode {
		if len(n.Content) == 0 {
			return nil
		}

		return n.Content[0]
	}

	return n
}

// editor applies a change to doc. With remove, changed keys are removed;
// with omitEmpty, keys changed to an empty value whose default is empty.
type editor struct {
	doc       *yaml.Node
	defaults  *yaml.Node
	ft        types.FileType
	omitEmpty bool
	remove    bool
}

// edit applies the change from before to after at path, recursing into
// mappings. keepEmpty keeps empty values (map entries, whose key is a
// setting). It reports whether something was removed.
func (e *editor) edit(before *yaml.Node, after *yaml.Node, path []string, t reflect.Type, keepEmpty bool) bool {
	for t.Kind() == reflect.Pointer {
		t = t.Elem()
	}

	// a new mapping, with omitEmpty: its empty values are left out like
	// those of a changed one
	newMapping := before == nil && after != nil && after.Kind == yaml.MappingNode
	if newMapping && e.omitEmpty && !e.remove && !marshalsItself(t) {
		before = &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map"}
		e.edit(before, after, path, t, keepEmpty)

		// a map entry stays, empty
		if keepEmpty && len(path) > 0 && nodeAt(e.doc, path) == nil {
			setAt(e.doc, path, &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map", Style: yaml.FlowStyle})
		}

		return false
	}

	bothMappings := before != nil && after != nil && before.Kind == yaml.MappingNode && after.Kind == yaml.MappingNode
	if bothMappings && !marshalsItself(t) {
		var (
			fields  map[string]reflect.Type
			removed bool
		)

		if t.Kind() == reflect.Struct {
			fields = fieldsOf(t, e.ft)
		}

		for i := 0; i+1 < len(after.Content); i += 2 {
			k := after.Content[i].Value

			// a map entry stays when it's empty, its key is a setting
			ct, keep := reflect.TypeFor[any](), true
			if t.Kind() == reflect.Map {
				ct = t.Elem()
			} else if typ, ok := fields[k]; ok {
				ct, keep = typ, false
			}

			if e.edit(mapValue(before, k), after.Content[i+1], append(slices.Clone(path), k), ct, keep) {
				removed = true
			}
		}

		for i := 0; i+1 < len(before.Content); i += 2 {
			if k := before.Content[i].Value; mapValue(after, k) == nil {
				removeAt(e.doc, append(slices.Clone(path), k))
				removed = true
			}
		}

		if removed && e.omitEmpty && !keepEmpty && t.Kind() == reflect.Struct && len(path) > 0 {
			if n := nodeAt(e.doc, path); n != nil && isEmpty(n) {
				removeAt(e.doc, path)
			}
		}

		return removed
	}

	switch {
	case before != nil && sameNode(before, after):
		return false
	case e.remove, e.omitEmpty && !keepEmpty && isEmpty(after) && e.emptyDefault(path):
		removeAt(e.doc, path)
		return true
	default:
		setAt(e.doc, path, after)
		return false
	}
}

// docKeys returns the keys of key, a lookup key of a config of type t, in
// the document of a file of type ft, from the top mapping down: field names
// become their keys in the file, map keys stay (a dot in brackets is part of
// the key). False if key isn't fields and map keys.
func docKeys(t reflect.Type, ft types.FileType, key string) ([]string, bool) {
	steps, ok := keySteps(key)
	if !ok {
		return nil, false
	}

	path := make([]string, 0, len(steps))

	for _, st := range steps {
		for t.Kind() == reflect.Pointer {
			t = t.Elem()
		}

		if st.isKey {
			if t.Kind() != reflect.Map {
				return nil, false
			}

			path, t = append(path, st.name), t.Elem()

			continue
		}

		f, ok := fieldByName(t, st.name)
		if !ok {
			return nil, false
		}

		k, inline, ok := keyOf(f, ft)
		if !ok || inline {
			return nil, false
		}

		path, t = append(path, k), f.Type
	}

	return path, len(path) > 0
}

// keyStep is a step of a lookup key: a field name, or a map key or index.
type keyStep struct {
	name  string
	isKey bool
}

// keySteps splits a lookup key as lookup does: at the dots outside brackets
// and quotes, a.b[c.d]["e]f"] is a, b, c.d and e]f. A quote starts at the
// beginning of a part or a key; a key loses the quotes around it.
func keySteps(key string) ([]keyStep, bool) {
	var (
		steps        []keyStep
		start, depth int
		quote, prev  rune
	)

	for i, r := range key {
		// after a key only a field or another key
		if quote == 0 && depth == 0 && prev == ']' && r != '.' && r != '[' {
			return nil, false
		}

		switch {
		case quote != 0:
			if r == quote {
				quote = 0
			}
		case isQuote(r) && (i == start || prev == '['):
			quote = r
		case r == '[':
			if depth == 0 {
				if i > start {
					steps = append(steps, keyStep{name: key[start:i]})
				} else if prev != ']' {
					return nil, false
				}

				start = i + 1
			}

			depth++
		case r == ']':
			if depth--; depth < 0 {
				return nil, false
			}

			if depth == 0 {
				steps = append(steps, keyStep{name: unquote(key[start:i]), isKey: true})
				start = i + 1
			}
		case r == '.' && depth == 0:
			switch {
			case i > start:
				steps = append(steps, keyStep{name: key[start:i]})
			case prev != ']':
				return nil, false // an empty field name
			}

			start = i + 1
		}

		prev = r
	}

	if depth != 0 || quote != 0 {
		return nil, false
	}

	switch {
	case start < len(key):
		steps = append(steps, keyStep{name: key[start:]})
	case prev == '.':
		return nil, false
	}

	return steps, len(steps) > 0
}

func isQuote(r rune) bool {
	return r == '"' || r == '\'' || r == '`'
}

// unquote removes the quotes around a map key, if it has them.
func unquote(key string) string {
	if len(key) >= 2 && isQuote(rune(key[0])) && key[len(key)-1] == key[0] {
		return key[1 : len(key)-1]
	}

	return key
}

// fieldByName returns the field of struct t named name, as lookup matches
// it: case insensitive.
func fieldByName(t reflect.Type, name string) (reflect.StructField, bool) {
	if t.Kind() != reflect.Struct {
		return reflect.StructField{}, false
	}

	for i := range t.NumField() {
		if f := t.Field(i); strings.EqualFold(f.Name, name) {
			return f, true
		}
	}

	return reflect.StructField{}, false
}

// emptyDefault reports whether the default at path is empty.
func (e *editor) emptyDefault(path []string) bool {
	n := nodeAt(e.defaults, path)
	return n == nil || isEmpty(n)
}

// nodeAt returns the value at path in mapping m, or nil.
func nodeAt(m *yaml.Node, path []string) *yaml.Node {
	for _, k := range path {
		if m = mapValue(m, k); m == nil {
			return nil
		}
	}

	return m
}

// mapValue returns the value of key in mapping m, or nil.
func mapValue(m *yaml.Node, key string) *yaml.Node {
	if m == nil || m.Kind != yaml.MappingNode {
		return nil
	}

	for i := 0; i+1 < len(m.Content); i += 2 {
		if m.Content[i].Value == key {
			return m.Content[i+1]
		}
	}

	return nil
}

// setAt sets the value at path in mapping m, creating missing mappings.
func setAt(m *yaml.Node, path []string, val *yaml.Node) {
	for i, k := range path {
		v := mapValue(m, k)

		if i == len(path)-1 {
			if v != nil {
				// keep the comments, and the style for a value of the same kind
				old := *v
				*v = *val
				v.HeadComment, v.LineComment, v.FootComment = old.HeadComment, old.LineComment, old.FootComment

				if v.Kind == old.Kind && (v.Kind != yaml.ScalarNode || v.ShortTag() == old.ShortTag()) {
					v.Style = old.Style
				}
			} else {
				addKey(m, k, val)
			}

			return
		}

		switch {
		case v == nil:
			v = &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map"}
			addKey(m, k, v)
		case v.Kind != yaml.MappingNode:
			*v = yaml.Node{Kind: yaml.MappingNode, Tag: "!!map"}
		}

		m = v
	}
}

// addKey adds key to mapping m. An empty flow mapping ({}) becomes a block
// mapping.
func addKey(m *yaml.Node, key string, val *yaml.Node) {
	if len(m.Content) == 0 {
		m.Style &^= yaml.FlowStyle
	}

	m.Content = append(m.Content, &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: key}, val)
}

// removeAt removes the key at path from mapping m, if present.
func removeAt(m *yaml.Node, path []string) {
	for _, k := range path[:len(path)-1] {
		if m = mapValue(m, k); m == nil {
			return
		}
	}

	if m.Kind != yaml.MappingNode {
		return
	}

	last := path[len(path)-1]
	for i := 0; i+1 < len(m.Content); i += 2 {
		if m.Content[i].Value == last {
			m.Content = slices.Delete(m.Content, i, i+2)
			return
		}
	}
}

// sameNode reports whether a and b hold the same value.
func sameNode(a *yaml.Node, b *yaml.Node) bool {
	if a.Kind != b.Kind || len(a.Content) != len(b.Content) {
		return false
	}

	if a.Kind == yaml.ScalarNode {
		return a.Value == b.Value && a.ShortTag() == b.ShortTag()
	}

	for i := range a.Content {
		if !sameNode(a.Content[i], b.Content[i]) {
			return false
		}
	}

	return true
}

// writeDoc writes doc as a file of type ft.
func writeDoc(doc *yaml.Node, ft types.FileType) ([]byte, error) {
	var buf bytes.Buffer

	if ft == types.YAML {
		enc := yaml.NewEncoder(&buf)
		enc.SetIndent(2)

		if err := enc.Encode(doc); err != nil {
			return nil, err
		}

		if err := enc.Close(); err != nil {
			return nil, err
		}

		return buf.Bytes(), nil
	}

	var compact bytes.Buffer
	if err := writeJSON(&compact, doc); err != nil {
		return nil, err
	}

	if err := json.Indent(&buf, compact.Bytes(), "", "  "); err != nil {
		return nil, err
	}

	buf.WriteByte('\n')

	return buf.Bytes(), nil
}

// fileMissing reports whether file doesn't exist.
func fileMissing(file string) bool {
	_, err := os.Stat(file)

	return errors.Is(err, fs.ErrNotExist)
}

// nearestDir returns dir, or its nearest existing parent.
func nearestDir(dir string) string {
	for {
		if fi, err := os.Stat(dir); err == nil && fi.IsDir() {
			return dir
		}

		parent := filepath.Dir(dir)
		if parent == dir {
			return dir
		}

		dir = parent
	}
}

// canWrite reports whether file can be opened for writing.
func canWrite(file string) bool {
	f, err := os.OpenFile(file, os.O_WRONLY, 0) // #nosec G304 -- the config file
	if err != nil {
		return false
	}

	_ = f.Close()

	return true
}

// canCreateIn reports whether a file can be created in dir, by creating and
// removing a temporary file.
func canCreateIn(dir string) bool {
	f, err := os.CreateTemp(dir, ".config-*.tmp")
	if err != nil {
		return false
	}

	_ = f.Close()

	return os.Remove(f.Name()) == nil
}
