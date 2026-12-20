// Copyright 2026 Zauberhaus
// Licensed to Zauberhaus under one or more agreements.
// Zauberhaus licenses this file to you under the Apache 2.0 License.
// See the LICENSE file in the project root for more information.

package main

import (
	"flag"
	"fmt"
	"log"
	"os"
	"strings"
	"text/tabwriter"

	"github.com/zauberhaus/config/pkg/env"
)

type Member struct {
	Address string `yaml:"address"`
}

type Sink struct {
	Type  string `yaml:"type"`
	Token string `yaml:"token"`
}

type MyConfig struct {
	LogLevel string             `yaml:"log-level" default:"info"`
	Hosts    []string           `yaml:"hosts"`
	Labels   map[string]string  `yaml:"labels"`
	Members  map[string]*Member `yaml:"members"`
	Sinks    []Sink             `yaml:"sinks"`
	Secret   string             `yaml:"-"`
}

// mask hides the tokens, unless they name where the token is
func mask(setting string, value string) string {
	if strings.HasSuffix(setting, ".token") && !strings.HasPrefix(value, "env:") {
		return "(set)"
	}
	return value
}

func main() {
	onlySet := flag.Bool("s", false, "list only the variables that are set")
	flag.Parse()

	vars, err := env.Values(&MyConfig{}, env.WithName("app"), env.WithMask(mask))
	if err != nil {
		log.Fatalf("failed to list environment variables: %v", err)
	}

	w := tabwriter.NewWriter(os.Stdout, 0, 0, 2, ' ', 0)
	if _, err := fmt.Fprintln(w, "VARIABLE\tSETTING\tVALUE"); err != nil {
		log.Fatal(err)
	}

	for _, v := range vars {
		if *onlySet && !v.Set {
			continue
		}

		// a variable with [NAME] or [N] has one value per key or index
		values := strings.Split(v.Value, "\n")
		for i, value := range values {
			name, setting := v.Name, v.Setting
			if i > 0 {
				name, setting = "", ""
			}
			if _, err := fmt.Fprintf(w, "%s\t%s\t%s\n", name, setting, value); err != nil {
				log.Fatal(err)
			}
		}
	}

	if err := w.Flush(); err != nil {
		log.Fatal(err)
	}
}
