// Copyright 2026 Zauberhaus
// Licensed to Zauberhaus under one or more agreements.
// Zauberhaus licenses this file to you under the Apache 2.0 License.
// See the LICENSE file in the project root for more information.

package index_test

import (
	"fmt"
	"net"
	"reflect"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/zauberhaus/config/pkg/index"
)

type IndexTestConfig struct {
	Server struct {
		Host         string
		Port         int
		WhiteList    []net.IP `env:"WL"`
		Route        map[int]net.IP
		Flags        [2]bool
		VeryLongName bool
		APIUrl       string
		Settings     []struct {
			Name  string
			Value int
			Tags  map[string]string
		}

		Settings2 struct {
			Name string
		} `env:"-"`

		Settings3 struct {
			Name string
		} `env:"--"`

		hidden string
		Hidden string `env:"-"`
	}
	Db struct {
		User string
		Tags map[string]string
	}
}

func Test_Index(t *testing.T) {
	var cfg IndexTestConfig
	expected := index.Index{
		"DB":                       {Path: "db", Setting: "db", Type: reflect.TypeOf(cfg.Db)},
		"DB_TAGS":                  {Path: "db.tags", Setting: "db.tags", Type: reflect.TypeOf(cfg.Db.Tags)},
		"DB_TAGS[]":                {Path: "db.tags[]", Setting: "db.tags[]", Type: reflect.TypeOf(cfg.Db.Tags).Elem()},
		"DB_USER":                  {Path: "db.user", Setting: "db.user", Type: reflect.TypeOf(cfg.Db.User)},
		"SERVER":                   {Path: "server", Setting: "server", Type: reflect.TypeOf(cfg.Server)},
		"SERVER_API_URL":           {Path: "server.apiurl", Setting: "server.apiurl", Type: reflect.TypeOf(cfg.Server.APIUrl)},
		"SERVER_FLAGS":             {Path: "server.flags", Setting: "server.flags", Type: reflect.TypeOf(cfg.Server.Flags)},
		"SERVER_FLAGS[]":           {Path: "server.flags[]", Setting: "server.flags[]", Type: reflect.TypeOf(cfg.Server.Flags).Elem()},
		"SERVER_HOST":              {Path: "server.host", Setting: "server.host", Type: reflect.TypeOf(cfg.Server.Host)},
		"SERVER_NAME":              {Path: "server.settings2.name", Setting: "server.settings2.name", Type: reflect.TypeOf(cfg.Server.Settings2.Name)},
		"SERVER_PORT":              {Path: "server.port", Setting: "server.port", Type: reflect.TypeOf(cfg.Server.Port)},
		"SERVER_ROUTE":             {Path: "server.route", Setting: "server.route", Type: reflect.TypeOf(cfg.Server.Route)},
		"SERVER_ROUTE[]":           {Path: "server.route[]", Setting: "server.route[]", Type: reflect.TypeOf(cfg.Server.Route).Elem()},
		"SERVER_SETTINGS":          {Path: "server.settings", Setting: "server.settings", Type: reflect.TypeOf(cfg.Server.Settings)},
		"SERVER_SETTINGS[]":        {Path: "server.settings[]", Setting: "server.settings[]", Type: reflect.TypeOf(cfg.Server.Settings).Elem()},
		"SERVER_SETTINGS[]_NAME":   {Path: "server.settings[].name", Setting: "server.settings[].name", Type: reflect.TypeOf("")},
		"SERVER_SETTINGS[]_TAGS":   {Path: "server.settings[].tags", Setting: "server.settings[].tags", Type: reflect.TypeOf(map[string]string{})},
		"SERVER_SETTINGS[]_TAGS[]": {Path: "server.settings[].tags[]", Setting: "server.settings[].tags[]", Type: reflect.TypeOf("")},
		"SERVER_SETTINGS[]_VALUE":  {Path: "server.settings[].value", Setting: "server.settings[].value", Type: reflect.TypeOf(0)},
		"SERVER_VERY_LONG_NAME":    {Path: "server.verylongname", Setting: "server.verylongname", Type: reflect.TypeOf(true)},
		"SERVER_WL":                {Path: "server.whitelist", Setting: "server.whitelist", Type: reflect.TypeOf(cfg.Server.WhiteList)},
		"SERVER_WL[]":              {Path: "server.whitelist[]", Setting: "server.whitelist[]", Type: reflect.TypeOf(cfg.Server.WhiteList).Elem()},
	}

	expected2 := `- DB:
    db: struct { User string; Tags map[string]string }
- DB_TAGS:
    db.tags: map[string]string
- DB_TAGS[]:
    db.tags[]: string
- DB_USER:
    db.user: string
- SERVER:
    server: struct { Host string; Port int; WhiteList []net.IP "env:\"WL\""; Route map[int]net.IP; Flags [2]bool; VeryLongName bool; APIUrl string; Settings []struct { Name string; Value int; Tags map[string]string }; Settings2 struct { Name string } "env:\"-\""; Settings3 struct { Name string } "env:\"--\""; hidden string; Hidden string "env:\"-\"" }
- SERVER_API_URL:
    server.apiurl: string
- SERVER_FLAGS:
    server.flags: '[2]bool'
- SERVER_FLAGS[]:
    server.flags[]: bool
- SERVER_HOST:
    server.host: string
- SERVER_NAME:
    server.settings2.name: string
- SERVER_PORT:
    server.port: int
- SERVER_ROUTE:
    server.route: map[int]net.IP
- SERVER_ROUTE[]:
    server.route[]: net.IP
- SERVER_SETTINGS:
    server.settings: '[]struct { Name string; Value int; Tags map[string]string }'
- SERVER_SETTINGS[]:
    server.settings[]: struct { Name string; Value int; Tags map[string]string }
- SERVER_SETTINGS[]_NAME:
    server.settings[].name: string
- SERVER_SETTINGS[]_TAGS:
    server.settings[].tags: map[string]string
- SERVER_SETTINGS[]_TAGS[]:
    server.settings[].tags[]: string
- SERVER_SETTINGS[]_VALUE:
    server.settings[].value: int
- SERVER_VERY_LONG_NAME:
    server.verylongname: bool
- SERVER_WL:
    server.whitelist: '[]net.IP'
- SERVER_WL[]:
    server.whitelist[]: net.IP
`

	tests := []struct {
		key   string
		value string
	}{
		{"SERVER", "server"},
		{"SERVER_WL", "server.whitelist"},
		{"SERVER_FLAGS", "server.flags"},
		{"SERVER_FLAGS[xyz]", "server.flags[xyz]"},
		{"SERVER_SETTINGS[1]_TAGS[abc]", "server.settings[1].tags[abc]"},
		{"SERVER_SETTINGS[1]_TAGS[Team-A]", "server.settings[1].tags[team-a]"},
		{"SERVER_API_URL", "server.apiurl"},
		{"SERVER_VERY_LONG_NAME", "server.verylongname"},
	}

	dict, err := index.New[IndexTestConfig](map[string]string{"API": "Api"})
	assert.NoError(t, err)
	assert.Equal(t, expected, dict)

	txt := dict.String()
	if !assert.Equal(t, expected2, txt) {
		fmt.Println(txt)
		fmt.Println(expected2)
	}

	for _, tt := range tests {
		t.Run(tt.key, func(t *testing.T) {
			path, ok := dict.Find(tt.key)
			if assert.True(t, ok) {
				assert.Equal(t, tt.value, path)
			}
		})
	}
}

func TestIndex_Helpers(t *testing.T) {
	dict, err := index.New[IndexTestConfig](map[string]string{"API": "Api"})
	require.NoError(t, err)

	t.Run("Exists", func(t *testing.T) {
		assert.True(t, dict.Exists("SERVER_HOST"))
		assert.True(t, dict.Exists("SERVER_SETTINGS[]_NAME"))
		assert.True(t, dict.Exists("SERVER_SETTINGS[123]_NAME")) // with index
		assert.False(t, dict.Exists("NON_EXISTENT"))
	})

	t.Run("PathExists", func(t *testing.T) {
		assert.True(t, dict.PathExists("server.host"))
		assert.True(t, dict.PathExists("server.settings[].name"))
		assert.True(t, dict.PathExists("server.settings[123].name")) // with index
		assert.False(t, dict.PathExists("non.existent"))
	})

	t.Run("Keys", func(t *testing.T) {
		keys := dict.Keys()
		expectedKeys := []string{
			"DB", "DB_TAGS", "DB_TAGS[]", "DB_USER", "SERVER", "SERVER_API_URL", "SERVER_FLAGS", "SERVER_FLAGS[]",
			"SERVER_HOST", "SERVER_NAME", "SERVER_PORT", "SERVER_ROUTE", "SERVER_ROUTE[]",
			"SERVER_SETTINGS", "SERVER_SETTINGS[]", "SERVER_SETTINGS[]_NAME", "SERVER_SETTINGS[]_TAGS",
			"SERVER_SETTINGS[]_TAGS[]", "SERVER_SETTINGS[]_VALUE", "SERVER_VERY_LONG_NAME",
			"SERVER_WL", "SERVER_WL[]",
		}
		assert.Equal(t, expectedKeys, keys)
	})

	t.Run("Items", func(t *testing.T) {
		items := dict.Items()
		assert.Len(t, items, 22)
		// Check if it's sorted by path
		assert.Equal(t, "db", items[0].Path)
		assert.Equal(t, "server.whitelist[]", items[len(items)-1].Path)
	})
}

func TestNewIndex_Error(t *testing.T) {
	t.Run("error on a flag of two fields", func(t *testing.T) {
		type InvalidConfig struct {
			A string `flag:"x"`
			B string `flag:"x"`
		}

		_, err := index.New[InvalidConfig](map[string]string{})
		require.Error(t, err)
		assert.Contains(t, err.Error(), `flag "x" is used by a and b`)
	})
}

func TestSnakeCase(t *testing.T) {
	tests := []struct {
		input    string
		expected string
	}{
		{"Simple", "SIMPLE"},
		{"camelCase", "CAMEL_CASE"},
		{"APIUrl", "APIURL"},
		{"ALLCAPS", "ALLCAPS"},
		{"alllower", "alllower"},
		{"ServerHost", "SERVER_HOST"},
	}
	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			assert.Equal(t, tt.expected, index.SnakeCase(tt.input))
		})
	}
}

func TestNew_NonStruct(t *testing.T) {
	idx, err := index.New[int](nil)
	assert.NoError(t, err)
	assert.Nil(t, idx)

	idx, err = index.New[*int](nil)
	assert.NoError(t, err)
	assert.Nil(t, idx)
}

type TUStruct struct {
	Inner string
}

func (t *TUStruct) UnmarshalText(text []byte) error {
	return nil
}

func TestIndex_TextUnmarshaler_Recursion(t *testing.T) {
	type Config struct {
		List []TUStruct
	}

	idx, err := index.New[Config](nil)
	require.NoError(t, err)

	assert.True(t, idx.Exists("LIST"))
	assert.True(t, idx.Exists("LIST[]"))
	assert.False(t, idx.Exists("LIST[]_INNER"), "Should not recurse into TextUnmarshaler elements in slice")
}

func TestIndex_Pointers(t *testing.T) {
	type Config struct {
		PtrField  *int
		StructPtr *struct {
			Nested int
		}
	}

	idx, err := index.New[Config](nil)
	require.NoError(t, err)

	item, ok := idx["PTR_FIELD"]
	require.True(t, ok)
	assert.True(t, item.Optional)
	assert.Equal(t, "ptrfield", item.Path)

	item, ok = idx["STRUCT_PTR"]
	require.True(t, ok)
	assert.True(t, item.Optional)

	item, ok = idx["STRUCT_PTR_NESTED"]
	require.True(t, ok)
	assert.False(t, item.Optional) // The int inside is not a pointer
}

func TestIndex_Replacer(t *testing.T) {
	type Config struct {
		FooBar string
	}

	// Without replacer
	idx, err := index.New[Config](nil)
	require.NoError(t, err)
	assert.True(t, idx.Exists("FOO_BAR"))

	// With replacer
	idx, err = index.New[Config](map[string]string{"Foo": "Baz"})
	require.NoError(t, err)
	assert.True(t, idx.Exists("BAZ_BAR"))
	assert.False(t, idx.Exists("FOO_BAR"))
}

// TestIndex_SkipList: a list or map with env:"-" has no environment
// variables, its items neither; it stays in the index for flags and files.
func TestIndex_SkipList(t *testing.T) {
	type item struct {
		Name string
	}

	noEnv := func(t *testing.T, idx index.Index, paths ...string) {
		t.Helper()
		byPath := map[string]index.Item{}
		for _, it := range idx {
			byPath[it.Path] = it
		}
		for _, p := range paths {
			it, ok := byPath[p]
			if assert.True(t, ok, "%s not in the index:\n%s", p, idx) {
				assert.True(t, it.NoEnv, p)
			}
		}
	}

	t.Run("skipped slice of structs", func(t *testing.T) {
		type cfg struct {
			Items []item `env:"-"`
		}

		idx, err := index.New[cfg](nil)
		require.NoError(t, err)
		noEnv(t, idx, "items", "items[].name")
		_, ok := idx.Find("ITEMS[0]_NAME")
		assert.False(t, ok)
	})

	t.Run("skipped map of structs", func(t *testing.T) {
		type cfg struct {
			Items map[string]item `env:"-"`
		}

		idx, err := index.New[cfg](nil)
		require.NoError(t, err)
		noEnv(t, idx, "items", "items[].name")
	})

	t.Run("skipped slice of scalars", func(t *testing.T) {
		type cfg struct {
			Items []string `env:"-"`
		}

		idx, err := index.New[cfg](nil)
		require.NoError(t, err)
		noEnv(t, idx, "items", "items[]")
	})

	t.Run("in a nested struct", func(t *testing.T) {
		type cfg struct {
			Inner struct {
				Items []item `env:"-"`
			}
		}

		idx, err := index.New[cfg](nil)
		require.NoError(t, err)
		noEnv(t, idx, "inner.items", "inner.items[].name")
		_, ok := idx.Find("INNER")
		assert.True(t, ok)
	})

	t.Run("in the elements of a slice", func(t *testing.T) {
		type cfg struct {
			List []struct {
				Items []item `env:"-"`
			}
		}

		idx, err := index.New[cfg](nil)
		require.NoError(t, err)
		noEnv(t, idx, "list[].items", "list[].items[].name")
		_, ok := idx.Find("LIST")
		assert.True(t, ok)
	})
}

func TestIndex_FindUnknown(t *testing.T) {
	idx, err := index.New[IndexTestConfig](nil)
	require.NoError(t, err)

	path, ok := idx.Find("DOES_NOT_EXIST")
	assert.False(t, ok)
	assert.Empty(t, path)

	path, ok = idx.Find("DB_TAGS[x]")
	assert.True(t, ok)
	assert.Equal(t, "db.tags[x]", path)
}

func TestIndex_SliceOfPointers(t *testing.T) {
	type item struct {
		Name string
	}

	type cfg struct {
		Items []*item
		IPs   []*net.IP
	}

	idx, err := index.New[cfg](nil)
	require.NoError(t, err)

	assert.Equal(t, reflect.TypeFor[item](), idx["ITEMS[]"].Type)
	assert.Equal(t, "items[]", idx["ITEMS[]"].Path)
	assert.Equal(t, reflect.TypeFor[string](), idx["ITEMS[]_NAME"].Type)
	assert.Equal(t, "items[].name", idx["ITEMS[]_NAME"].Path)

	// *net.IP implements encoding.TextUnmarshaler, so it is a leaf.
	assert.Equal(t, reflect.TypeFor[net.IP](), idx["IPS[]"].Type)
}

func TestIndex_FlagTag(t *testing.T) {
	t.Run("tag is stored on the field item", func(t *testing.T) {
		type Config struct {
			Host string   `flag:"addr"`
			Port int      `flag:"-"`
			Tags []string `flag:"tag"`
			Sub  struct {
				Name string `flag:"sub-title"`
			}
			Plain string
		}

		dict, err := index.New[Config](nil)
		require.NoError(t, err)

		assert.Equal(t, "addr", dict["HOST"].Flag)
		assert.Equal(t, "-", dict["PORT"].Flag)
		assert.Equal(t, "tag", dict["TAGS"].Flag)
		assert.Empty(t, dict["TAGS[]"].Flag) // only the field itself, not its elements
		assert.Equal(t, "sub-title", dict["SUB_NAME"].Flag)
		assert.Empty(t, dict["SUB"].Flag)
		assert.Empty(t, dict["PLAIN"].Flag)
	})

	t.Run("duplicate flag name is an error", func(t *testing.T) {
		type Config struct {
			Host string `flag:"addr"`
			Sub  struct {
				Addr string `flag:"addr"`
			}
		}

		_, err := index.New[Config](nil)
		assert.EqualError(t, err, `flag "addr" is used by host and sub.addr`)
	})

	t.Run("several fields may opt out", func(t *testing.T) {
		type Config struct {
			Host string `flag:"-"`
			Port int    `flag:"-"`
		}

		_, err := index.New[Config](nil)
		assert.NoError(t, err)
	})
}

func TestNew_DuplicateEnvName(t *testing.T) {
	type DB struct {
		Host string
	}

	t.Run("field and skipped struct field", func(t *testing.T) {
		type Config struct {
			Host   string
			Common DB `env:"-"`
		}

		_, err := index.New[Config](nil)
		require.Error(t, err)
		assert.EqualError(t, err, `environment variable "HOST" is used by common.host and host`)
	})

	t.Run("field name and nested field", func(t *testing.T) {
		type Config struct {
			DbHost string
			DB     DB
		}

		_, err := index.New[Config](nil)
		require.Error(t, err)
		assert.EqualError(t, err, `environment variable "DB_HOST" is used by db.host and dbhost`)
	})

	t.Run("env tag", func(t *testing.T) {
		type Config struct {
			Name  string
			Label string `env:"NAME"`
		}

		_, err := index.New[Config](nil)
		require.Error(t, err)
		assert.EqualError(t, err, `environment variable "NAME" is used by label and name`)
	})

	t.Run("replacer", func(t *testing.T) {
		type Config struct {
			Database DB
			DB       DB
		}

		_, err := index.New[Config](map[string]string{"Database": "DB"})
		require.Error(t, err)
		assert.Contains(t, err.Error(), `environment variable "DB" is used by database and db`)
	})

	t.Run("in nested struct", func(t *testing.T) {
		type Config struct {
			Server struct {
				Host string
				Sub  DB `env:"-"`
			}
		}

		_, err := index.New[Config](nil)
		require.Error(t, err)
		assert.EqualError(t, err, `environment variable "SERVER_HOST" is used by server.host and server.sub.host`)
	})

	t.Run("in slice element", func(t *testing.T) {
		type Config struct {
			Items []struct {
				Host string
				Sub  DB `env:"-"`
			}
		}

		_, err := index.New[Config](nil)
		require.Error(t, err)
		assert.EqualError(t, err, `environment variable "ITEMS[]_HOST" is used by items[].host and items[].sub.host`)
	})

	t.Run("excluded field doesn't collide", func(t *testing.T) {
		type Config struct {
			Host   string
			Common DB `env:"--"`
		}

		idx, err := index.New[Config](nil)
		require.NoError(t, err)
		assert.Equal(t, []string{"HOST"}, idx.Keys())
	})

	t.Run("skipped struct without collision", func(t *testing.T) {
		type Config struct {
			Port   int
			Common DB `env:"-"`
		}

		idx, err := index.New[Config](nil)
		require.NoError(t, err)
		assert.Equal(t, []string{"HOST", "PORT"}, idx.Keys())

		p, ok := idx.Find("HOST")
		assert.True(t, ok)
		assert.Equal(t, "common.host", p)
	})
}

func TestIndex_Setting(t *testing.T) {
	type Sink struct {
		Type  string
		Token string `yaml:"token,omitempty"`
	}
	type Common struct {
		Level string `yaml:"log-level"`
	}
	type Config struct {
		Common  `yaml:",inline"`
		APIUrl  string `yaml:"api-url"`
		Members map[string]struct {
			Address string `yaml:"addr"`
		}
		Sinks  []Sink `yaml:"sinks"`
		Secret string `yaml:"-"`
		Hidden struct {
			Name string
		} `yaml:"-"`
	}

	idx, err := index.New[Config](nil)
	require.NoError(t, err)

	tests := map[string]string{
		"COMMON_LEVEL":      "log-level",
		"COMMON":            "",
		"APIURL":            "api-url",
		"MEMBERS":           "members",
		"MEMBERS[]_ADDRESS": "members[].addr",
		"SINKS":             "sinks",
		"SINKS[]":           "sinks[]",
		"SINKS[]_TOKEN":     "sinks[].token",
		"SECRET":            "",
		"HIDDEN_NAME":       "",
	}

	for k, setting := range tests {
		if assert.Contains(t, idx, k) {
			assert.Equal(t, setting, idx[k].Setting, k)
		}
	}
}

func TestSplit(t *testing.T) {
	key, params := index.Split("A[1]_B[xY]_C")
	assert.Equal(t, "A[]_B[]_C", key)
	assert.Equal(t, []string{"1", "xY"}, params)

	key, params = index.Split("A_B")
	assert.Equal(t, "A_B", key)
	assert.Nil(t, params)
}

func TestIndex_SettingKey(t *testing.T) {
	type Config struct {
		Members map[string]*struct {
			Address string `yaml:"addr"`
		}
		Sinks []struct {
			Tags map[string]string
		} `yaml:"log-sinks"`
		Port   int
		Secret string `yaml:"-"`
	}

	idx, err := index.New[Config](nil)
	require.NoError(t, err)

	tests := map[string]string{
		"port":                "port",
		"members[P1].address": "members.p1.addr",
		"members":             "members",
		"sinks[0].tags[Team]": "log-sinks[0].tags.team",
		"sinks[2]":            "log-sinks[2]",
		"sinks":               "log-sinks",
	}

	for path, key := range tests {
		got, ok := idx.SettingKey(path)
		assert.True(t, ok, path)
		assert.Equal(t, key, got, path)
	}

	for _, path := range []string{"secret", "unknown", "port[1]"} {
		_, ok := idx.SettingKey(path)
		assert.False(t, ok, path)
	}
}

type Embedded struct {
	Value string `yaml:"value" storage:"-"`
}

func TestIndex_Unstored(t *testing.T) {
	type sink struct {
		Type  string `yaml:"type"`
		Token string `yaml:"token" storage:"-"`
	}

	type cfg struct {
		Host   string `yaml:"host"`
		Secret string `storage:"-"`
		DB     struct {
			User string `yaml:"user"`
		} `yaml:"db" storage:"-"`
		Sinks   []sink          `yaml:"sinks"`
		Members map[string]sink `yaml:"members"`
		Hidden  string          `env:"--" storage:"-"`
		Inline  struct {
			Key string `yaml:"key" storage:"-"`
		} `yaml:",inline"`
		Embedded
	}

	typ := reflect.TypeFor[cfg]()

	for path, want := range map[string]bool{
		"host":              false,
		"secret":            true,
		"db":                true,
		"db.user":           true,
		"dbx":               false,
		"sinks":             false,
		"sinks[0].type":     false,
		"sinks[0].token":    true,
		"members[M1].token": true,
		"members[m1].type":  false,
		"hidden":            true,
		"Inline.Key":        true,
		"embedded":          false,
		"value":             true,
		"embedded.value":    true,
		"labels[a.b]":       false,
	} {
		assert.Equal(t, want, index.IsUnstored(typ, path), path)
	}

	for key, want := range map[string]bool{
		"host":             false,
		"secret":           true,
		"secretx":          false,
		"db":               true,
		"db.user":          true,
		"sinks[0].type":    false,
		"sinks[0].token":   true,
		"sinks[0].tokenx":  false,
		"members.m1.token": true,
		"members.m1.type":  false,
		"key":              true,
		"value":            false, // yaml doesn't inline an embedded struct without ",inline"
		"embedded.value":   true,
		"hidden":           true,
		"-":                false,
		"unknown.x":        false,
	} {
		assert.Equal(t, want, index.IsUnstoredSetting(typ, key), key)
	}

	assert.True(t, index.HasUnstored(reflect.TypeFor[*cfg]()))
	assert.True(t, index.HasUnstored(reflect.TypeFor[map[string][]sink]()))
	assert.False(t, index.HasUnstored(reflect.TypeFor[struct{ A string }]()))

	type node struct {
		Next *node
		Name string
	}

	assert.False(t, index.HasUnstored(reflect.TypeFor[node]()))
}
