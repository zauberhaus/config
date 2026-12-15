// Copyright 2026 Zauberhaus
// Licensed to Zauberhaus under one or more agreements.
// Zauberhaus licenses this file to you under the Apache 2.0 License.
// See the LICENSE file in the project root for more information.

// Package defaults sets the defaults of a config: the values of its default
// tags, then those of an optional Setter.
package defaults

import (
	"github.com/creasty/defaults"
)

// Defaults sets defaults that a default tag can't express. p is the pointer to
// the config, with its default tags applied.
type Defaults func(p any) error

// Set applies the default tags of val, a pointer to a struct, then setter if
// it isn't nil.
func Set(val any, setter Defaults) error {
	if err := defaults.Set(val); err != nil {
		return err
	}

	if setter != nil {
		return setter(val)
	}

	return nil
}
