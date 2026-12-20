// Copyright 2026 Zauberhaus
// Licensed to Zauberhaus under one or more agreements.
// Zauberhaus licenses this file to you under the Apache 2.0 License.
// See the LICENSE file in the project root for more information.

package main

import (
	"context"
	"fmt"
	"maps"
	"os"
	"slices"
	"time"

	"github.com/spf13/cobra"
	bbolt "go.etcd.io/bbolt"

	"github.com/zauberhaus/config"
	"github.com/zauberhaus/config/pkg/storage"
	"github.com/zauberhaus/config/pkg/storage/bolt"
)

type Settings struct {
	Host  string            `yaml:"host" default:"localhost"`
	Port  int               `yaml:"port" default:"8080"`
	Tags  []string          `yaml:"tags"`
	Users map[string]string `yaml:"users"`
}

func main() {
	if err := rootCmd().ExecuteContext(context.Background()); err != nil {
		os.Exit(1)
	}
}

// rootCmd returns the command with its subcommands show, set and delete.
func rootCmd() *cobra.Command {
	var path, bucket string

	cmd := &cobra.Command{
		Use:          "bolt-storage",
		Short:        "Settings kept in a bucket of a bolt database",
		SilenceUsage: true,
	}

	cmd.CompletionOptions.DisableDefaultCmd = true

	cmd.PersistentFlags().StringVarP(&path, "db", "d", "settings.db", "bolt database")
	cmd.PersistentFlags().StringVarP(&bucket, "bucket", "b", "settings", "bucket of the settings")

	// withStorages opens the database, runs fn with both storages and shows
	// the settings.
	withStorages := func(fn func(ctx context.Context, st *bolt.Storage, cs storage.ConfigStorage[*Settings, Settings]) error) func(*cobra.Command, []string) error {
		return func(cmd *cobra.Command, _ []string) error {
			ctx := cmd.Context()

			db, err := bbolt.Open(path, 0o600, &bbolt.Options{Timeout: time.Second})
			if err != nil {
				return err
			}
			defer func() { _ = db.Close() }()

			// the plain storage: the entries of the bucket
			st, err := bolt.New(db, bucket)
			if err != nil {
				return err
			}

			// the typed config on top of it
			cs, err := bolt.NewConfigStorage[*Settings](ctx, db, bucket)
			if err != nil {
				return err
			}

			if err := fn(ctx, st, cs); err != nil {
				return err
			}

			return show(ctx, st)
		}
	}

	cmd.AddCommand(
		&cobra.Command{
			Use:   "show",
			Short: "Show the settings and the entries of the bucket",
			Args:  cobra.NoArgs,
			RunE: withStorages(func(context.Context, *bolt.Storage, storage.ConfigStorage[*Settings, Settings]) error {
				return nil
			}),
		},
		&cobra.Command{
			Use:   "set KEY VALUE",
			Short: "Set a setting",
			Args:  cobra.ExactArgs(2),
			RunE: func(cmd *cobra.Command, args []string) error {
				return withStorages(func(ctx context.Context, st *bolt.Storage, cs storage.ConfigStorage[*Settings, Settings]) error {
					return set(ctx, st, cs, args[0], args[1])
				})(cmd, args)
			},
		},
		&cobra.Command{
			Use:   "delete KEY",
			Short: "Delete a setting, which gets its default again",
			Args:  cobra.ExactArgs(1),
			RunE: func(cmd *cobra.Command, args []string) error {
				return withStorages(func(ctx context.Context, st *bolt.Storage, _ storage.ConfigStorage[*Settings, Settings]) error {
					// removed from the bucket, with the keys below it
					return st.Delete(ctx, args[0])
				})(cmd, args)
			},
		},
	)

	return cmd
}

// set parses val with the config storage and writes only key to the bucket.
// Save would write every setting, missing ones as zero values that override
// the defaults.
func set(ctx context.Context, st *bolt.Storage, cs storage.ConfigStorage[*Settings, Settings], key, val string) error {
	if err := cs.Set(ctx, key, val); err != nil {
		return err
	}

	v, err := cs.Get(ctx, key)
	if err != nil {
		return err
	}

	return st.Set(ctx, key, v)
}

// show prints the config as the app loads it (with defaults and APP_*
// variables) and the bucket entries.
func show(ctx context.Context, st *bolt.Storage) error {
	cfg, _, err := config.Load[*Settings](config.WithName("app"), config.WithStorage(st))
	if err != nil {
		return err
	}

	fmt.Printf("host:  %s\nport:  %d\ntags:  %v\nusers: %v\n", cfg.Host, cfg.Port, cfg.Tags, cfg.Users)

	all, err := st.All(ctx)
	if err != nil {
		return err
	}

	fmt.Println("\n--- bucket")

	for _, k := range slices.Sorted(maps.Keys(all)) {
		fmt.Printf("%s = %v\n", k, all[k])
	}

	return nil
}
