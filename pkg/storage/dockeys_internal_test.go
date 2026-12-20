// Copyright 2026 Zauberhaus
// Licensed to Zauberhaus under one or more agreements.
// Zauberhaus licenses this file to you under the Apache 2.0 License.
// See the LICENSE file in the project root for more information.

package storage

import (
	"reflect"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/zauberhaus/config/pkg/types"
)

type docMember struct {
	Address string `yaml:"address" json:"address"`
}

type docConfig struct {
	MaxConns int                              `yaml:"max_conns" json:"max_conns"`
	Plain    string                           // json: Plain
	Members  map[string]*docMember            `yaml:"members" json:"members"`
	Nested   map[string]map[string]*docMember `yaml:"nested" json:"nested"`
	Tags     []string                         `yaml:"tags" json:"tags"`
	Skip     string                           `yaml:"-" json:"-"`
}

func TestDocKeys(t *testing.T) {
	typ := reflect.TypeFor[docConfig]()

	tests := map[string][]string{
		"maxconns":                 {"max_conns"},
		"MaxConns":                 {"max_conns"},
		"plain":                    {"plain"},
		"members[m1].address":      {"members", "m1", "address"},
		"members[a.b].address":     {"members", "a.b", "address"},
		"members[a.b]":             {"members", "a.b"},
		`members["x]y"].address`:   {"members", "x]y", "address"},
		`members['a.b"c'].address`: {"members", `a.b"c`, "address"},
		"members[a[b]].address":    {"members", "a[b]", "address"},
		"nested[x.y][z.w].address": {"nested", "x.y", "z.w", "address"},
		"nested[x.y].[z]":          nil, // a dot before a bracket isn't lookup's syntax for a key
		"tags[0]":                  nil, // a list item isn't a key in a mapping
		"skip":                     nil,
		"nope":                     nil,
		"members.m1":               nil,
		"":                         nil,
		".plain":                   nil,
		"plain.":                   nil,
		"members..x":               nil,
		"members[a":                nil,
		"members]a":                nil,
		`members["a]`:              nil,
		"[a].plain":                nil,
		"members[m1]address":       nil,
	}

	for key, want := range tests {
		got, ok := docKeys(typ, types.YAML, key)
		assert.Equal(t, want, got, key)
		assert.Equal(t, want != nil, ok, key)
	}

	got, ok := docKeys(typ, types.JSON, "plain")
	assert.True(t, ok)
	assert.Equal(t, []string{"Plain"}, got)
}
