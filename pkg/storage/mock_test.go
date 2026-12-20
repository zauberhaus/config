// Copyright 2026 Zauberhaus
// Licensed to Zauberhaus under one or more agreements.
// Zauberhaus licenses this file to you under the Apache 2.0 License.
// See the LICENSE file in the project root for more information.

package storage_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	"github.com/zauberhaus/config/pkg/storage"
)

var (
	_ storage.ConfigStorage[*fileConfig, fileConfig] = (*storage.MockConfigStorage[*fileConfig, fileConfig])(nil)
	_ storage.FileStorage[*fileConfig, fileConfig]   = (*storage.MockFileStorage[*fileConfig, fileConfig])(nil)
)

func TestMockConfigStorage(t *testing.T) {
	ctrl := gomock.NewController(t)
	m := storage.NewMockConfigStorage[*fileConfig](ctrl)

	m.EXPECT().Set(gomock.Any(), "port", 1).Return(nil)
	m.EXPECT().Config().Return(&fileConfig{Port: 9000})

	var cs storage.ConfigStorage[*fileConfig, fileConfig] = m

	require.NoError(t, cs.Set(t.Context(), "port", 1))
	assert.Equal(t, 9000, cs.Config().Port)
}
