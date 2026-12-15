// Copyright 2026 Zauberhaus
// Licensed to Zauberhaus under one or more agreements.
// Zauberhaus licenses this file to you under the Apache 2.0 License.
// See the LICENSE file in the project root for more information.

package source_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/zauberhaus/config/pkg/source"
)

func TestSources(t *testing.T) {
	file := source.Source{Kind: source.File, Name: "/etc/app.yaml"}
	env := source.Source{Kind: source.Env, Name: "APP_LIST"}

	var s source.Sources
	_, ok := s.Get("list")
	assert.False(t, ok)

	s.Set("list[0]", file)
	s.Set("list[1]", file)
	s.Set("listing", file)
	s.Set("sub.port", file)
	s.Set("list", env) // replaces the items

	assert.Equal(t, []string{"list", "listing", "sub.port"}, s.Keys())

	src, ok := s.Get("list[1]")
	assert.True(t, ok)
	assert.Equal(t, env, src)

	src, ok = s.Get("sub.port")
	assert.True(t, ok)
	assert.Equal(t, file, src)

	_, ok = s.Get("sub")
	assert.False(t, ok)
	_, ok = s.Get("other.port")
	assert.False(t, ok)
}

func TestSource_String(t *testing.T) {
	assert.Equal(t, "file", source.Source{Kind: source.File, Name: "/x"}.String())
	assert.Equal(t, "storage", source.Source{Kind: source.Storage, Name: "a.b"}.String())
	assert.Equal(t, "env APP_PORT", source.Source{Kind: source.Env, Name: "APP_PORT"}.String())
	assert.Equal(t, "flag --port", source.Source{Kind: source.Flag, Name: "port"}.String())
	assert.Equal(t, "finalizer", source.Source{Kind: source.Finalizer}.String())
}
