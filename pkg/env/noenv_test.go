// Copyright 2026 Zauberhaus
// Licensed to Zauberhaus under one or more agreements.
// Zauberhaus licenses this file to you under the Apache 2.0 License.
// See the LICENSE file in the project root for more information.

package env_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/zauberhaus/config/pkg/env"
)

type noEnvValues struct {
	Level string
	Sinks []struct{ Type string } `env:"-"`
}

// TestNoEnvList: no variable sets a list with env:"-", nor is listed for it.
func TestNoEnvList(t *testing.T) {
	t.Setenv("NE_LEVEL", "debug")
	t.Setenv("NE_SINKS[0]_TYPE", "file")

	cfg, err := env.Set(&noEnvValues{}, env.WithName("ne"))
	require.NoError(t, err)
	assert.Equal(t, "debug", cfg.Level)
	assert.Empty(t, cfg.Sinks)

	vars, err := env.Values(noEnvValues{}, env.WithName("ne"))
	require.NoError(t, err)
	var names []string
	for _, v := range vars {
		names = append(names, v.Name)
	}
	assert.Equal(t, []string{"NE_LEVEL"}, names)

	list, err := env.List(noEnvValues{}, env.WithName("ne"))
	require.NoError(t, err)
	assert.Equal(t, map[string]string{"NE_LEVEL": "debug"}, list)
}
