// Copyright 2026 Zauberhaus
// Licensed to Zauberhaus under one or more agreements.
// Zauberhaus licenses this file to you under the Apache 2.0 License.
// See the LICENSE file in the project root for more information.

//go:generate go tool mockgen --typed --write_package_comment=false -destination=storage_mock.go -source=$GOFILE -package=$GOPACKAGE

// Package storage has storages for config.WithStorage that keep a typed
// config in memory: Get, Set and Delete change it, Save writes it to where it
// was loaded from and Load loads it again.
package storage

import (
	"context"

	"github.com/zauberhaus/config/pkg/types"
)

// ConfigStorage is a types.Storage that keeps its values in a typed config
// until they are saved.
type ConfigStorage[P ~*T, T any] interface {
	types.Storage

	// Load loads the config again and drops the changes that aren't saved.
	// The config is kept if it fails.
	Load(ctx context.Context) error
	// Save writes the config to where it was loaded from.
	Save(ctx context.Context) error

	Config() P

	ReadOnly() bool
}
