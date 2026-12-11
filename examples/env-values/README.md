# Env Values Example

This example lists the environment variables a configuration struct accepts, with the settings they set and their values,
using `env.Values` from the `github.com/zauberhaus/config` package.

## How it works

`env.Values` returns one entry per variable, in the order of the fields' paths:

- `Name`: the variable; `[NAME]` stands for the keys of a map, `[N]` for the indexes of a list.
- `Setting`: the setting it sets, by the `yaml` tags; empty for a field with `yaml:"-"`.
- `Value` and `Set`: the values of the variables that are set; one per line as `KEY=value` for `[NAME]` and `[N]`.

It reads the variables exactly as `env.Set` (and so `config.Load`) does, so it shows the ones the config gets.
`env.WithMask` hides secrets:

```go
func mask(setting, value string) string {
	if strings.HasSuffix(setting, ".token") && !strings.HasPrefix(value, "env:") {
		return "(set)"
	}
	return value
}

vars, err := env.Values(&MyConfig{}, env.WithName("app"), env.WithMask(mask))
```

## Usage Examples

### List all variables

```sh
$ go run .
VARIABLE                   SETTING               VALUE
APP_HOSTS                  hosts
APP_HOSTS[N]               hosts[N]
APP_LABELS                 labels
APP_LABELS[NAME]           labels.NAME
APP_LOG_LEVEL              log-level
APP_MEMBERS[NAME]_ADDRESS  members.NAME.address
APP_SECRET
APP_SINKS[N]_TOKEN         sinks[N].token
APP_SINKS[N]_TYPE          sinks[N].type
```

A list or map of values can be set as a whole (`APP_HOSTS=a,b`) or item by item (`APP_HOSTS[0]=a`).

### List the variables that are set

```sh
$ env APP_HOSTS=a,b 'APP_LABELS[team]=core' 'APP_LABELS[env]=prod' \
    'APP_SINKS[0]_TOKEN=secret' 'APP_SINKS[1]_TOKEN=env:LOG_TOKEN' APP_SECRET=x go run . -s
VARIABLE            SETTING         VALUE
APP_HOSTS           hosts           a,b
APP_LABELS[NAME]    labels.NAME     env=prod
                                    team=core
APP_SECRET                          x
APP_SINKS[N]_TOKEN  sinks[N].token  0=(set)
                                    1=env:LOG_TOKEN
```
