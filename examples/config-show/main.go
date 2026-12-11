// Copyright 2026 Zauberhaus
// Licensed to Zauberhaus under one or more agreements.
// Zauberhaus licenses this file to you under the Apache 2.0 License.
// See the LICENSE file in the project root for more information.

package main

import (
	"fmt"
	"log"
	"os"
	"strings"
	"text/tabwriter"

	"github.com/spf13/pflag"
	"github.com/zauberhaus/config"
	"github.com/zauberhaus/config/pkg/flags"
	"github.com/zauberhaus/config/pkg/source"
	"github.com/zauberhaus/config/pkg/view"
)

type Member struct {
	Address string `yaml:"address"`
	Weight  int    `yaml:"weight"`
}

type Sink struct {
	Type  string `yaml:"type"`
	URL   string `yaml:"url"`
	Token string `yaml:"token"`
}

type MyConfig struct {
	Host      string             `yaml:"host" default:"localhost"`
	Port      int                `yaml:"port" default:"8080"`
	Debug     bool               `yaml:"debug"`
	Store     string             `yaml:"store"`
	Threshold int                `yaml:"threshold"`
	Members   map[string]*Member `yaml:"members"`
	Log       struct {
		Level string `yaml:"level" default:"info"`
		Sinks []Sink `yaml:"sinks"`
	} `yaml:"log"`
	// Legacy is still read, but no longer used: the view leaves it out.
	Legacy string `yaml:"legacy"`
}

func main() {
	pflag.String("host", "", "host name")
	pflag.Int("port", 0, "port number")
	pflag.Bool("debug", false, "debug mode")
	file := pflag.StringP("config", "c", "config.yaml", "config file name")
	list := pflag.BoolP("list", "l", false, "list the settings instead of showing the YAML")
	pflag.Parse()

	fl := flags.NewFlagList(nil)
	for _, f := range []struct{ target, flag string }{{"Host", "host"}, {"Port", "port"}, {"Debug", "debug"}} {
		if err := fl.BindFlag(pflag.CommandLine, f.target, pflag.Lookup(f.flag)); err != nil {
			log.Fatal(err)
		}
	}

	// Load records where each setting comes from
	var src source.Sources

	cfg, configFile, err := config.Load[*MyConfig](
		config.WithName("app"),
		config.WithFile(*file),
		config.WithFlags(fl),
		config.WithSources(&src),
	)
	if err != nil {
		log.Fatalf("failed to load configuration: %v", err)
	}

	// the view notes the sources on the values: file, env, flag, default or not set
	v, err := view.New(cfg, view.WithSources(&src))
	if err != nil {
		log.Fatal(err)
	}

	// the rules of the application
	v.Remove("legacy")
	v.Prune("members.*")
	v.Mask("log.sinks.*.token", func(token string) string {
		if strings.HasPrefix(token, "env:") {
			return token // names where the token is: no secret
		}
		return "(set)"
	})
	if err := v.Default("threshold", len(cfg.Members), "default: all members"); err != nil {
		log.Fatal(err)
	}

	fmt.Printf("# config file: %s\n", configFile)

	if *list {
		w := tabwriter.NewWriter(os.Stdout, 0, 0, 2, ' ', 0)
		if _, err := fmt.Fprintln(w, "SETTING\tVALUE\tSOURCE"); err != nil {
			log.Fatal(err)
		}
		for _, s := range v.Settings() {
			if _, err := fmt.Fprintf(w, "%s\t%s\t%s\n", s.Key, s.Value, s.Note); err != nil {
				log.Fatal(err)
			}
		}
		if err := w.Flush(); err != nil {
			log.Fatal(err)
		}
		return
	}

	data, err := v.YAML()
	if err != nil {
		log.Fatal(err)
	}
	fmt.Print(string(data))
}
