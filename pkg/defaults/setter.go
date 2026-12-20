// Copyright 2026 Zauberhaus
// Licensed to Zauberhaus under one or more agreements.
// Zauberhaus licenses this file to you under the Apache 2.0 License.
// See the LICENSE file in the project root for more information.

// Package defaults sets the defaults of a config: the values of its default
// tags, then those of an optional Setter.
package defaults

import (
	"fmt"

	"github.com/creasty/defaults"
)

// Setter is a function applied to p, the pointer to a config, such as one
// given to config.WithDefaults or config.WithFinalizer. NewSetter makes one
// from a function of the config's type.
type Setter func(p any) error

// Set applies the default tags of val, a pointer to a struct, then setter if
// it isn't nil.
func Set(val any, setter ...Setter) error {
	if err := defaults.Set(val); err != nil {
		return err
	}

	for _, s := range setter {
		if s == nil {
			continue
		}

		err := s(val)
		if err != nil {
			return err
		}
	}

	return nil
}

// NewSetter is the Setter that calls fn with p as a P, the pointer to the
// config; nil if fn is nil. The Setter fails if p isn't a P.
func NewSetter[P ~*T, T any](fn func(cfg P) error) Setter {
	if fn == nil {
		return nil
	}

	return func(p any) error {
		cfg, ok := p.(P)
		if !ok {
			return fmt.Errorf("setter: config is %T, not %T", p, *new(P))
		}

		return fn(cfg)
	}
}
