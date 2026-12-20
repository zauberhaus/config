// Copyright 2026 Zauberhaus
// Licensed to Zauberhaus under one or more agreements.
// Zauberhaus licenses this file to you under the Apache 2.0 License.
// See the LICENSE file in the project root for more information.

package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/spf13/pflag"
	"github.com/zauberhaus/config"
	"github.com/zauberhaus/config/pkg/defaults"
	"github.com/zauberhaus/config/pkg/storage"
)

type Settings struct {
	Name  string            `yaml:"name" default:"my-app"`
	Port  int               `yaml:"port" default:"8080"`
	Tags  []string          `yaml:"tags"`
	Users map[string]string `yaml:"users"`
	Token string            `yaml:"token" storage:"-"` // only from SETTINGS_TOKEN
}

func main() {
	if err := run(context.Background(), os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, args []string) error {
	fs := pflag.NewFlagSet("file-storage", pflag.ContinueOnError)
	file := fs.StringP("file", "f", "settings.yaml", "settings file")

	fs.Usage = func() {
		fmt.Fprintln(os.Stderr, "usage: file-storage [-f file] show | set KEY VALUE | delete KEY")
		fs.PrintDefaults()
	}

	if err := fs.Parse(args); err != nil {
		return err
	}

	s, err := storage.NewFileStorage[*Settings](ctx,
		config.WithName("settings"), // SETTINGS_PORT, SETTINGS_TOKEN, ...
		config.WithFile(*file),
		config.OptionalFile, // the first set creates the file
		config.WithFinalizer(defaults.NewSetter(func(c *Settings) error {
			if c.Port < 1 || c.Port > 65535 {
				return fmt.Errorf("invalid port: %d", c.Port)
			}

			return nil
		})),
	)
	if err != nil {
		return err
	}

	args = fs.Args()
	if len(args) == 0 {
		fs.Usage()
		return errors.New("no command")
	}

	switch cmd := args[0]; {
	case cmd == "show" && len(args) == 1:
	case cmd == "set" && len(args) == 3:
		err = s.Set(ctx, args[1], args[2]) // the string is parsed into the field
	case cmd == "delete" && len(args) == 2:
		err = s.Delete(ctx, args[1])
	default:
		fs.Usage()
		return fmt.Errorf("invalid command: %s", strings.Join(args, " "))
	}

	switch {
	case errors.Is(err, storage.ErrInvalid):
		return fmt.Errorf("not changed: %w", err)
	case err != nil:
		return err
	}

	show(s)

	return nil
}

// show prints the config, with all its sources, and the file.
func show(s storage.FileStorage[*Settings, Settings]) {
	cfg := s.Config()

	token := "(not set)"
	if cfg.Token != "" {
		token = "(set)"
	}

	fmt.Printf("name:  %s\nport:  %d\ntags:  %v\nusers: %v\ntoken: %s\n", cfg.Name, cfg.Port, cfg.Tags, cfg.Users, token)

	if s.Path() == "" {
		return
	}

	data, err := os.ReadFile(s.Path())
	if err != nil {
		fmt.Printf("\n%s: %v\n", s.Path(), err)
		return
	}

	fmt.Printf("\n--- %s\n%s", s.Path(), data)
}
