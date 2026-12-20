# Bolt Storage Example

This example keeps an app's settings in a bucket of a [bolt](https://github.com/etcd-io/bbolt) database with the package `github.com/zauberhaus/config/pkg/storage/bolt`:

- `bolt.New` is the plain storage of the bucket: `config.Load` reads it with `config.WithStorage`, so the defaults are under it and the environment variables over it,
- `bolt.NewConfigStorage` is a typed config on top of it: `set` uses it to parse and check a value,
- `delete` removes a key, and the keys below it, from the bucket: the setting gets its default again.

## Configuration

```go
type Settings struct {
	Host  string            `yaml:"host" default:"localhost"`
	Port  int               `yaml:"port" default:"8080"`
	Tags  []string          `yaml:"tags"`
	Users map[string]string `yaml:"users"`
}
```

The command is a [cobra](https://github.com/spf13/cobra) command with the subcommands `show`, `set KEY VALUE` and `delete KEY`; `bolt-storage --help` lists them. The database is `settings.db` (`--db`, `-d`), the bucket `settings` (`--bucket`, `-b`). The app loads the config with `config.WithName("app")`, so `APP_HOST`, `APP_PORT`, ... override the bucket.

Keys are field paths as `lookup` takes them: `port`, `tags[0]`, `users[bob]`.

## Usage

```sh
$ go build -o /tmp/bolt-storage ./examples/bolt-storage
$ cd /tmp
```

### An empty bucket

Without entries, the config has its defaults:

```sh
$ ./bolt-storage show
host:  localhost
port:  8080
tags:  []
users: map[]

--- bucket
```

### Set

`set` writes one entry. The value is parsed into the type of its field, and a value that doesn't fit isn't written:

```sh
$ ./bolt-storage set port 9000
$ ./bolt-storage set tags[0] a
$ ./bolt-storage set tags[1] b
$ ./bolt-storage set users[alice] admin
$ ./bolt-storage set users[bob] viewer
host:  localhost
port:  9000
tags:  [a b]
users: map[alice:admin bob:viewer]

--- bucket
port = 9000
tags[0] = a
tags[1] = b
users[alice] = admin
users[bob] = viewer

$ ./bolt-storage set port x
Error: strconv.ParseInt: parsing "x": invalid syntax
```

### Delete

`delete` removes the entry, and those below it: `delete tags` removes `tags[0]` and `tags[1]`. A setting without an entry has its default:

```sh
$ ./bolt-storage delete users[alice]
$ ./bolt-storage delete port
$ ./bolt-storage delete tags
host:  localhost
port:  8080
tags:  []
users: map[bob:viewer]

--- bucket
users[bob] = viewer
```

### Environment variables

`APP_PORT` overrides the bucket, but isn't written to it:

```sh
$ APP_PORT=7000 ./bolt-storage show
host:  localhost
port:  7000
tags:  []
users: map[bob:viewer]

--- bucket
users[bob] = viewer
```

## Why `set` writes one entry

The config storage doesn't apply defaults, and its `Save` writes every setting of the config to the bucket. After a `delete port`, a `Save` would write `port = 0`, and `config.Load` would load `0` instead of the default `8080`. So `set` changes the config storage (which parses and checks the value), reads the value back with `Get`, and writes that key alone with the plain storage:

```go
if err := cs.Set(ctx, key, val); err != nil {
	return err
}

v, err := cs.Get(ctx, key)
if err != nil {
	return err
}

return st.Set(ctx, key, v)
```

Use `Save` of the config storage when the bucket holds the whole config, without defaults.
