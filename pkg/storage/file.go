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
	"sync"

	"go.yaml.in/yaml/v3"

	"github.com/zauberhaus/config"
	"github.com/zauberhaus/config/pkg/types"
	"github.com/zauberhaus/lookup"
	"github.com/zauberhaus/lookup/pkg/values"
)

// FileStorage keeps a config of type T in a YAML or JSON file. It's loaded
// with config.Load, so defaults and any other sources of the options apply.
// Set and Delete change the config in memory: Save writes it to the file,
// Load loads it again.
type FileStorage[P ~*T, T any] struct {
	mu      sync.Mutex
	cfg     P
	file    string
	ft      types.FileType
	options []config.Option
}

// NewFileStorage loads the config with config.Load and the options, which
// have to find a config file, e.g. with config.WithFile.
func NewFileStorage[P ~*T, T any](ctx context.Context, options ...config.Option) (ConfigStorage, error) {
	s := &FileStorage[P, T]{options: options}

	if err := s.Load(ctx); err != nil {
		return nil, err
	}

	return s, nil
}

// Path is the config file.
func (s *FileStorage[P, T]) Path() string {
	s.mu.Lock()
	defer s.mu.Unlock()

	return s.file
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

// Load loads the config again and drops the changes that aren't saved.
func (s *FileStorage[P, T]) Load(_ context.Context) error {
	cfg, file, err := config.Load[P](s.options...)
	if err != nil {
		return err
	}

	if file == "" {
		return errors.New("no config file found")
	}

	ft, err := config.GetFileType(file, s.extensions()...)
	if err != nil {
		return err
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	s.cfg, s.file, s.ft = cfg, file, ft

	return nil
}

// extensions are the extensions Load takes the file type from: those of the
// options for a file it searched, the default ones for a file given with
// config.WithFile.
func (s *FileStorage[P, T]) extensions() []types.Extension {
	o := &config.ConfigOptions{}
	for _, opt := range s.options {
		opt.Set(o)
	}

	if o.File != "" {
		return nil
	}

	return o.Extensions
}

// Save writes the config to the file, keeping the file's mode.
func (s *FileStorage[P, T]) Save(_ context.Context) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	var buf bytes.Buffer

	switch s.ft {
	case types.YAML:
		enc := yaml.NewEncoder(&buf)
		enc.SetIndent(2)

		if err := enc.Encode(s.cfg); err != nil {
			return fmt.Errorf("encode %s: %w", s.file, err)
		}

		if err := enc.Close(); err != nil {
			return fmt.Errorf("encode %s: %w", s.file, err)
		}

	case types.JSON:
		enc := json.NewEncoder(&buf)
		enc.SetIndent("", "  ")

		if err := enc.Encode(s.cfg); err != nil {
			return fmt.Errorf("encode %s: %w", s.file, err)
		}

	default:
		return fmt.Errorf("unknown file type: %s (%v)", s.file, s.ft)
	}

	mode := fs.FileMode(0o600)
	if fi, err := os.Stat(s.file); err == nil {
		mode = fi.Mode().Perm()
	}

	return os.WriteFile(s.file, buf.Bytes(), mode)
}
