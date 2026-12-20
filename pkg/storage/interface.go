// Copyright 2026 Zauberhaus
// Licensed to Zauberhaus under one or more agreements.
// Zauberhaus licenses this file to you under the Apache 2.0 License.
// See the LICENSE file in the project root for more information.

//go:generate go run github.com/zauberhaus/mockgen@latest --typed --write_package_comment=false -destination=config_storage_mock.go -source=$GOFILE -package=$GOPACKAGE

// Package storage provides typed config storages: the file storage writes
// each change to its file at once, the config storage keeps changes in
// memory until Save.
package storage

import (
	"context"

	"github.com/zauberhaus/config/pkg/types"
)

// ConfigStorage is a types.Storage that keeps its values in a typed config
// until they are saved.
type ConfigStorage[P ~*T, T any] interface {
	types.Storage

	// Load reloads the config, dropping unsaved changes.
	// The config is kept if it fails.
	Load(ctx context.Context) error
	// Save writes the config to where it was loaded from.
	Save(ctx context.Context) error

	Config() P

	ReadOnly() bool
}
