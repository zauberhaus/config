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
	"os"
	"path/filepath"
	"reflect"
	"sync"

	"go.yaml.in/yaml/v3"

	"github.com/zauberhaus/config"
	"github.com/zauberhaus/config/pkg/index"
	"github.com/zauberhaus/config/pkg/types"
	"github.com/zauberhaus/lookup"
	"github.com/zauberhaus/lookup/pkg/values"
)

// ErrReadOnly is the error of Save for a config file that isn't writable.
var ErrReadOnly = errors.New("config file is read-only")

// FileStorage keeps a config of type T in a YAML or JSON file. It's loaded
// with config.Load, so defaults and any other sources of the options apply.
// Set and Delete change the config in memory: Save writes it to the file,
// Load loads it again.
type FileStorage[P ~*T, T any] struct {
	mu       sync.Mutex
	cfg      P
	file     string
	ft       types.FileType
	options  []config.Option
	readOnly bool
}

// NewFileStorage loads the config with config.Load and the options. A file
// given with config.WithFile has to exist. If the search finds no config
// file, the storage starts with the defaults and Save creates the first
// default file (see Save).
func NewFileStorage[P ~*T, T any](ctx context.Context, options ...config.Option) (ConfigStorage[P, T], error) {
	s := &FileStorage[P, T]{options: options}

	if err := s.Load(ctx); err != nil {
		return nil, err
	}

	return s, nil
}

// ReadOnly is true if the config file wasn't writable when the config was
// loaded or, without a file, if Save couldn't create the default file then:
// Save returns ErrReadOnly.
func (s *FileStorage[P, T]) ReadOnly() bool {
	s.mu.Lock()
	defer s.mu.Unlock()

	return s.readOnly
}

// Path is the config file, "" if there is none yet.
func (s *FileStorage[P, T]) Path() string {
	s.mu.Lock()
	defer s.mu.Unlock()

	return s.file
}

// DefaultPath is the config file Save creates when there is none yet: the
// config name (config.WithName, "config") with the first extension in the
// first search directory that exists. "" if there is no such directory.
func (s *FileStorage[P, T]) DefaultPath() string {
	file, _, err := s.defaultFile()
	if err != nil {
		return ""
	}

	return file
}

// All returns the values of the config by path, as values.Marshal returns
// them.
func (s *FileStorage[P, T]) All(ctx context.Context) (map[string]any, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	return values.Marshal(s.cfg)
}

// Config is the config, with the changes that aren't saved.
func (s *FileStorage[P, T]) Config() P {
	s.mu.Lock()
	defer s.mu.Unlock()

	return s.cfg
}

// Get returns the value at key.
func (s *FileStorage[P, T]) Get(ctx context.Context, key string) (any, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	return lookup.Get(s.cfg, key)
}

// Set sets the value at key.
func (s *FileStorage[P, T]) Set(ctx context.Context, key string, val any) error {
	if err := ctx.Err(); err != nil {
		return err
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	_, err := lookup.Set(s.cfg, key, val)

	return err
}

// Delete sets the value at key to its zero value, or removes the key of a
// map.
func (s *FileStorage[P, T]) Delete(ctx context.Context, key string) error {
	return s.Set(ctx, key, nil)
}

// Load loads the config again and drops the changes that aren't saved. A
// file given with config.WithFile has to exist. If the search finds no config
// file, the config is the defaults and Save creates the file.
func (s *FileStorage[P, T]) Load(_ context.Context) error {
	cfg, file, err := config.Load[P](s.options...)
	if err != nil {
		return err
	}

	ft := types.UnknownFileType
	readOnly := false

	if file != "" {
		ft, err = config.GetFileType(file, s.extensions()...)
		if err != nil {
			return err
		}

		if s.configOptions().OptionalFile && missing(file) {
			// Save creates it (config.OptionalFile)
			readOnly = !creatable(existingDir(filepath.Dir(file)))
		} else {
			readOnly = !writable(file)
		}
	} else {
		// Save creates the default file
		file, _, err := s.defaultFile()
		readOnly = err != nil || !creatable(filepath.Dir(file))
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	s.cfg, s.file, s.ft, s.readOnly = cfg, file, ft, readOnly

	return nil
}

// extensions are the extensions Load takes the file type from: those of the
// options for a file it searched, the default ones for a file given with
// config.WithFile.
func (s *FileStorage[P, T]) extensions() []types.Extension {
	o := s.configOptions()
	if o.File != "" {
		return nil
	}

	return o.Extensions
}

func (s *FileStorage[P, T]) configOptions() *config.ConfigOptions {
	o := &config.ConfigOptions{}
	for _, opt := range s.options {
		opt.Set(o)
	}

	return o
}

// Save writes the config to the file, keeping the file's mode. Without a
// file it creates the first default file, with mode 0600: the config name
// (config.WithName, "config") with the first extension (config.WithExtension
// or config.WithExtensions, ".json") in the first search directory that
// exists (see config.ConfigPaths). It doesn't overwrite a file created there
// since Load. It returns ErrReadOnly if the file wasn't writable, or couldn't
// be created, when the config was loaded.
func (s *FileStorage[P, T]) Save(_ context.Context) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.readOnly {
		if s.file != "" {
			return fmt.Errorf("%w: %s", ErrReadOnly, s.file)
		}

		file, _, err := s.defaultFile()
		if err != nil {
			return fmt.Errorf("%w: %w", ErrReadOnly, err)
		}

		return fmt.Errorf("%w: can't create %s", ErrReadOnly, file)
	}

	if s.file == "" {
		file, ft, err := s.defaultFile()
		if err != nil {
			return err
		}

		data, err := encode(s.cfg, file, ft, s.configOptions().OmitEmpty)
		if err != nil {
			return err
		}

		if err := writeNew(file, data); err != nil {
			return err
		}

		s.file, s.ft = file, ft

		return nil
	}

	data, err := encode(s.cfg, s.file, s.ft, s.configOptions().OmitEmpty)
	if err != nil {
		return err
	}

	mode := fs.FileMode(0o600)
	if fi, err := os.Stat(s.file); err == nil {
		mode = fi.Mode().Perm()
	} else if s.configOptions().OptionalFile && errors.Is(err, fs.ErrNotExist) {
		// a file to be (config.OptionalFile): created with its directory
		if err := os.MkdirAll(filepath.Dir(s.file), 0o700); err != nil {
			return err
		}

		return writeNew(s.file, data)
	}

	return os.WriteFile(s.file, data, mode)
}

// defaultFile is the config file Save creates if Load found none.
func (s *FileStorage[P, T]) defaultFile() (string, types.FileType, error) {
	o := s.configOptions()

	name := o.Name
	if name == "" {
		name = "config"
	}

	ext := types.Extensions[0]
	if len(o.Extensions) > 0 {
		ext = o.Extensions[0]
	}

	dirs, err := config.ConfigPaths(s.options...)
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

// encode encodes cfg as the file type ft, without the fields with the tag
// storage:"-", and with omitEmpty without the empty values (see
// config.OmitEmpty).
func encode(cfg any, file string, ft types.FileType, omitEmpty bool) ([]byte, error) {
	var buf bytes.Buffer

	switch ft {
	case types.YAML:
		enc := yaml.NewEncoder(&buf)
		enc.SetIndent(2)

		if err := enc.Encode(cfg); err != nil {
			return nil, fmt.Errorf("encode %s: %w", file, err)
		}

		if err := enc.Close(); err != nil {
			return nil, fmt.Errorf("encode %s: %w", file, err)
		}

	case types.JSON:
		enc := json.NewEncoder(&buf)
		enc.SetIndent("", "  ")

		if err := enc.Encode(cfg); err != nil {
			return nil, fmt.Errorf("encode %s: %w", file, err)
		}

	default:
		return nil, fmt.Errorf("unknown file type: %s (%v)", file, ft)
	}

	if t := reflect.TypeOf(cfg); t != nil && (omitEmpty || index.HasUnstored(t)) {
		data, err := withoutUnstored(buf.Bytes(), t, ft, omitEmpty)
		if err != nil {
			return nil, fmt.Errorf("encode %s: %w", file, err)
		}

		return data, nil
	}

	return buf.Bytes(), nil
}

// missing is true if file doesn't exist.
func missing(file string) bool {
	_, err := os.Stat(file)

	return errors.Is(err, fs.ErrNotExist)
}

// existingDir is dir, or the nearest of its parents that exists: where a
// file in dir would be created, with the directories missing in between.
func existingDir(dir string) string {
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

// writable is true if file can be opened for writing. Opening it doesn't
// change it.
func writable(file string) bool {
	f, err := os.OpenFile(file, os.O_WRONLY, 0) // #nosec G304 -- the loaded config file
	if err != nil {
		return false
	}

	_ = f.Close()

	return true
}

// creatable is true if a file can be created in dir. It creates a temporary
// file to find out, and removes it.
func creatable(dir string) bool {
	f, err := os.CreateTemp(dir, ".config-*.tmp")
	if err != nil {
		return false
	}

	_ = f.Close()

	return os.Remove(f.Name()) == nil
}

// writeNew writes data to a new file with mode 0600. It fails if the file
// exists.
func writeNew(file string, data []byte) error {
	f, err := os.OpenFile(file, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600) // #nosec G304 -- a default config file
	if err != nil {
		return err
	}

	if _, err := f.Write(data); err != nil {
		_ = f.Close()
		return err
	}

	return f.Close()
}
