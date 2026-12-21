# Config

`config` loads an application's configuration into a Go struct from defaults, a YAML or JSON file, custom storages, environment variables and command-line flags, in a fixed order of precedence.

## Features

- **Sources**: YAML and JSON files, custom storages, environment variables and command-line flags, applied in a [fixed order](#configuration-precedence) over the defaults.
- **Structs**: settings map directly into Go structs, with defaults from struct tags or a function, and a finalizer that derives or checks settings after loading.
- **Pluggable storage**: merge values from any backend (database, key-value store, remote service) by implementing the small `Storage` interface. Typed storages change a config file setting by setting, or keep a config on top of another storage, such as the included bolt database storage.
- **Showing the config**: as YAML or as a list of settings, each value noted with where it comes from (file, storage, environment variable, flag, finalizer or default), with secrets masked.
- **Listing environment variables**: the variables a config accepts, with the settings they set and their current values.
- **cobra and pflag**: bind [cobra](https://github.com/spf13/cobra) and [pflag](https://github.com/spf13/pflag) flags to fields one by one, or all at once by name.

## Installation

```sh
go get github.com/zauberhaus/config
```

Requires Go 1.27 or later.

## Usage

`config.Load` fills a struct and returns the config file it read, if any. Here with `cobra` flags:

```go
package main

import (
	"fmt"
	"log"

	"github.com/spf13/cobra"
	"github.com/zauberhaus/config"
	"github.com/zauberhaus/config/pkg/flags"
)

type MyConfig struct {
	Config string `yaml:"-" json:"-" storage:"-"` // the file given with --config
	Host   string `default:"localhost"`
	Port   int    `default:"3000"`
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
			// bind the flags to the fields of the config
			fl := flags.NewFlagList(nil)
			for field, flag := range map[string]string{"Config": "config", "Host": "host", "Port": "port"} {
				if err := fl.BindCmdFlag(cmd, field, flag); err != nil {
					return err
				}
			}

			// the file comes from --config, MY_APP_CONFIG or the search;
			// MY_APP_HOST and MY_APP_PORT override it, the flags override those
			cfg, file, err := config.Load[*MyConfig](config.WithName("my-app"), config.WithFlags(fl))
			if err != nil {
				return fmt.Errorf("load config: %w", err)
			}

			if file != "" {
				fmt.Printf("Config file: %s\n", file)
			}

			fmt.Printf("Host: %s\nPort: %d\n", cfg.Host, cfg.Port)

			return nil
		},
	}

	cmd.Flags().StringP("config", "c", "", "config file")
	cmd.Flags().StringP("host", "H", "", "host")
	cmd.Flags().IntP("port", "P", 0, "port")

	return cmd
}
```

More in the `examples/` directory:
- [`examples/basic`](./examples/basic/README.md)
- [`examples/cobra`](./examples/cobra/README.md)
- [`examples/cobra-autobinding`](./examples/cobra-autobinding/README.md)
- [`examples/pflags`](./examples/pflags/README.md)
- [`examples/env-list`](./examples/env-list/README.md): the names of the environment variables
- [`examples/env-values`](./examples/env-values/README.md): the environment variables with their settings and values
- [`examples/config-show`](./examples/config-show/README.md): the loaded config, each value with its source
- [`examples/file-storage`](./examples/file-storage/README.md): a settings command that changes the config file setting by setting
- [`examples/bolt-storage`](./examples/bolt-storage/README.md): settings in a bolt database, changed setting by setting

## Config file lookup

`Load` reads at most one config file:

1. The file given with `config.WithFile`, or else
2. the file given with the `--config` flag, or else
3. the file named by the `<NAME>_CONFIG` environment variable, or else
4. the first file named `<name>.json`, `<name>.yaml` or `<name>.yml` found in these directories, in this order:
   1. the directories given with `config.WithPaths`,
   2. the app folder `<name>` in the user config directory (`os.UserConfigDir`), e.g. `~/.config/my-app` on Linux, `~/Library/Application Support/my-app` on macOS or `%AppData%\my-app` on Windows; only with `config.WithName`,
   3. the current working directory, **only** with `config.WithWorkingDir(true)`,
   4. the home directory.

`<name>` is the name given with `config.WithName`, or `config` without one. `config.WithExtension` and `config.WithExtensions` change the accepted file extensions; in a directory with more than one such file, the first extension in the list wins (`.json` by default). The extension must match exactly: `my-app.YAML` isn't found. A file given with `--config` or the environment variable that exists but has another extension is detected by its content.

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
dirs, err := config.ConfigPaths(config.GetConfigOptions(config.WithPaths("/etc/my-app")))
```

A search directory that doesn't exist or can't be read is ignored, but `Load` fails if it can't determine the app folder, the working or the home directory, e.g. because `$HOME` isn't set. With `config.SkipPathErrors`, such a directory is skipped too, and `Load` only fails if none of the search directories can be read.

The current working directory isn't searched by default. Otherwise a config file in any directory a tool is run from, such as a freshly cloned repository, would silently change its settings.

### File checks

- Paths with a `..` element (e.g. `../app.yaml`) are rejected. Dots inside a name (`app..v2.yaml`) are fine.
- The config file must be a regular file.
- A file that is writable by others (e.g. mode `0666`) is rejected, unless `config.WithWorldWritable(true)` is set. This check is skipped on Windows.
- A file found in a search directory may be a symlink, but only to a file inside that directory. A file given with `WithFile`, `--config` or `<NAME>_CONFIG` may point anywhere.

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

## Configuration precedence

Each source overrides the ones before it:

1. **Default values in the struct**: Values specified using the `default:"value"` struct tag, then those set by the function passed with [`config.WithDefaults`](#computed-defaults). An invalid default (e.g. `default:"abc"` on an `int`) makes `Load` return an error.
2. **Configuration files**: Settings loaded from YAML or JSON files (e.g., `config.yaml`, `app.json`).
3. **Storage**: Values returned by a custom [`Storage`](#custom-storage) passed with `config.WithStorage`.
4. **Environment variables**: Values provided via environment variables (e.g., `MY_APP_HOST`, `MY_APP_PORT`).
5. **Command-line flags**: Values passed as command-line arguments (e.g., `--host`, `-P`), only those given on the command line.

A function passed with [`config.WithFinalizer`](#finalizer) runs last, on the result.

Flags are bound one by one with `flags.NewFlagList` and `BindCmdFlag`, or all at once by name with `flags.FromCommand(cmd, idx)`:

- Every flag whose name matches a field (`--host` → `Host`, `--sub-name` → `Sub.Name`) is bound; other flags are skipped.
- A `flag` tag overrides the name: with `flag:"addr"` only `--addr` sets the field, with `flag:"-"` no flag is bound to it by name.
- A custom `pflag.Value` (e.g. an enum registered with `cmd.Flags().Var`) whose variable has the type of the field sets the field directly; otherwise its `String()` is parsed into the field.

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

## Environment variables

Environment variable names are built from the name given with `config.WithName` and the field names of the config struct:

- The name is the prefix: `my-app` → `MY_APP_`. Without a name, there is no prefix.
- Field names are converted to SNAKE_CASE and joined with `_`: `Server.ListenAddress` → `MY_APP_SERVER_LISTEN_ADDRESS`.
- `env:"NAME"` replaces the field name: ``Database Database `env:"DB"` `` → `MY_APP_DB_HOST`.
- `env:"-"` adds no name for the field itself, its fields are added to the parent: `MY_APP_HOST` instead of `MY_APP_COMMON_HOST`.
- `env:"-"` on a list or map, which can't give its items to the parent, means no environment variables for it and its items; flags and the config file still set it, e.g. a list of log sinks that only `--log-sink` and the file give.
- `env:"--"` excludes the field and everything below it.
- Two fields with the same name (e.g. `Host` and a `Host` field of an `env:"-"` struct) make `Load` return an error.
- Slice and map elements use an index or key in brackets: `MY_APP_ENDPOINTS[0]_NAME`, `MY_APP_LABELS[team]`. Map keys are lowercased.
- `MY_APP_CONFIG` (`config.ConfigEnv`) is reserved for the [config file](#config-file-lookup): it doesn't set a field named `Config`. With `env.Set` directly, `env.WithIgnore` skips variables like this.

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

`env.Values` lists them for display: one entry per variable, with `[NAME]` or `[N]` for map keys and list indexes, the config file setting it sets (by the `yaml` tags), and the values of those that are set. A list or map of values has an entry for the whole value (`MY_APP_HOSTS=a,b`) and one for its items (`MY_APP_HOSTS[N]`); a struct, or a list or map of structs, has none of its own, only its fields. It takes the options of `env.Set`, so it reports exactly the variables `Load` applies. Values of secrets, fields of the types of [`github.com/zauberhaus/secrets`](https://github.com/zauberhaus/secrets) (or any type with a `MarshalSecret` method) and lists and maps of them, are always shown as `*****` (`env.Masked`); `env.WithMask` hides other values.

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

`pkg/view` shows a loaded config as YAML or as a flat list of settings, for a command like `my-app config show`. With `config.WithSources`, `Load` records where each setting comes from, and `view.WithSources` notes it on every value, so nothing about defaults or variables has to be repeated by hand. Secrets of [`github.com/zauberhaus/secrets`](https://github.com/zauberhaus/secrets) show as `*****`, as they marshal; keep a `GuardedSecret` in a pointer field, because only its pointer marshals:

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

- The comments are aligned in one column; lines longer than `view.MaxCommentColumn` keep theirs after one space.
- A value no source set is noted `default`, or `not set` if it is null, `""` or empty.
- When more than one source sets a setting, the last one applied wins, as in [Configuration precedence](#configuration-precedence). A whole list set by a variable (`MY_APP_TAGS=a,b`) replaces the items the file set. An empty mapping in the file (`p2: {}`) doesn't count as setting what is below it.
- `source.Sources` can also be read directly: `src.Get("log.level")` returns the source of a setting, `src.Keys()` all the settings recorded.
- Without sources, `view.WithDefaults(setter)` marks the values equal to their default instead: that of the `default` tag, then of `setter` (pass the one given to `config.WithDefaults`, or `nil`).

Rules of the application go on top. Settings are named by their YAML keys; `*` stands for every key of a mapping or item of a list, and list items can be given as `sinks.0` or `sinks[0]`:

```go
v.Remove("legacy-option", "members.*.name")
v.Prune("members.*")                          // drop empty settings; an empty member shows as {}
v.Mask("log.sinks.*.token", func(string) string { return "(set)" })
v.Default("threshold", len(cfg.Members), "default: all members") // a computed default, only if empty
v.NotSet("tls.cert", "tls.key")
```

See [`examples/config-show`](./examples/config-show/README.md) for a complete example.

## Custom storage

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
	st := memStorage{"host": "db.example.com", "sub.name": "from-storage"}

	cfg, _, err := config.Load[*MyConfig](
		config.WithName("my-app"),
		config.WithStorage(st),
	)
	if err != nil {
		log.Fatal(err)
	}

	fmt.Println(cfg.Host) // db.example.com (environment variables and flags still take precedence)
}
```

### Typed storages

The `storage` package (`github.com/zauberhaus/config/pkg/storage`) has two storages that keep a typed config: the file storage and the config storage. `pkg/storage/bolt` adds a bolt database storage. All of them are `types.Storage`s, so any of them can be passed to `config.WithStorage`. Their `Get`, `Set` and `Delete` take the keys `All` returns, as described above (field names in any case), and `All` leaves out fields tagged `env:"--"`.

**File storage.** `storage.NewFileStorage` loads a config file with `config.Load` and the options, so defaults apply. It has no `Save`: `Set` and `Delete` write each change to the file at once. It implements `storage.FileStorage`:

```go
type FileStorage[P ~*T, T any] interface {
	types.Storage

	Change(ctx context.Context, cfg P, fields ...string) error // several fields, one write
	Load(ctx context.Context) error                            // load again from the file
	Config() P                                                 // a copy of the config
	ReadOnly() bool
	Path() string        // the config file, "" if there is none yet
	DefaultPath() string // the file the first change creates
}
```

```go
import "github.com/zauberhaus/config/pkg/storage"

s, err := storage.NewFileStorage[*MyConfig](ctx, config.WithFile("/var/lib/my-app/settings.yaml"))
if err != nil {
	return err
}

err = s.Set(ctx, "host", "db.example.com") // written to the file
err = s.Delete(ctx, "port")                // removed from the file: the default again

// the storage as a source of another Load: its values replace the defaults
cfg, _, err := config.Load[*MyConfig](config.WithName("my-app"), config.WithStorage(s))
```

- `All`, `Get` and `Config` give the config with all its sources: the file over the defaults, and the environment variables, the flags and the finalizer over the file. A value `Set` writes that an environment variable or a flag sets too isn't the one `Get` then returns.
- The file is edited, not written anew: a change sets the settings it gives a new value and removes those it removes (a map entry). The rest of the file stays as it was, with its comments, the order of its keys and the style of its values, so the defaults, environment variables and flags aren't written into it. New keys go at the end.
- `Delete` removes the settings it changes from the file, so they get their defaults again.
- Before the file is replaced, the config is loaded with the new file and all the options. If that fails (a finalizer that checks the config, say), the file is left as it was, the change is dropped, and the error wraps `storage.ErrInvalid`. Otherwise the file is replaced at once, keeping its mode, and the config is loaded again.
- A file given with `config.WithFile` has to exist, as for `config.Load`, unless the option `config.OptionalFile` is given: then `config.Load` and the storage go on without it, and the first `Set` creates it with its directory (mode `0700`; the file `0600`). Use it for an app's own settings file before the first change.
- If the search finds no file, the storage starts with the defaults and the first `Set` creates the first default file, with mode `0600`: the config name (`config.WithName`, default `config`) with the first YAML extension of `config.WithExtension` or `config.WithExtensions`, or their first one if none is YAML (default `.yaml`), in the first search directory that exists (see `config.ConfigPaths`): the app folder if it exists, else usually the home directory. `Path()` is empty until then; `DefaultPath()` names that file, or is empty if there is no directory to create it in.
- `Change(ctx, cfg, fields...)` writes the given fields of `cfg` with one write, validated together, so a state between them may fail the config (a certificate set before its key, say). A field `cfg` doesn't have, such as a removed map entry, is removed from the file. Without fields, nothing is written. If the config fails with the changes, nothing is written. `Config()` returns a copy, so change that and pass it in:

  ```go
  cfg := s.Config()
  cfg.TLS.Cert, cfg.TLS.Key = "client.crt", "client.key"
  err := s.Change(ctx, cfg, "tls.cert", "tls.key")
  ```

- `Load` loads the config again, with the file as it is now. It checks if the file is writable or, without a file, if the default file can be created. If not, `ReadOnly()` is true and `Set` and `Delete` return `storage.ErrReadOnly`.

See [`examples/file-storage`](./examples/file-storage/README.md) for a complete example.

**Config storage.** `storage.NewConfigStorage` keeps a typed config on top of any other storage: it loads the config from the storage's `All`, and `Save` sets each value of the config in the storage. Defaults are not applied. It implements `storage.ConfigStorage`:

```go
type ConfigStorage[P ~*T, T any] interface {
	types.Storage

	Load(ctx context.Context) error // load again, dropping unsaved changes
	Save(ctx context.Context) error // write the config back
	Config() P
	ReadOnly() bool
}
```

```go
s, err := storage.NewConfigStorage[*MyConfig](ctx, backend)
```

`Get`, `Set` and `Delete` work on the config in memory; `Delete` sets a value to its zero value, or removes a map key. Nothing is written until `Save`, which only sets values: keys the config doesn't have any more, such as a removed map entry or list item, stay in the backing storage and come back with the next `Load`.

A whole list or map the backing storage returns as JSON decodes it (`[]any`, `map[string]any`) is converted to the type of its field through YAML, as a config file sets it.

**Bolt storage.** The package `github.com/zauberhaus/config/pkg/storage/bolt` has a `types.Storage` in a bucket of a [bolt](https://github.com/etcd-io/bbolt) database, and a config storage on top of it. The caller opens and closes the database:

```go
import (
	bbolt "go.etcd.io/bbolt"

	"github.com/zauberhaus/config/pkg/storage/bolt"
)

db, err := bbolt.Open("/var/lib/my-app/config.db", 0o600, &bbolt.Options{Timeout: time.Second})
if err != nil {
	return err
}
defer db.Close()

s, err := bolt.NewConfigStorage[*MyConfig](ctx, db, "config") // storage.ConfigStorage
err = s.Set(ctx, "port", 9000)
err = s.Save(ctx) // one entry per setting: port, tags/[0], labels/[team], ...

// or the plain storage, e.g. as a source of Load
st, err := bolt.New(db, "config")
cfg, _, err := config.Load[*MyConfig](config.WithName("my-app"), config.WithStorage(st))
```

- `New` creates the bucket unless the database is read-only. Each part of a key but the last is a nested bucket, the last an entry: `db.host` is the entry `host` in the bucket `db`, `labels[team]` the entry `[team]` in the bucket `labels` (map keys and indexes keep their brackets). `All` joins the names to keys again. A value is JSON encoded, as YAML encodes it: a struct by its `yaml` tags, a `time.Duration` as `1m0s`. `All` and `Get` return numbers as `int64` or `float64`, lists as `[]any` and maps as `map[string]any`; `Get` of a missing key returns an error wrapping `bolt.ErrNotFound`.
- `Set` replaces the values below its key (`Set("tags", list)` replaces `tags[0]`, ...) and a value on the way to it. `Delete` removes the key and the values below it (`labels` removes the bucket `labels`), and the buckets that leaves empty. The config storage's `Save` doesn't delete keys, only a map or list it empties is replaced as a whole, so to remove one map entry or list item from the database, `Delete` it in the plain storage.
- Each `Set` and `Delete` is a transaction of its own.
- The config storage applies no defaults and its `Save` writes every setting, an empty one too, which then overrides the default when the bucket is a source of `config.Load`. To keep the defaults, write the settings you change one by one, as [`examples/bolt-storage`](./examples/bolt-storage/README.md) does.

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
- `Set` and `Delete` of the file storage return an error wrapping `storage.ErrUnstored` for the field, and for a value above it that would change it; the file isn't changed. The config storage doesn't load it from or save it to the backing storage, but `Set` and `Get` still change and read it in memory.
- `All` still returns it (unless it's also tagged `env:"--"`).
- The tag works anywhere in the config, also on fields of list items and map values.

**Empty settings.** With the option `config.OmitEmpty`, `Set` of the file storage leaves an empty value (`""`, `false`, `0`, `null`, an empty list or map) out of the file when its default is empty too, so the file holds only what differs from the defaults. A struct left empty is removed; a map entry stays, as `{}`, since its key is a setting. An empty value over a non-empty default is written, so `Get` returns what `Set` set. Use `Delete` to reset a setting to its default:

```go
type MyConfig struct {
	Pins  string   `yaml:"pins"`                  // Set "" removes it
	Flags []string `yaml:"flags" default:"[\"a\"]"` // Set [] writes flags: [], turning a off
}

s, err := storage.NewFileStorage[*MyConfig](ctx, config.WithFile(path), config.OmitEmpty)
```

Without the option an empty value is written to the file like any other.

**Read-only fields.** Tag a field with `readonly:"true"` so the storages can't change it, for example an ID that's assigned once:

```go
type MyConfig struct {
	ID      string `yaml:"id" readonly:"true"`
	Members map[string]struct {
		ID   string `yaml:"id" readonly:"true"`
		Name string `yaml:"name"`
	} `yaml:"members"`
}
```

- `Set` and `Delete` of the file storage and the config storage return an error wrapping `storage.ErrReadonlyField` for the field and anything below it, and change nothing. Setting a value above it (e.g. `members[m1]` or `members`) also fails if it would change a read-only value. New entries, such as `members[m2]`, can still be added, and entries can be removed.
- The field is still loaded from the file and the backing storage, and saved to the backing storage. `config.Load`, environment variables and flags aren't affected.
- The index marks the field, and everything below it, with `Readonly`. `index.IsReadonly` checks a path.

## Mocks for tests

The storage interfaces come with [gomock](https://github.com/uber-go/mock) mocks, generated with [mockgen](https://github.com/zauberhaus/mockgen), which also handles generic interfaces: `types.NewMockStorage`, `storage.NewMockConfigStorage` and `storage.NewMockFileStorage`. They are typed (`-typed`), so `Return` and `DoAndReturn` take the method's own types:

```go
import (
	"go.uber.org/mock/gomock"

	"github.com/zauberhaus/config/pkg/types"
)

ctrl := gomock.NewController(t)
st := types.NewMockStorage(ctrl)
st.EXPECT().All(gomock.Any()).Return(map[string]any{"host": "mock.host.com"}, nil)

cfg, _, err := config.Load[*MyConfig](config.WithStorage(st))

fs := storage.NewMockFileStorage[*MyConfig](ctrl) // T is inferred from P
```

Run `go generate ./...` after changing an interface.

## License

Copyright 2026 Zauberhaus

Licensed to Zauberhaus under one or more agreements.
Zauberhaus licenses this file to you under the Apache 2.0 License.
See the [LICENSE](LICENSE) file in the project root for more information.