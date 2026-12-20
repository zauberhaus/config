// Copyright 2026 Zauberhaus
// Licensed to Zauberhaus under one or more agreements.
// Zauberhaus licenses this file to you under the Apache 2.0 License.
// See the LICENSE file in the project root for more information.

package bolt_test

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	bbolt "go.etcd.io/bbolt"

	"github.com/zauberhaus/config"
	"github.com/zauberhaus/config/pkg/storage"
	"github.com/zauberhaus/config/pkg/storage/bolt"
)

type member struct {
	Address string `yaml:"address"`
	Weight  int    `yaml:"weight"`
}

type boltConfig struct {
	Host    string             `default:"localhost" yaml:"host"`
	Port    int                `default:"8080" yaml:"port"`
	Ratio   float64            `yaml:"ratio"`
	Debug   bool               `yaml:"debug"`
	Timeout time.Duration      `default:"5s" yaml:"timeout"`
	Tags    []string           `yaml:"tags"`
	Labels  map[string]string  `yaml:"labels"`
	Members map[string]*member `yaml:"members"`
	Secret  string             `yaml:"secret" storage:"-"`
}

func openDB(t *testing.T, opts ...func(*bbolt.Options)) (*bbolt.DB, string) {
	t.Helper()

	path := filepath.Join(t.TempDir(), "config.db")

	return reopen(t, path, opts...), path
}

func reopen(t *testing.T, path string, opts ...func(*bbolt.Options)) *bbolt.DB {
	t.Helper()

	o := &bbolt.Options{Timeout: time.Second}
	for _, opt := range opts {
		opt(o)
	}

	db, err := bbolt.Open(path, 0o600, o)
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })

	return db
}

func newStorage(t *testing.T) (*bolt.Storage, *bbolt.DB) {
	t.Helper()

	db, _ := openDB(t)
	s, err := bolt.New(db, "config")
	require.NoError(t, err)

	return s, db
}

func TestNew(t *testing.T) {
	db, _ := openDB(t)

	_, err := bolt.New(nil, "config")
	require.Error(t, err)
	_, err = bolt.New(db, "")
	require.Error(t, err)

	_, err = bolt.New(db, "config")
	require.NoError(t, err)

	// the bucket is created
	require.NoError(t, db.View(func(tx *bbolt.Tx) error {
		assert.NotNil(t, tx.Bucket([]byte("config")))
		return nil
	}))
}

// TestStorage: what Set writes, Get and All read with the types JSON has.
func TestStorage(t *testing.T) {
	ctx := t.Context()
	s, _ := newStorage(t)

	values := map[string]any{
		"host":         "db.example.com",
		"port":         9000,
		"ratio":        0.5,
		"debug":        true,
		"timeout":      2 * time.Second,
		"tags":         []string{"a", "b"},
		"labels[team]": "core",
		"members[m1]":  map[string]any{"address": "a1", "weight": 2},
		"nothing":      nil,
	}

	for k, v := range values {
		require.NoError(t, s.Set(ctx, k, v), k)
	}

	v, err := s.Get(ctx, "port")
	require.NoError(t, err)
	assert.Equal(t, int64(9000), v)

	all, err := s.All(ctx)
	require.NoError(t, err)
	assert.Equal(t, map[string]any{
		"host":         "db.example.com",
		"port":         int64(9000),
		"ratio":        0.5,
		"debug":        true,
		"timeout":      "2s",
		"tags":         []any{"a", "b"},
		"labels[team]": "core",
		"members[m1]":  map[string]any{"address": "a1", "weight": int64(2)},
		"nothing":      nil,
	}, all)

	_, err = s.Get(ctx, "missing")
	require.ErrorIs(t, err, bolt.ErrNotFound)

	require.Error(t, s.Set(ctx, "", 1))
	require.Error(t, s.Set(ctx, "bad", make(chan int)), "not YAML")
}

// TestStorage_Delete: Delete removes the key and those below it.
func TestStorage_Delete(t *testing.T) {
	ctx := t.Context()
	s, _ := newStorage(t)

	for _, k := range []string{"labels", "labels[team]", "labels.x", "labelsx", "tags[0]", "tags[1]", "host"} {
		require.NoError(t, s.Set(ctx, k, "v"))
	}

	require.NoError(t, s.Delete(ctx, "labels"))
	require.NoError(t, s.Delete(ctx, "tags[0]"))
	require.NoError(t, s.Delete(ctx, "missing"))

	all, err := s.All(ctx)
	require.NoError(t, err)
	assert.Equal(t, map[string]any{"labelsx": "v", "tags[1]": "v", "host": "v"}, all)
}

// TestStorage_Buckets: each part of a key but the last is a nested bucket,
// map keys and indexes keep their brackets.
func TestStorage_Buckets(t *testing.T) {
	ctx := t.Context()
	s, db := newStorage(t)

	values := map[string]any{
		"db.host":              "h",
		"users[bob]":           "admin",
		"users[a.b]":           "dotted",
		`users["x]y"]`:         "quoted",
		"members[m1].tls.cert": "c",
		"tags[0]":              "t",
		"deep.nested.key":      "old",
	}

	for k, v := range values {
		require.NoError(t, s.Set(ctx, k, v))
	}

	all, err := s.All(ctx)
	require.NoError(t, err)
	assert.Equal(t, values, all)

	v, err := s.Get(ctx, "members[m1].tls.cert")
	require.NoError(t, err)
	assert.Equal(t, "c", v)

	_, err = s.Get(ctx, "members[m1]") // a bucket
	require.ErrorIs(t, err, bolt.ErrNotFound)
	_, err = s.Get(ctx, "nope.x")
	require.ErrorIs(t, err, bolt.ErrNotFound)

	names := func(path ...string) []string {
		var keys []string

		require.NoError(t, db.View(func(tx *bbolt.Tx) error {
			b := tx.Bucket([]byte("config"))
			for _, p := range path {
				b = b.Bucket([]byte(p))
			}

			return b.ForEach(func(k []byte, _ []byte) error {
				keys = append(keys, string(k))
				return nil
			})
		}))

		return keys
	}

	assert.ElementsMatch(t, []string{"db", "users", "members", "tags", "deep"}, names())
	assert.ElementsMatch(t, []string{"[bob]", "[a.b]", `["x]y"]`}, names("users"))
	assert.Equal(t, []string{"cert"}, names("members", "[m1]", "tls"))

	// a value replaces the values below it, and a value on the way to it
	require.NoError(t, s.Set(ctx, "members", map[string]any{"m2": map[string]any{"address": "a"}}))
	require.NoError(t, s.Set(ctx, "db.host.name", "n"))

	// Delete removes the buckets it leaves empty, but the storage's own
	require.NoError(t, s.Delete(ctx, "users[bob]"))
	require.NoError(t, s.Delete(ctx, "users[a.b]"))
	require.NoError(t, s.Delete(ctx, `users["x]y"]`))
	require.NoError(t, s.Delete(ctx, "deep.nested.key"))
	require.NoError(t, s.Delete(ctx, "tags[0]"))

	all, err = s.All(ctx)
	require.NoError(t, err)
	assert.Equal(t, map[string]any{
		"db.host.name": "n",
		"members":      map[string]any{"m2": map[string]any{"address": "a"}},
	}, all)
	assert.ElementsMatch(t, []string{"db", "members"}, names())

	require.NoError(t, s.Delete(ctx, "db"))
	require.NoError(t, s.Delete(ctx, "members"))
	assert.Empty(t, names())

	for _, k := range []string{"", ".a", "a.", "a..b", "a[b", "a]b", `a["b]`} {
		require.Error(t, s.Set(ctx, k, "v"), k)
		require.Error(t, s.Delete(ctx, k), k)
	}
}

// TestLoad: the storage as a source of config.Load.
func TestLoad(t *testing.T) {
	ctx := t.Context()
	s, _ := newStorage(t)

	require.NoError(t, s.Set(ctx, "port", 9000))
	require.NoError(t, s.Set(ctx, "ratio", 0.25))
	require.NoError(t, s.Set(ctx, "timeout", time.Minute))
	require.NoError(t, s.Set(ctx, "tags", []string{"a", "b"}))
	require.NoError(t, s.Set(ctx, "members[m1]", member{Address: "a1", Weight: 3}))
	require.NoError(t, s.Set(ctx, "secret", "s")) // not loaded

	cfg, _, err := config.Load[*boltConfig](config.WithStorage(s))
	require.NoError(t, err)

	assert.Equal(t, &boltConfig{
		Host:    "localhost",
		Port:    9000,
		Ratio:   0.25,
		Timeout: time.Minute,
		Tags:    []string{"a", "b"},
		Members: map[string]*member{"m1": {Address: "a1", Weight: 3}},
	}, cfg)
}

// TestNewConfigStorage: a typed config, saved to the database and loaded
// again from it.
func TestNewConfigStorage(t *testing.T) {
	ctx := t.Context()
	db, path := openDB(t)

	s, err := bolt.NewConfigStorage[*boltConfig](ctx, db, "app")
	require.NoError(t, err)
	assert.Zero(t, s.Config().Port, "no defaults")

	require.NoError(t, s.Set(ctx, "host", "h"))
	require.NoError(t, s.Set(ctx, "port", 9000))
	require.NoError(t, s.Set(ctx, "debug", true))
	require.NoError(t, s.Set(ctx, "timeout", "3s"))
	require.NoError(t, s.Set(ctx, "tags", []string{"a"}))
	require.NoError(t, s.Set(ctx, "labels[team]", "core"))
	require.NoError(t, s.Set(ctx, "members[m1]", &member{Address: "a1", Weight: 2}))
	require.NoError(t, s.Set(ctx, "secret", "s"))
	require.NoError(t, s.Save(ctx))

	require.NoError(t, db.Close())
	db = reopen(t, path)

	s2, err := bolt.NewConfigStorage[*boltConfig](ctx, db, "app")
	require.NoError(t, err)

	assert.Equal(t, &boltConfig{
		Host:    "h",
		Port:    9000,
		Debug:   true,
		Timeout: 3 * time.Second,
		Tags:    []string{"a"},
		Labels:  map[string]string{"team": "core"},
		Members: map[string]*member{"m1": {Address: "a1", Weight: 2}},
	}, s2.Config())

	// the empty map Save writes for a deleted entry replaces its bucket
	require.NoError(t, s2.Delete(ctx, "labels[team]"))
	require.NoError(t, s2.Save(ctx))
	require.NoError(t, s2.Load(ctx))
	assert.Empty(t, s2.Config().Labels)

	// a whole list or map set in the bucket
	raw, err := bolt.New(db, "app")
	require.NoError(t, err)
	require.NoError(t, raw.Set(ctx, "tags", []string{"x", "y"})) // replaces tags[0]
	require.NoError(t, raw.Set(ctx, "members[m2]", member{Address: "a2", Weight: 1}))
	require.NoError(t, s2.Load(ctx))
	assert.Equal(t, []string{"x", "y"}, s2.Config().Tags)
	assert.Equal(t, &member{Address: "a2", Weight: 1}, s2.Config().Members["m2"])

	require.NoError(t, raw.Set(ctx, "labels", []string{"not", "a", "map"}))
	require.ErrorContains(t, s2.Load(ctx), "labels: can't set a []interface {} to a map[string]string")

	// another bucket is another config
	s3, err := bolt.NewConfigStorage[*boltConfig](ctx, db, "other")
	require.NoError(t, err)
	assert.Empty(t, s3.Config().Host)

	_, err = bolt.NewConfigStorage[*boltConfig](ctx, db, "")
	require.Error(t, err)
}

// TestReadOnly: a read-only database without the bucket has no values, and
// can't be changed.
func TestReadOnly(t *testing.T) {
	ctx := t.Context()
	db, path := openDB(t)
	require.NoError(t, db.Close())

	db = reopen(t, path, func(o *bbolt.Options) { o.ReadOnly = true })

	s, err := bolt.New(db, "config")
	require.NoError(t, err)

	all, err := s.All(ctx)
	require.NoError(t, err)
	assert.Empty(t, all)

	_, err = s.Get(ctx, "host")
	require.ErrorIs(t, err, bolt.ErrNotFound)
	require.Error(t, s.Set(ctx, "host", "h"))
	require.Error(t, s.Delete(ctx, "host"))
}

func TestErrors(t *testing.T) {
	s, db := newStorage(t)

	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	_, err := s.All(ctx)
	require.ErrorIs(t, err, context.Canceled)
	_, err = s.Get(ctx, "host")
	require.ErrorIs(t, err, context.Canceled)
	require.ErrorIs(t, s.Set(ctx, "host", "h"), context.Canceled)
	require.ErrorIs(t, s.Delete(ctx, "host"), context.Canceled)

	// a value that isn't JSON, and an empty nested bucket, which has none
	require.NoError(t, db.Update(func(tx *bbolt.Tx) error {
		b := tx.Bucket([]byte("config"))
		if _, err := b.CreateBucket([]byte("nested")); err != nil {
			return err
		}

		return b.Put([]byte("bad"), []byte("{"))
	}))

	_, err = s.All(t.Context())
	require.ErrorContains(t, err, "bad")
	_, err = s.Get(t.Context(), "bad")
	require.Error(t, err)

	_, err = storage.NewConfigStorage[*boltConfig](t.Context(), s)
	require.Error(t, err)
}
