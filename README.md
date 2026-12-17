# Config

`config` is a Go package designed for flexible and robust application configuration management. It allows applications to load configuration from various sources, including files, environment variables, and command-line flags, with a clear and predictable precedence order.

## Features

-   **Multiple Configuration Sources**: Load settings from YAML and JSON files, environment variables, and command-line flags (primarily via `pflag`).
-   **Structured Configuration**: Map configuration settings directly into Go structs, supporting default values defined via struct tags or set by a function, and a finalizer that derives or checks settings after loading.
-   **Pluggable Storage**: Merge values from any backend (database, key-value store, remote service) by implementing the small `Storage` interface. Typed storages keep a config in memory and save it to a file or another storage.
-   **Configuration Precedence**: A well-defined hierarchy ensures that configuration values are applied consistently.
-   **Showing the Config**: Show the loaded config as YAML or as a list of settings, each value noted with where it comes from (file, storage, environment variable, flag, finalizer or default), with secrets masked.
-   **Listing Environment Variables**: List the variables a config accepts, with the settings they set and their current values.
-   **Easy Integration**: Designed for seamless integration into existing Go applications, with explicit support for [cobra](https://github.com/spf13/cobra) and [pflag](https://github.com/spf13/pflag).

## Installation

To install the `config` package, use `go get`:

```sh
go get github.com/zauberhaus/config
```

## Usage

The `config` package provides a simple API to load configurations. Here's an example using `cobra` to define command-line flags and load configuration:

```go
package main

import (
	"fmt"
	"log"
	"os"

	"github.com/spf13/cobra"
	"github.com/zauberhaus/config"
	"github.com/zauberhaus/config/pkg/flags"
)

type MyConfig struct {
	Host string `default:"localhost"`
	Port int    `default:"3000"`
}

func main() {
	if err := RootCmd().Execute(); err != nil {
		log.Fatal(err)
	}
}

func RootCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "my-app",
		Short: "My application with config",
		RunE: func(cmd *cobra.Command, args []string) error {
			// Bind Cobra flags to the config struct
			flagList := flags.NewFlagList(nil)
			_ = flagList.BindCmdFlag(cmd, "Host", "host")
			_ = flagList.BindCmdFlag(cmd, "Port", "port")

			// Define config options
			o := []config.Option{
				config.WithName("my-app"), // Prefix for environment variables (e.g., MY_APP_HOST)
				config.WithFlags(flagList),
			}

			// Optionally, specify a config file via flag or environment variable
			configFile := os.Getenv("MY_APP_CONFIG_FILE") // Custom env var for config file
			if cmd.Flags().Changed("config") {
				if cfgFile, err := cmd.Flags().GetString("config"); err == nil && cfgFile != "" {
					configFile = cfgFile
				}
			}

			if configFile != "" {
				o = append(o, config.WithFile(configFile))
			}

			// Load the configuration
			cfg, loadedFile, err := config.Load[*MyConfig](o...)
			if err != nil {
				return fmt.Errorf("failed to load configuration: %w", err)
			}

			if loadedFile != "" {
				fmt.Printf("Configuration loaded from: %s\n", loadedFile)
			} else {
				fmt.Println("No configuration file loaded, using defaults and environment variables.")
			}

			fmt.Printf("Host: %s\n", cfg.Host)
			fmt.Printf("Port: %d\n", cfg.Port)

			return nil
		},
	}

	// Define Cobra flags
	cmd.Flags().StringP("host", "H", "", "Specify the host")
	cmd.Flags().IntP("port", "P", 0, "Specify the port")
	cmd.Flags().StringP("config", "c", "", "Path to the configuration file (e.g., config.yaml)")

	return cmd
}
```

For more advanced usage, including integration with `pflag` and `cobra`, refer to the `examples/` directory:
-   [`examples/basic`](./examples/basic/README.md)
-   [`examples/cobra`](./examples/cobra/README.md)
-   [`examples/cobra-autobinding`](./examples/cobra-autobinding/README.md)
-   [`examples/pflags`](./examples/pflags/README.md)
-   [`examples/env-list`](./examples/env-list/README.md): the names of the environment variables
-   [`examples/env-values`](./examples/env-values/README.md): the environment variables with their settings and values
-   [`examples/config-show`](./examples/config-show/README.md): the loaded config, each value with its source

## Config File Lookup

`Load` reads at most one config file:

1.  The file given with `config.WithFile`, or else
2.  the file given with the `--config` flag, or else
3.  the file named by the `<NAME>_CONFIG` environment variable, or else
4.  the first file named `<name>.json`, `<name>.yaml` or `<name>.yml` found in these directories, in this order:
    1.  the directories given with `config.WithPaths`,
    2.  the current working directory, **only** with `config.WithWorkingDir(true)`,
    3.  the home directory.

`<name>` is the name given with `config.WithName`, or `config` without one. `config.WithExtension` and `config.WithExtensions` change the accepted file extensions. A file given with `--config` or the environment variable that exists but has another extension is detected by its content.

**The environment variable** is the name in SNAKE_CASE with `_CONFIG`: `MY_APP_CONFIG` for `my-app`, `myApp` or `MY_APP`. Without `config.WithName` it's `CONFIG`. With a name, a plain `CONFIG` is ignored. `config.ConfigEnv("my-app")` returns the name.

**The `--config` flag** is used if it's passed with `config.WithFlags`, bound to the field path `config`, a string flag, and set to a non-empty value on the command line. A relative path is taken from the working directory. The flag is found by the field it's bound to, not by its name, and `Load` also sets that field, so the config needs a `Config string` field:

```go
type MyConfig struct {
	Config string `yaml:"-" json:"-" storage:"-"` // the file given with --config
	Host   string `yaml:"host"`
}

fs.StringP("config", "c", "", "config file")

fl := flags.NewFlagList(nil)
_ = fl.BindFlag(fs, "config", fs.Lookup("config"))

cfg, file, err := config.Load[*MyConfig](config.WithName("my-app"), config.WithFlags(fl))
```

The variable of the config file only selects the file: it doesn't set a field, although `MY_APP_CONFIG` would otherwise be the environment variable of a field `Config`. So the field only gets the path from `--config`, and `config.Strict` accepts the variable without a `Config` field.

`config.DefaultConfigFile` takes the same options as `Load` and returns the file `Load` would read, without reading it, or `""` if the search finds none:

```go
file, err := config.DefaultConfigFile(config.WithName("my-app"))
```

`config.ConfigPaths` returns the directories of step 4 for the same options, for example to show users where a config file can go:

```go
dirs, err := config.ConfigPaths(config.WithPaths("/etc/my-app"))
```

A search directory that doesn't exist or can't be read is ignored, but `Load` fails if it can't determine the home or working directory, e.g. because `$HOME` isn't set. With `config.SkipPathErrors`, such a directory is skipped too, and `Load` only fails if none of the search directories can be read.

The current working directory isn't searched by default. Otherwise a config file in any directory a tool is run from, such as a freshly cloned repository, would silently change its settings.

### File checks

-   Paths with a `..` element (e.g. `../app.yaml`) are rejected. Dots inside a name (`app..v2.yaml`) are fine.
-   The config file must be a regular file.
-   A file that is writable by others (e.g. mode `0666`) is rejected, unless `config.WithWorldWritable(true)` is set. This check is skipped on Windows.
-   A file found in a search directory may be a symlink, but only to a file inside that directory. A file given with `WithFile`, `--config` or `<NAME>_CONFIG` may point anywhere.

### Values in error messages

Values from environment variables, flags and storage can be secrets, so they are replaced with `***` in error messages, e.g. `env MY_APP_PORT: strconv.ParseInt: parsing "***": invalid syntax`. The original error is still available with `errors.As` as `*errors.Error` from `github.com/zauberhaus/config/pkg/errors`.

### Unknown keys

Keys in a config file that don't match a field are ignored by default, so a misspelt setting silently keeps its default. With `config.StrictFile`, `Load` returns an error instead:

```go
cfg, file, err := config.Load[*Config](config.WithName("my-app"), config.StrictFile)
```

- JSON files are matched by the `json` tags and YAML files by the `yaml` tags. A field with a name such as `allow-clients` needs both tags to work in both formats.
- A YAML file with more than one document is rejected, because only the first one is read. An empty document, such as after a trailing `---`, is accepted.
- Types with their own `UnmarshalJSON` or `UnmarshalYAML` method have to check their keys themselves.
- Environment variables are not affected. Use `config.Strict` to reject unknown ones.

## Configuration Precedence

When multiple configuration sources are defined, `config` resolves values based on a strict order of precedence, from lowest to highest:

1.  **Default values in the struct**: Values specified using the `default:"value"` struct tag, then those set by the function passed with [`config.WithDefaults`](#computed-defaults). An invalid default (e.g. `default:"abc"` on an `int`) makes `Load` return an error.
2.  **Configuration files**: Settings loaded from YAML or JSON files (e.g., `config.yaml`, `app.json`).
3.  **Storage**: Values returned by a custom [`Storage`](#custom-storage) passed with `config.WithStorage`.
4.  **Environment variables**: Values provided via environment variables (e.g., `MY_APP_HOST`, `MY_APP_PORT`).
5.  **Command-line flags**: Values passed as command-line arguments (e.g., `--host`, `-P`) and bound one by one with `flags.NewFlagList` and `BindCmdFlag`, or all at once by name with `flags.FromCommand(cmd, idx)`: every flag whose name matches a field (`--host` → `Host`, `--sub-name` → `Sub.Name`) is bound, other flags are skipped. A `flag` tag overrides the name: with `flag:"addr"` only `--addr` sets the field, with `flag:"-"` no flag is bound to it by name. A custom `pflag.Value` (e.g. an enum registered with `cmd.Flags().Var`) whose variable has the type of the field sets the field directly; otherwise its `String()` is parsed into the field.

A function passed with [`config.WithFinalizer`](#finalizer) runs last, on the result.

This order ensures that command-line flags always override environment variables, which in turn override storage and configuration file settings, and finally, struct defaults provide a baseline.

To find out which source a setting finally came from, pass `config.WithSources`; see [Showing the config](#showing-the-config).

### Computed defaults

For defaults a `default` tag can't express (a slice of structs, a value known only at run time), pass a function with `config.WithDefaults`. It gets the pointer to the config after the `default` tags are applied, so it can read them, and before the config file, storage, environment variables and flags, which override what it sets. `defaults.NewSetter` makes the function from one of the config's type; if it gets a config of another type, it returns an error, which `Load` returns:

```go
import "github.com/zauberhaus/config/pkg/defaults"

type MyConfig struct {
	Host string `default:"localhost"`
	Port int    `default:"8080"`
	URL  string
	Dir  string
}

cfg, _, err := config.Load[*MyConfig](
	config.WithName("my-app"),
	config.WithDefaults(defaults.NewSetter(func(c *MyConfig) error {
		dir, err := os.UserCacheDir()
		if err != nil {
			return err
		}

		c.Dir = filepath.Join(dir, "my-app")

		return nil
	})),
)
```

An error it returns is returned by `Load`. `Load` can call it more than once, each time on a new config, so it must not have side effects. Fields tagged `storage:"-"` keep the value it sets. Like `default` tags, the settings it sets have no source in `config.WithSources`; pass the same function to `view.WithDefaults` to mark them as defaults when [showing the config](#showing-the-config). A value it derives from another setting is derived from that setting's default: to follow a value a file, variable or flag sets, derive it in the [finalizer](#finalizer).

### Finalizer

To derive settings from the final values or to check them, pass a function with `config.WithFinalizer`. It runs once, after the flags, on the config `Load` returns; an error it returns is returned by `Load`:

```go
cfg, _, err := config.Load[*MyConfig](
	config.WithName("my-app"),
	config.WithFinalizer(defaults.NewSetter(func(c *MyConfig) error {
		if c.Port < 1 || c.Port > 65535 {
			return fmt.Errorf("invalid port: %d", c.Port)
		}

		if c.URL == "" {
			c.URL = fmt.Sprintf("http://%s:%d", c.Host, c.Port) // from the final host and port
		}

		return nil
	})),
)
```

With `config.WithSources`, the settings it changes are recorded with the source `finalizer`: a value it sets to the value it already had keeps its source, and a list whose length it changes is recorded as a whole.

### Callbacks

`env.Set` and `flags.SetFlags`, which `Load` uses for environment variables and flags, can report each value they apply with `env.WithCallback` and `flags.WithCallback`. The callback gets the field path that was set (lower-case field names, map keys and indexes in brackets) and the name of the variable or flag, as it was given. It is only called after the value was set successfully, in the order the values are applied:

```go
_, err := env.Set(cfg, env.WithName("my-app"), env.WithCallback(func(path, name string) {
	log.Printf("%s set by %s", path, name) // port set by MY_APP_PORT, tags[TEAM] set by MY_APP_TAGS[Team]
}))

err = flags.SetFlags(cfg, fl, flags.WithCallback(func(path, flag string) {
	log.Printf("%s set by --%s", path, flag) // only the flags that were given
}))
```

With `Load`, use `config.WithSources` instead: it is built on these callbacks.

## Environment Variables

Environment variable names are built from the name given with `config.WithName` and the field names of the config struct:

-   The name is the prefix: `my-app` → `MY_APP_`. Without a name, there is no prefix.
-   Field names are converted to SNAKE_CASE and joined with `_`: `Server.ListenAddress` → `MY_APP_SERVER_LISTEN_ADDRESS`.
-   `env:"NAME"` replaces the field name: ``Database Database `env:"DB"` `` → `MY_APP_DB_HOST`.
-   `env:"-"` adds no name for the field itself, its fields are added to the parent: `MY_APP_HOST` instead of `MY_APP_COMMON_HOST`.
-   `env:"--"` excludes the field and everything below it.
-   Two fields with the same name (e.g. `Host` and a `Host` field of an `env:"-"` struct) make `Load` return an error.
-   Slice and map elements use an index or key in brackets: `MY_APP_ENDPOINTS[0]_NAME`, `MY_APP_LABELS[team]`. Map keys are lowercased.
-   `MY_APP_CONFIG` (`config.ConfigEnv`) is reserved for the [config file](#config-file-lookup): it doesn't set a field named `Config`. With `env.Set` directly, `env.WithIgnore` skips variables like this.

### Listing environment variables

`env.List` returns all environment variables a config struct accepts, with the current value of the ones that are set. Slices and maps are listed with a `[]` placeholder.

```go
import "github.com/zauberhaus/config/pkg/env"

vars, err := env.List(MyConfig{}, env.WithName("my-app"))
if err != nil {
	return err
}

for _, k := range slices.Sorted(maps.Keys(vars)) {
	fmt.Printf("%s=%s\n", k, vars[k])
}
```

To get only the names, without reading the environment, use the index. `idx.String()` also shows the config path and type for each name.

```go
import "github.com/zauberhaus/config/pkg/index"

idx, err := index.New[MyConfig](nil)
if err != nil {
	return err
}

prefix := env.Prefix("my-app") // MY_APP_
for _, k := range idx.Keys() {
	fmt.Println(prefix + k)
}
```

If you use `config.WithReplacer`, pass the same map to `index.New` or `env.WithReplacer`, so the listed names match the ones `Load` reads. See [`examples/env-list`](./examples/env-list/README.md) for a complete example.

`env.Values` lists them for display: one entry per variable, with `[NAME]` or `[N]` for map keys and list indexes, the config file setting it sets (by the `yaml` tags), and the values of those that are set. A list or map of values has an entry for the whole value (`MY_APP_HOSTS=a,b`) and one for its items (`MY_APP_HOSTS[N]`); a struct, or a list or map of structs, has none of its own, only its fields. It takes the options of `env.Set`, so it reports exactly the variables `Load` applies. `env.WithMask` hides secrets.

```go
vars, err := env.Values(&MyConfig{}, env.WithName("my-app"),
	env.WithMask(func(setting, value string) string {
		if strings.HasSuffix(setting, ".token") {
			return "(set)"
		}
		return value
	}))
// {Name: "MY_APP_SINKS[N]_TOKEN", Setting: "sinks[N].token", Value: "0=(set)", Set: true}, ...
```

See [`examples/env-values`](./examples/env-values/README.md) for a complete example.

## Showing the config

`pkg/view` shows a loaded config as YAML or as a flat list of settings, for a command like `my-app config show`. With `config.WithSources`, `Load` records where each setting comes from, and `view.WithSources` notes it on every value, so nothing about defaults or variables has to be repeated by hand:

```go
import (
	"github.com/zauberhaus/config/pkg/source"
	"github.com/zauberhaus/config/pkg/view"
)

var src source.Sources
cfg, _, err := config.Load[*MyConfig](config.WithName("my-app"), config.WithFlags(fl), config.WithSources(&src))
if err != nil {
	return err
}

v, err := view.New(cfg, view.WithSources(&src))
if err != nil {
	return err
}

data, err := v.YAML()
// host: example.com # file
// port: 9000        # env MY_APP_PORT
// debug: true       # flag --debug
// url: http://h:80  # finalizer
// store: ""         # not set
// log:
//   level: info     # default
list := v.Settings() // []view.Setting{{Key: "host", Value: "example.com", Note: "file"}, ...}
```

The comments are aligned in one column (lines longer than `view.MaxCommentColumn` keep theirs after one space). A value no source set is noted `default`, or `not set` if it is null, `""` or empty. When more than one source sets a setting, the last one applied wins, as in [Configuration Precedence](#configuration-precedence); a whole list set by a variable (`MY_APP_TAGS=a,b`) replaces the items the file set. An empty mapping in the file (`p2: {}`) doesn't count as setting what is below it. `source.Sources` can also be read directly: `src.Get("log.level")` returns the source of a setting, `src.Keys()` all the settings recorded. Without sources, `view.WithDefaults(setter)` marks the values equal to their default instead: that of the `default` tag, then of `setter` (pass the one given to `config.WithDefaults`, or `nil`).

Rules of the application go on top. Settings are named by their YAML keys; `*` stands for every key of a mapping or item of a list, and list items can be given as `sinks.0` or `sinks[0]`:

```go
v.Remove("legacy-option", "members.*.name")
v.Prune("members.*")                          // drop empty settings; an empty member shows as {}
v.Mask("log.sinks.*.token", func(string) string { return "(set)" })
v.Default("threshold", len(cfg.Members), "default: all members") // a computed default, only if empty
v.NotSet("tls.cert", "tls.key")
```

See [`examples/config-show`](./examples/config-show/README.md) for a complete example.

## Custom Storage

Use `config.WithStorage` to load values from a source other than a file, such as a database or a key-value store. A storage implements the `types.Storage` interface (`github.com/zauberhaus/config/pkg/types`):

```go
type Storage interface {
	All(ctx context.Context) (map[string]any, error)
	Get(ctx context.Context, key string) (any, error)
	Set(ctx context.Context, key string, val any) error
	Delete(ctx context.Context, key string) error
}
```

`Load` calls `All()` once, with the context given with `config.WithContext` (`context.Background()` without one), and applies every entry to the configuration struct. Keys are field paths with lower-case field names, indexes and map keys in brackets (e.g. `host`, `sub.name`, `tags[0]`, `labels[team]`), and values must be assignable to the target field. `Load` returns an error if `All()` fails, if a key doesn't match a field, or if a value has the wrong type. `Get`, `Set` and `Delete` are not used by `Load`; they are there so the same storage can be used to read, persist and remove individual settings.

```go
type MyConfig struct {
	Host string `default:"localhost"`
	Port int    `default:"3000"`
	Sub  struct {
		Name string
	}
}

// memStorage is a minimal in-memory Storage.
type memStorage map[string]any

func (m memStorage) All(context.Context) (map[string]any, error) { return m, nil }

func (m memStorage) Get(_ context.Context, key string) (any, error) {
	v, ok := m[key]
	if !ok {
		return nil, fmt.Errorf("key not found: %s", key)
	}
	return v, nil
}

func (m memStorage) Set(_ context.Context, key string, val any) error {
	m[key] = val
	return nil
}

func (m memStorage) Delete(_ context.Context, key string) error {
	delete(m, key)
	return nil
}

func main() {
	storage := memStorage{"host": "db.example.com", "sub.name": "from-storage"}

	cfg, _, err := config.Load[*MyConfig](
		config.WithName("my-app"),
		config.WithStorage(storage),
	)
	if err != nil {
		log.Fatal(err)
	}

	fmt.Println(cfg.Host) // db.example.com (environment variables and flags still take precedence)
}
```


### Typed storages

The `storage` package (`github.com/zauberhaus/config/pkg/storage`) has storages that keep a typed config in memory. They implement `storage.ConfigStorage`, a `types.Storage` with two more methods:

```go
type ConfigStorage interface {
	types.Storage

	Load(ctx context.Context) error // load again, dropping unsaved changes
	Save(ctx context.Context) error // write the config back
}
```

`Get`, `Set` and `Delete` work on the config in memory, with the paths `lookup` uses; `Delete` sets a value to its zero value, or removes a map key. `All` returns every value of the config by path, leaving out fields tagged `env:"--"`. Nothing is written until `Save`.

**File storage.** `storage.NewFileStorage` loads a config file with `config.Load` and the options, so defaults apply. A file given with `config.WithFile` has to exist, as for `config.Load`.

If the search finds no file, the storage starts with the defaults and nothing is created until `Save`. It then creates the first default file, with mode `0600`: the config name (`config.WithName`, default `config`) with the first extension (`config.WithExtension` or `config.WithExtensions`, default `.json`), in the first search directory that exists (see `config.ConfigPaths`). A file created there in the meantime isn't overwritten. `Path()` is empty until then. `Save` writes the whole config back to that file, as YAML or JSON by its file type, keeping the file's mode.

```go
import "github.com/zauberhaus/config/pkg/storage"

s, err := storage.NewFileStorage[*MyConfig](ctx, config.WithFile("/var/lib/my-app/settings.yaml"))
if err != nil {
	return err
}

if err := s.Set(ctx, "host", "db.example.com"); err != nil {
	return err
}

err = s.Save(ctx) // writes the file

// the storage as a source of another Load: its values replace the defaults
cfg, _, err := config.Load[*MyConfig](config.WithName("my-app"), config.WithStorage(s))
```

- `Load` runs `config.Load` again, so environment variables or flags in the options end up in the config, and `Save` writes them to the file.
- `Load` checks if the file is writable or, without a file, if `Save` can create the default file. If not, `ReadOnly()` is true and `Save` returns `storage.ErrReadOnly`; `Get`, `Set` and `Delete` still work in memory.
- Comments and the order of keys in the file are not kept.

**Config storage.** `storage.NewConfigStorage` keeps a typed config on top of any other storage: it loads the config from the storage's `All`, and `Save` sets each value of the config in the storage. Defaults are not applied.

```go
s, err := storage.NewConfigStorage[*MyConfig](ctx, backend)
```

`Save` only sets values: keys the config doesn't have any more, such as a removed map entry or list item, stay in the backing storage and come back with the next `Load`.

**Fields that aren't stored.** Tag a field with `storage:"-"` to keep it out of the config file and storages, for example a secret that only comes from an environment variable, or state that's only valid at runtime:

```go
type MyConfig struct {
	Host     string `yaml:"host"`
	Password string `yaml:"password" storage:"-"`
	Runtime  struct {
		Pid int
	} `storage:"-"` // the whole struct
}
```

- `config.Load` doesn't read the field from the config file or from a storage given with `config.WithStorage`, and doesn't record them as its source. It keeps its default, and environment variables and flags still set it.
- `Save` of the file storage doesn't write it: the key is left out of the YAML or JSON file. The config storage doesn't load it from or save it to the backing storage.
- `Set` and `Get` still change and read it in memory, and `All` still returns it (unless it's also tagged `env:"--"`).
- The tag works anywhere in the config, also on fields of list items and map values. A type with its own `MarshalYAML`, `MarshalJSON` or `MarshalText` method is written as it marshals itself.

**Empty settings.** With the option `config.OmitEmpty`, `Save` of the file storage leaves the empty settings out of the file, so that `Load` gives them their defaults again: a zero value (an empty string, `false`, `0`, `null`), an empty list or map, and a struct with nothing else left. A map entry stays, as its key is a setting. Tag a field with `storage:"keepempty"` to keep it when its empty value isn't its default, for example an empty list that turns a default list off:

```go
type MyConfig struct {
	Store string   `yaml:"store" default:"keys"`        // left out when empty: keys again
	Flags []string `yaml:"flags" storage:"keepempty"`   // flags: [] stays
}

s, err := storage.NewFileStorage[*MyConfig](ctx, config.WithFile(path), config.OmitEmpty)
```

Without the option `Save` writes every setting.

**A file to be.** A file given with `config.WithFile` has to exist, unless the option `config.OptionalFile` is given: then `Load` gives the config without it, and `Save` of the file storage creates it, with its directory (mode `0700`; the file `0600`). Use it for an app's own settings file before the first save:

```go
s, err := storage.NewFileStorage[*Settings](ctx, config.WithFile(path), config.OptionalFile)
```

**Read-only fields.** Tag a field with `readonly:"true"` so the config storage can't change it, for example an ID that's assigned once:

```go
type MyConfig struct {
	ID      string `yaml:"id" readonly:"true"`
	Members map[string]struct {
		ID   string `yaml:"id" readonly:"true"`
		Name string `yaml:"name"`
	} `yaml:"members"`
}
```

- `Set` and `Delete` of the config storage return an error wrapping `storage.ErrReadonly` for the field and anything below it, and change nothing. Setting a value above it (e.g. `members[m1]` or `members`) also fails if it would change a read-only value. New entries, such as `members[m2]`, can still be added, and entries can be removed.
- The field is still loaded from and saved to the backing storage. `config.Load`, the file storage, environment variables and flags aren't affected.
- The index marks the field, and everything below it, with `Readonly`. `index.IsReadonly` checks a path.

## License

Copyright 2026 Zauberhaus

Licensed to Zauberhaus under one or more agreements.
Zauberhaus licenses this file to you under the Apache 2.0 License.
See the [LICENSE](LICENSE) file in the project root for more information.