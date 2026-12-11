# Config Show Example

This example shows a loaded configuration as YAML or as a list of settings, with where each value comes from,
using `config.WithSources` and the `view` and `source` packages of `github.com/zauberhaus/config`.

## How it works

`config.WithSources` makes `Load` record the source of each setting: the config file, an environment variable or a flag
(or a storage). `view.WithSources` notes it on every value. A value no source sets is noted `default`, or `not set` if it is empty,
so nothing about defaults, variables or flags has to be repeated in the code that shows the config.

```go
var src source.Sources

cfg, configFile, err := config.Load[*MyConfig](
	config.WithName("app"),
	config.WithFile(*file),
	config.WithFlags(fl),
	config.WithSources(&src),
)

v, err := view.New(cfg, view.WithSources(&src))
```

The rules of the application go on top. Settings are named by their YAML keys; `*` stands for every key of a mapping or item of a list:

```go
v.Remove("legacy")                                   // still read, but no longer used
v.Prune("members.*")                                 // drop the empty settings of the members
v.Mask("log.sinks.*.token", maskToken)               // hide secrets
v.Default("threshold", len(cfg.Members), "default: all members") // a default the code computes
```

`v.YAML()` prints the view with the comments aligned, `v.Settings()` returns it as a list.

## Usage Examples

### Show the config as YAML

```sh
$ env APP_PORT=9000 'APP_MEMBERS[P2]_ADDRESS=p2.example.com:8443' go run . --debug
# config file: config.yaml
host: example.com                     # file
port: 9000                            # env APP_PORT
debug: true                           # flag --debug
store: ""                             # not set
threshold: 2                          # default: all members
members:
  p1:
    address: p1.example.com:8443      # file
  p2:
    address: p2.example.com:8443      # env APP_MEMBERS[P2]_ADDRESS
log:
  level: info                         # default
  sinks:
    - type: splunk                    # file
      url: https://splunk.example.com # file
      token: (set)                    # file
    - type: http                      # file
      url: https://logs.example.com   # file
      token: env:LOG_TOKEN            # file
```

### List the settings

```sh
$ APP_PORT=9000 go run . -l
# config file: config.yaml
SETTING             VALUE                       SOURCE
host                example.com                 file
port                9000                        env APP_PORT
debug               false                       default
store                                           not set
threshold           2                           default: all members
members.p1.address  p1.example.com:8443         file
members.p2
log.level           info                        default
log.sinks[0].type   splunk                      file
log.sinks[0].url    https://splunk.example.com  file
log.sinks[0].token  (set)                       file
log.sinks[1].type   http                        file
log.sinks[1].url    https://logs.example.com    file
log.sinks[1].token  env:LOG_TOKEN               file
```
