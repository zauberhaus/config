// Copyright 2026 Zauberhaus
// Licensed to Zauberhaus under one or more agreements.
// Zauberhaus licenses this file to you under the Apache 2.0 License.
// See the LICENSE file in the project root for more information.

// Package bolt provides a types.Storage in a bucket of a bolt database
// (go.etcd.io/bbolt), and a storage.ConfigStorage on top of it.
package bolt

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	bolt "go.etcd.io/bbolt"
	"go.yaml.in/yaml/v3"

	"github.com/zauberhaus/config/pkg/storage"
	"github.com/zauberhaus/config/pkg/types"
)

// ErrNotFound is returned by Get for a missing key.
var ErrNotFound = errors.New("key not found")

// Storage is a types.Storage in a bolt bucket: one JSON encoded entry
// per key.
type Storage struct {
	db     *bolt.DB
	bucket []byte
}

var _ types.Storage = (*Storage)(nil)

// New returns the storage of bucket in db, creating the bucket unless db is
// read-only. The caller opens and closes db.
func New(db *bolt.DB, bucket string) (*Storage, error) {
	if db == nil {
		return nil, errors.New("bolt: no database")
	}

	if bucket == "" {
		return nil, errors.New("bolt: no bucket")
	}

	s := &Storage{db: db, bucket: []byte(bucket)}

	if !db.IsReadOnly() {
		err := db.Update(func(tx *bolt.Tx) error {
			_, err := tx.CreateBucketIfNotExists(s.bucket)
			return err
		})
		if err != nil {
			return nil, fmt.Errorf("bolt: bucket %s: %w", bucket, err)
		}
	}

	return s, nil
}

// NewConfigStorage loads a config of type T from the bucket of db.
// Save writes it back to the bucket.
func NewConfigStorage[P ~*T, T any](ctx context.Context, db *bolt.DB, bucket string) (storage.ConfigStorage[P, T], error) {
	s, err := New(db, bucket)
	if err != nil {
		return nil, err
	}

	return storage.NewConfigStorage[P](ctx, s)
}

// All returns the values by key, as JSON decodes them; numbers are int64 or
// float64. The keys are joined from the names of the nested buckets.
func (s *Storage) All(ctx context.Context) (map[string]any, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	all := map[string]any{}

	err := s.db.View(func(tx *bolt.Tx) error {
		b := tx.Bucket(s.bucket)
		if b == nil {
			return nil
		}

		return collect(b, "", all)
	})
	if err != nil {
		return nil, err
	}

	return all, nil
}

// collect adds the entries of b and its nested buckets to all, with their
// keys below prefix.
func collect(b *bolt.Bucket, prefix string, all map[string]any) error {
	return b.ForEach(func(k []byte, v []byte) error {
		key := join(prefix, string(k))

		if v == nil {
			return collect(b.Bucket(k), key, all)
		}

		val, err := decode(v)
		if err != nil {
			return fmt.Errorf("bolt: %q: %w", key, err)
		}

		all[key] = val

		return nil
	})
}

// Get returns the value of key, or an error wrapping ErrNotFound. A key
// with values below it, a bucket, isn't a value.
func (s *Storage) Get(ctx context.Context, key string) (any, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	var val any

	err := s.db.View(func(tx *bolt.Tx) error {
		var data []byte

		if b, name := parent(tx.Bucket(s.bucket), segments(key)); b != nil {
			data = b.Get(name)
		}

		if data == nil {
			return fmt.Errorf("bolt: %q: %w", key, ErrNotFound)
		}

		v, err := decode(data)
		if err != nil {
			return fmt.Errorf("bolt: %q: %w", key, err)
		}

		val = v

		return nil
	})

	return val, err
}

// Set stores val at key, encoded like a config file would hold it: structs
// by their yaml tags, a time.Duration as a string (1m0s). Each part of key
// but the last is a nested bucket (db.host: bucket db, entry host). The
// value replaces the values below key, and a value on the way to it.
func (s *Storage) Set(ctx context.Context, key string, val any) error {
	if err := ctx.Err(); err != nil {
		return err
	}

	segs := segments(key)
	if len(segs) == 0 {
		return fmt.Errorf("bolt: invalid key %q", key)
	}

	data, err := encode(val)
	if err != nil {
		return fmt.Errorf("bolt: %q: %w", key, err)
	}

	return s.db.Update(func(tx *bolt.Tx) error {
		b, err := tx.CreateBucketIfNotExists(s.bucket)
		if err != nil {
			return err
		}

		for _, seg := range segs[:len(segs)-1] {
			if b, err = bucket(b, []byte(seg)); err != nil {
				return fmt.Errorf("bolt: %q: %w", key, err)
			}
		}

		name := []byte(segs[len(segs)-1])
		if err := remove(b, name); err != nil {
			return err
		}

		return b.Put(name, data)
	})
}

// Delete removes key and the values below it (key.name, key[0], key[name]),
// and the buckets that leaves empty. A missing key is no error.
func (s *Storage) Delete(ctx context.Context, key string) error {
	if err := ctx.Err(); err != nil {
		return err
	}

	segs := segments(key)
	if len(segs) == 0 {
		return fmt.Errorf("bolt: invalid key %q", key)
	}

	return s.db.Update(func(tx *bolt.Tx) error {
		path := []*bolt.Bucket{tx.Bucket(s.bucket)}

		for _, seg := range segs[:len(segs)-1] {
			b := path[len(path)-1]
			if b == nil {
				return nil
			}

			path = append(path, b.Bucket([]byte(seg)))
		}

		if path[len(path)-1] == nil {
			return nil
		}

		if err := remove(path[len(path)-1], []byte(segs[len(segs)-1])); err != nil {
			return err
		}

		// the buckets left empty, but the storage's own
		for i := len(path) - 1; i > 0; i-- {
			if k, _ := path[i].Cursor().First(); k != nil {
				break
			}

			if err := path[i-1].DeleteBucket([]byte(segs[i-1])); err != nil {
				return err
			}
		}

		return nil
	})
}

// parent returns the bucket of the last of segs, and its name in it; nil if
// a bucket on the way is missing.
func parent(b *bolt.Bucket, segs []string) (*bolt.Bucket, []byte) {
	if len(segs) == 0 {
		return nil, nil
	}

	for _, seg := range segs[:len(segs)-1] {
		if b == nil {
			return nil, nil
		}

		b = b.Bucket([]byte(seg))
	}

	return b, []byte(segs[len(segs)-1])
}

// bucket returns the nested bucket name of b, creating it, and replacing a
// value of that name.
func bucket(b *bolt.Bucket, name []byte) (*bolt.Bucket, error) {
	if nb := b.Bucket(name); nb != nil {
		return nb, nil
	}

	if b.Get(name) != nil {
		if err := b.Delete(name); err != nil {
			return nil, err
		}
	}

	return b.CreateBucket(name)
}

// remove removes the value or the nested bucket name from b, if it has it.
func remove(b *bolt.Bucket, name []byte) error {
	if b.Bucket(name) != nil {
		return b.DeleteBucket(name)
	}

	return b.Delete(name)
}

// segments splits key into the names of its buckets and its entry: a field
// is its name, a key or an index keeps its brackets (users[bob] is users and
// [bob]). Nil for a key that isn't valid.
func segments(key string) []string {
	var (
		segs  []string
		start int
		depth int
		quote rune
	)

	for i, r := range key {
		switch {
		case quote != 0:
			if r == quote {
				quote = 0
			}
		case depth > 0 && (r == '"' || r == '\'') && key[i-1] == '[':
			quote = r
		case r == '[':
			if depth == 0 && i > start {
				segs = append(segs, key[start:i])
				start = i
			}

			depth++
		case r == ']':
			if depth--; depth < 0 {
				return nil
			}

			if depth == 0 {
				segs = append(segs, key[start:i+1])
				start = i + 1
			}
		case r == '.' && depth == 0:
			if i > start {
				segs = append(segs, key[start:i])
			} else if i == 0 || key[i-1] != ']' {
				return nil // an empty field name
			}

			start = i + 1
		}
	}

	if depth != 0 || quote != 0 {
		return nil
	}

	if start < len(key) {
		segs = append(segs, key[start:])
	} else if strings.HasSuffix(key, ".") {
		return nil
	}

	return segs
}

// join appends the bucket or entry name to the key prefix.
func join(prefix string, name string) string {
	if prefix == "" || strings.HasPrefix(name, "[") {
		return prefix + name
	}

	return prefix + "." + name
}

// encode encodes val as JSON, through YAML.
func encode(val any) (data []byte, err error) {
	defer func() {
		// yaml.Marshal panics for a type it can't encode, such as a chan
		if r := recover(); r != nil {
			data, err = nil, fmt.Errorf("can't encode a %T: %v", val, r)
		}
	}()

	y, err := yaml.Marshal(val)
	if err != nil {
		return nil, err
	}

	var v any
	if err := yaml.Unmarshal(y, &v); err != nil {
		return nil, err
	}

	return json.Marshal(v)
}

// decode decodes a JSON value, with numbers as int64 or float64.
func decode(data []byte) (any, error) {
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()

	var v any
	if err := dec.Decode(&v); err != nil {
		return nil, err
	}

	return numbers(v), nil
}

// numbers replaces the json.Numbers in v with int64 or float64 values.
func numbers(v any) any {
	switch v := v.(type) {
	case json.Number:
		if i, err := v.Int64(); err == nil {
			return i
		}

		f, _ := v.Float64()

		return f
	case []any:
		for i := range v {
			v[i] = numbers(v[i])
		}
	case map[string]any:
		for k := range v {
			v[k] = numbers(v[k])
		}
	}

	return v
}
