// Copyright 2026 Zauberhaus
// Licensed to Zauberhaus under one or more agreements.
// Zauberhaus licenses this file to you under the Apache 2.0 License.
// See the LICENSE file in the project root for more information.

// Package source records where the settings of a config come from, as Load
// sets them: the config file, a storage, environment variables, flags or the
// finalizer.
package source

import (
	"maps"
	"slices"
	"strings"
)

// Kind is where a setting comes from.
type Kind string

const (
	File      Kind = "file"
	Storage   Kind = "storage"
	Env       Kind = "env"
	Flag      Kind = "flag"
	Finalizer Kind = "finalizer"
)

// Source is where a setting comes from.
type Source struct {
	Kind Kind
	// Name is the file's path, the storage's key, the environment
	// variable's or the flag's name; empty for the finalizer.
	Name string
}

// String is the source as a note: "file", "storage", "env MY_APP_PORT",
// "flag --port" or "finalizer".
func (s Source) String() string {
	switch s.Kind {
	case Env:
		return "env " + s.Name
	case Flag:
		return "flag --" + s.Name
	default:
		return string(s.Kind)
	}
}

// Sources are the sources of the settings, by their keys in a config file:
// "log.level", "members.p1.address", "sinks[0].type". The zero value is
// ready to use.
type Sources struct {
	m map[string]Source
}

// Set records that the setting key, and everything below it, comes from
// src: the sources recorded for settings below it before are dropped.
func (s *Sources) Set(key string, src Source) {
	if s.m == nil {
		s.m = map[string]Source{}
	}

	for k := range s.m {
		if below(k, key) {
			delete(s.m, k)
		}
	}

	s.m[key] = src
}

// Get is the source of the setting key: the one recorded for it, else for
// the nearest setting above it. false means no source set it: it has its
// default (of a default tag or config.WithDefaults), or its zero value.
func (s *Sources) Get(key string) (Source, bool) {
	for k := key; ; {
		if src, ok := s.m[k]; ok {
			return src, true
		}

		i := strings.LastIndexAny(k, ".[")
		if i <= 0 {
			return Source{}, false
		}

		k = k[:i]
	}
}

// Keys are the settings recorded, sorted.
func (s *Sources) Keys() []string {
	return slices.Sorted(maps.Keys(s.m))
}

// below says whether the setting k is below the setting key.
func below(k string, key string) bool {
	return len(k) > len(key) && strings.HasPrefix(k, key) && (k[len(key)] == '.' || k[len(key)] == '[')
}
