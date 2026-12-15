// Copyright 2026 Zauberhaus
// Licensed to Zauberhaus under one or more agreements.
// Zauberhaus licenses this file to you under the Apache 2.0 License.
// See the LICENSE file in the project root for more information.

package defaults_test

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/zauberhaus/config/pkg/defaults"
)

type cfg struct {
	Host string `default:"localhost"`
	Port int    `default:"8080"`
	URL  string
}

func TestSet_Tags(t *testing.T) {
	c := &cfg{}
	require.NoError(t, defaults.Set(c, nil))
	assert.Equal(t, &cfg{Host: "localhost", Port: 8080}, c)
}

func TestSet_SetterAfterTags(t *testing.T) {
	c := &cfg{}
	err := defaults.Set(c, func(p any) error {
		c := p.(*cfg)
		c.URL = "http://" + c.Host // sees the tags' values
		c.Port = 9000              // overrides a tag
		return nil
	})
	require.NoError(t, err)
	assert.Equal(t, &cfg{Host: "localhost", Port: 9000, URL: "http://localhost"}, c)
}

func TestSet_SetterError(t *testing.T) {
	err := defaults.Set(&cfg{}, func(any) error { return errors.New("boom") })
	assert.EqualError(t, err, "boom")
}

func TestSet_TagErrorSkipsSetter(t *testing.T) {
	type bad struct {
		N int `default:"x"`
	}

	called := false
	err := defaults.Set(&bad{}, func(any) error {
		called = true
		return nil
	})
	assert.Error(t, err)
	assert.False(t, called)
}

func TestSet_NotAPointer(t *testing.T) {
	called := false
	err := defaults.Set(cfg{}, func(any) error {
		called = true
		return nil
	})
	assert.Error(t, err)
	assert.False(t, called)
}
