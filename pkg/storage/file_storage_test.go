// Copyright 2026 Zauberhaus
// Licensed to Zauberhaus under one or more agreements.
// Zauberhaus licenses this file to you under the Apache 2.0 License.
// See the LICENSE file in the project root for more information.
//cspell:words kpechenenko rword

package storage_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/zauberhaus/config"
	"github.com/zauberhaus/config/pkg/source"
	"github.com/zauberhaus/config/pkg/storage"
)

// The storage as a source of config.Load: its values replace the defaults.
func TestLoad_FileStorage(t *testing.T) {
	for name, data := range files {
		t.Run(name, func(t *testing.T) {
			file := write(t, name, data)

			s, err := storage.NewFileStorage[*fileConfig](t.Context(), config.WithFile(file))
			require.NoError(t, err)

			require.NoError(t, s.Set(context.Background(), "port", 9000))

			var src source.Sources
			cfg, _, err := config.Load[*fileConfig](config.WithStorage(s), config.WithSources(&src))
			require.NoError(t, err)

			assert.Equal(t, &fileConfig{
				Host:   "db.example.com",
				Port:   9000,
				Tags:   []string{"a", "b"},
				Labels: map[string]string{"team": "core"},
			}, cfg)

			got, ok := src.Get("port")
			assert.True(t, ok)
			assert.Equal(t, source.Storage, got.Kind)
		})
	}
}
