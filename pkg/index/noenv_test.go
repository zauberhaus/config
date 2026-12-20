// Copyright 2026 Zauberhaus
// Licensed to Zauberhaus under one or more agreements.
// Zauberhaus licenses this file to you under the Apache 2.0 License.
// See the LICENSE file in the project root for more information.

package index_test

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/zauberhaus/config/pkg/index"
)

type noEnvSink struct {
	Type string `yaml:"type"`
	URL  string `yaml:"url"`
}

type noEnvConfig struct {
	Log struct {
		Level string            `yaml:"level"`
		Sinks []noEnvSink       `yaml:"sinks" flag:"log-sink" env:"-"`
		Tags  map[string]string `env:"-"`
	} `yaml:"log"`
}

// TestNew_NoEnvList: a list or map with env:"-" stays in the index, with
// its flag and its items, but no environment variable name finds it.
func TestNew_NoEnvList(t *testing.T) {
	idx, err := index.New[noEnvConfig](nil)
	require.NoError(t, err)

	byPath := map[string]index.Item{}
	for k, it := range idx {
		byPath[it.Path] = it
		if it.NoEnv {
			assert.True(t, strings.HasPrefix(k, index.NoEnvKey), k)
		}
	}

	sinks, ok := byPath["log.sinks"]
	require.True(t, ok, idx.String())
	assert.True(t, sinks.NoEnv)
	assert.Equal(t, "log-sink", sinks.Flag)
	assert.Equal(t, "log.sinks", sinks.Setting)
	assert.True(t, byPath["log.sinks[].type"].NoEnv)
	assert.Equal(t, "log.sinks[].type", byPath["log.sinks[].type"].Setting)
	assert.True(t, byPath["log.tags"].NoEnv)
	assert.False(t, byPath["log.level"].NoEnv)

	for _, name := range []string{"LOG_SINKS", "LOG_SINKS[0]_TYPE", "LOG_TAGS[A]"} {
		_, ok := idx.Find(name)
		assert.False(t, ok, name)
	}
	p, ok := idx.Find("LOG_LEVEL")
	assert.True(t, ok)
	assert.Equal(t, "log.level", p)
	assert.True(t, idx.PathExists("log.sinks[0].url"))
}
