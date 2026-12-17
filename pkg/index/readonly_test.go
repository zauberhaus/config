// Copyright 2026 Zauberhaus
// Licensed to Zauberhaus under one or more agreements.
// Zauberhaus licenses this file to you under the Apache 2.0 License.
// See the LICENSE file in the project root for more information.

package index_test

import (
	"reflect"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/zauberhaus/config/pkg/index"
)

type roMember struct {
	ID   string `readonly:"true"`
	Name string
}

type roConfig struct {
	Host    string
	ID      string                `readonly:"true"`
	Off     string                `readonly:"false"`
	Common  struct{ Zone string } `env:"-" readonly:"true"`
	Sub     struct{ Name string } `readonly:"true"`
	Members map[string]roMember
	List    []*roMember
}

func TestIndex_Readonly(t *testing.T) {
	idx, err := index.New[roConfig](nil)
	require.NoError(t, err)

	got := map[string]bool{}
	for _, it := range idx.Items() {
		got[it.Path] = it.Readonly
	}

	assert.Equal(t, map[string]bool{
		"host":           false,
		"id":             true,
		"off":            false,
		"common.zone":    true,
		"sub":            true,
		"sub.name":       true,
		"members":        false,
		"members[]":      false,
		"members[].id":   true,
		"members[].name": false,
		"list":           false,
		"list[]":         false,
		"list[].id":      true,
		"list[].name":    false,
	}, got)
}

func TestIsReadonly(t *testing.T) {
	typ := reflect.TypeFor[roConfig]()

	for path, want := range map[string]bool{
		"host":             false,
		"ID":               true,
		"off":              false,
		"common.zone":      true,
		"sub":              true,
		"sub.name":         true,
		"members":          false,
		"members[m1]":      false,
		"members[m1].id":   true,
		"members[m1].Name": false,
		"list[0].id":       true,
		"list[0].name":     false,
		"unknown":          false,
	} {
		assert.Equal(t, want, index.IsReadonly(typ, path), path)
	}

	assert.True(t, index.HasReadonly(typ))
	assert.True(t, index.HasReadonly(reflect.TypeFor[*roMember]()))
	assert.False(t, index.HasReadonly(reflect.TypeFor[struct{ A string }]()))
}
