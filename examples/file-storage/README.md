# File Storage Example

This example uses `storage.NewFileStorage` as a small settings command: `show` prints the config, `set` and `delete` change one setting and write it to the settings file at once. There is no `Save`.

It shows that:

- the file is edited, not written anew: its comments, the order of its keys and the style of its values stay,
- environment variables override the file, but aren't written into it,
- a change the finalizer refuses isn't written,
- a field tagged `storage:"-"` can't be written to the file,
- with `config.OptionalFile`, the first `set` creates the file and its directory.

## Configuration

```go
type Settings struct {
	Name  string            `yaml:"name" default:"my-app"`
	Port  int               `yaml:"port" default:"8080"`
	Tags  []string          `yaml:"tags"`
	Users map[string]string `yaml:"users"`
	Token string            `yaml:"token" storage:"-"` // only from SETTINGS_TOKEN
}
```

The storage is created with `config.WithName("settings")` (variables `SETTINGS_PORT`, `SETTINGS_TOKEN`, ...), `config.WithFile` (the `-f` flag, default `settings.yaml`), `config.OptionalFile`, and a finalizer that rejects a port outside 1–65535.

Keys are field paths as `lookup` takes them: `port`, `tags[2]`, `users[bob]`. A value is parsed into the type of its field.

## Usage

The commands change the file, so run them on a copy of [`settings.yaml`](./settings.yaml):

```sh
$ go build -o /tmp/file-storage ./examples/file-storage
$ cp examples/file-storage/settings.yaml /tmp/settings.yaml
$ cd /tmp
```

### Show

```sh
$ ./file-storage show
name:  demo
port:  8080
tags:  [a b]
users: map[alice:admin]
token: (not set)

--- settings.yaml
# Settings of my-app

# shown in the title
name: demo
tags: [a, b] # labels
users:
  alice: admin
```

### Set and delete

A new setting goes at the end of the file; a changed one keeps its place, comment and style:

```sh
$ ./file-storage set port 9000
$ ./file-storage set tags[2] c
...
--- settings.yaml
# Settings of my-app

# shown in the title
name: demo
tags: [a, b, c] # labels
users:
  alice: admin
port: 9000
```

`delete` removes the setting from the file, so it gets its default again. A comment directly above a setting goes with it; one followed by a blank line, like the header, stays:

```sh
$ ./file-storage delete users[alice]
$ ./file-storage delete name
name:  my-app
...
--- settings.yaml
# Settings of my-app

tags: [a, b, c] # labels
users: {}
port: 9000
```

### Environment variables

`SETTINGS_PORT` overrides the port of the file, and `SETTINGS_TOKEN` sets the token, which is never stored. Neither is written into the file by a change:

```sh
$ SETTINGS_PORT=7000 SETTINGS_TOKEN=secret ./file-storage set users[bob] viewer
name:  my-app
port:  7000
tags:  [a b c]
users: map[bob:viewer]
token: (set)

--- settings.yaml
# Settings of my-app

tags: [a, b, c] # labels
users:
  bob: viewer
port: 9000
```

### Refused changes

The finalizer checks the config with the change before the file is replaced. If it fails, the error wraps `storage.ErrInvalid` and the file is left as it was:

```sh
$ ./file-storage set port 0
error: not changed: config refused: invalid port: 0
```

A field tagged `storage:"-"` can't be written to the file (`storage.ErrUnstored`):

```sh
$ ./file-storage set token x
error: token is not stored in the config file
```

### A new file

With `config.OptionalFile` the file doesn't have to exist: the config starts with the defaults, and the first change creates the file (mode `0600`) and its directory (mode `0700`):

```sh
$ ./file-storage -f new/app.yaml set port 9001
name:  my-app
port:  9001
tags:  []
users: map[]
token: (not set)

--- new/app.yaml
port: 9001
```
