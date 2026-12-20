// Copyright 2026 Zauberhaus
// Licensed to Zauberhaus under one or more agreements.
// Zauberhaus licenses this file to you under the Apache 2.0 License.
// See the LICENSE file in the project root for more information.

package storage_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/zauberhaus/config/pkg/storage"
)

type roMember struct {
	ID   string `yaml:"id" readonly:"true"`
	Name string `yaml:"name"`
}

type roConfig struct {
	Host    string              `yaml:"host"`
	ID      string              `yaml:"id" readonly:"true"`
	Sub     struct{ A string }  `yaml:"sub" readonly:"true"`
	Members map[string]roMember `yaml:"members"`
	List    []*roMember         `yaml:"list"`
}

func newROStorage(t *testing.T) (storage.ConfigStorage[*roConfig, roConfig], *memStorage) {
	t.Helper()

	st := newMemStorage(map[string]any{
		"host":             "h",
		"id":               "id0",
		"sub.a":            "a0",
		"members[m1].id":   "m1",
		"members[m1].name": "n1",
		"list[0].id":       "l0",
		"list[0].name":     "n0",
	})

	s, err := storage.NewConfigStorage[*roConfig](t.Context(), st)
	require.NoError(t, err)

	return s, st
}

func TestConfigStorage_Readonly(t *testing.T) {
	ctx := t.Context()
	s, st := newROStorage(t)
	cfg := s.Config()

	assert.Equal(t, "id0", cfg.ID, "loaded")
	assert.Equal(t, "a0", cfg.Sub.A)

	for _, key := range []string{"id", "ID", "sub", "sub.a", "members[m1].id", "list[0].id"} {
		require.ErrorIs(t, s.Set(ctx, key, "x"), storage.ErrReadonlyField, key)
		require.ErrorIs(t, s.Delete(ctx, key), storage.ErrReadonlyField, key)
	}

	// a value above a read-only field that would change it
	require.ErrorIs(t, s.Set(ctx, "members[m1]", roMember{ID: "x", Name: "n"}), storage.ErrReadonlyField)
	require.ErrorIs(t, s.Set(ctx, "members", map[string]roMember{"m1": {ID: "x"}}), storage.ErrReadonlyField)
	require.ErrorIs(t, s.Set(ctx, "list[0]", &roMember{ID: "x"}), storage.ErrReadonlyField)

	assert.Equal(t, &roConfig{
		Host:    "h",
		ID:      "id0",
		Sub:     struct{ A string }{A: "a0"},
		Members: map[string]roMember{"m1": {ID: "m1", Name: "n1"}},
		List:    []*roMember{{ID: "l0", Name: "n0"}},
	}, s.Config(), "unchanged after the errors")

	// other fields, the same read-only values, new and removed entries
	require.NoError(t, s.Set(ctx, "host", "h2"))
	require.NoError(t, s.Set(ctx, "members[m1].name", "n2"))
	require.NoError(t, s.Set(ctx, "members[m1]", roMember{ID: "m1", Name: "n3"}))
	require.NoError(t, s.Set(ctx, "members[m2]", roMember{ID: "m2", Name: "new"}))
	require.NoError(t, s.Set(ctx, "list[1]", &roMember{ID: "l1"}))
	require.NoError(t, s.Delete(ctx, "members[m2]"))

	assert.Same(t, cfg, s.Config(), "the config pointer stays valid")
	assert.Equal(t, &roConfig{
		Host:    "h2",
		ID:      "id0",
		Sub:     struct{ A string }{A: "a0"},
		Members: map[string]roMember{"m1": {ID: "m1", Name: "n3"}},
		List:    []*roMember{{ID: "l0", Name: "n0"}, {ID: "l1"}},
	}, cfg)

	// read-only fields are saved
	require.NoError(t, s.Save(ctx))
	assert.Equal(t, "id0", st.values["id"])
	assert.Equal(t, "l1", st.values["list[1].id"])
}
