// Copyright 2026 Zauberhaus
// Licensed to Zauberhaus under one or more agreements.
// Zauberhaus licenses this file to you under the Apache 2.0 License.
// See the LICENSE file in the project root for more information.

package view_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/zauberhaus/config/pkg/source"
	"github.com/zauberhaus/config/pkg/view"
	"github.com/zauberhaus/secrets"
)

type sink struct {
	Type  string `yaml:"type"`
	URL   string `yaml:"url"`
	Token string `yaml:"token"`
}

type member struct {
	Name    string `yaml:"name"`
	Address string `yaml:"address"`
}

type testConfig struct {
	Threshold int               `yaml:"threshold"`
	Store     string            `yaml:"store"`
	Pins      string            `yaml:"pins"`
	Members   map[string]member `yaml:"members"`
	Inbound   string            `yaml:"inbound" default:":8443"`
	Old       bool              `yaml:"old"`
	Log       struct {
		Level string `yaml:"level" default:"info"`
		Sinks []sink `yaml:"sinks"`
	} `yaml:"log"`
}

func settings(v *view.View) map[string]view.Setting {
	m := map[string]view.Setting{}
	for _, s := range v.Settings() {
		m[s.Key] = s
	}
	return m
}

func mask(value string) string {
	if strings.HasPrefix(value, "env:") || strings.HasPrefix(value, "file:") {
		return value
	}
	return "(set)"
}

// the rules of a "config show" command, made with View
func TestView_Rules(t *testing.T) {
	c := &testConfig{
		Store:   "/srv/keys",
		Members: map[string]member{"p1": {Name: "p1", Address: "p1:8443"}, "p2": {Name: "p2"}},
		Inbound: ":8443",
	}
	c.Log.Level = "info"
	c.Log.Sinks = []sink{{Type: "splunk", URL: "https://s", Token: "secret"}, {Type: "http", Token: "env:TOKEN"}}

	v, err := view.New(c, view.WithDefaults(nil))
	require.NoError(t, err)

	v.Remove("old", "members.*.name")
	v.Prune("members.*", "log.sinks.*")
	v.Mask("log.sinks.*.token", mask)
	require.NoError(t, v.Default("threshold", len(c.Members), "default: all members"))
	v.NotSet("pins", "missing.key")

	got := settings(v)
	for _, want := range []view.Setting{
		{Key: "threshold", Value: "2", Note: "default: all members"},
		{Key: "store", Value: "/srv/keys"},
		{Key: "pins", Note: "not set"},
		{Key: "members.p1.address", Value: "p1:8443"},
		{Key: "members.p2"},
		{Key: "inbound", Value: ":8443", Note: "default"},
		{Key: "log.level", Value: "info", Note: "default"},
		{Key: "log.sinks[0].type", Value: "splunk"},
		{Key: "log.sinks[0].token", Value: "(set)"},
		{Key: "log.sinks[1].token", Value: "env:TOKEN"},
	} {
		assert.Equal(t, want, got[want.Key], want.Key)
	}
	assert.NotContains(t, got, "old")
	assert.NotContains(t, got, "members.p1.name")
	assert.NotContains(t, got, "log.sinks[1].url")
	assert.NotContains(t, got, "missing.key")
	assert.Equal(t, "threshold", v.Settings()[0].Key)

	data, err := v.YAML()
	require.NoError(t, err)
	assert.Equal(t, `threshold: 2   # default: all members
store: /srv/keys
pins:          # not set
members:
  p1:
    address: p1:8443
  p2: {}
inbound: :8443 # default
log:
  level: info  # default
  sinks:
    - type: splunk
      url: https://s
      token: (set)
    - type: http
      token: env:TOKEN
`, string(data))
}

func TestView_DefaultKeepsGivenValues(t *testing.T) {
	v, err := view.New(&testConfig{Threshold: 3, Store: ""})
	require.NoError(t, err)

	require.NoError(t, v.Default("threshold", 5, "default"))
	require.NoError(t, v.Default("store", "/tmp", "default"))
	require.NoError(t, v.Default("log.format", "console", "default")) // added to its mapping
	require.NoError(t, v.Default("remote.address", "x", "default"))   // no mapping: left out

	got := settings(v)
	assert.Equal(t, view.Setting{Key: "threshold", Value: "3"}, got["threshold"])
	assert.Equal(t, view.Setting{Key: "store", Value: "/tmp", Note: "default"}, got["store"])
	assert.Equal(t, view.Setting{Key: "log.format", Value: "console", Note: "default"}, got["log.format"])
	assert.NotContains(t, got, "remote.address")
}

func TestView_DefaultsNotMarkedWhenChanged(t *testing.T) {
	c := &testConfig{Inbound: ":9000"}
	c.Log.Level = "info"

	v, err := view.New(c, view.WithDefaults(nil))
	require.NoError(t, err)

	got := settings(v)
	assert.Empty(t, got["inbound"].Note)
	assert.Equal(t, "default", got["log.level"].Note)
	assert.Empty(t, got["threshold"].Note) // no default tag
}

func TestView_DefaultsSetter(t *testing.T) {
	setter := func(p any) error {
		p.(*testConfig).Threshold = 2
		return nil
	}

	v, err := view.New(&testConfig{Threshold: 2}, view.WithDefaults(setter))
	require.NoError(t, err)
	assert.Equal(t, "default", settings(v)["threshold"].Note)

	v, err = view.New(&testConfig{Threshold: 3}, view.WithDefaults(setter))
	require.NoError(t, err)
	assert.Empty(t, settings(v)["threshold"].Note)

	_, err = view.New(&testConfig{}, view.WithDefaults(func(any) error { return errors.New("boom") }))
	assert.EqualError(t, err, "boom")
}

func TestView_Paths(t *testing.T) {
	c := &testConfig{}
	c.Log.Sinks = []sink{{Type: "a"}, {Type: "b"}, {Type: "c"}}

	v, err := view.New(c)
	require.NoError(t, err)

	v.Note("log.sinks[1].type", "second")
	v.Remove("log.sinks[2]", "log.sinks.0") // one after another

	got := settings(v)
	assert.Equal(t, view.Setting{Key: "log.sinks[0].type", Value: "b", Note: "second"}, got["log.sinks[0].type"])
	assert.NotContains(t, got, "log.sinks[1].type")

	v.Remove("")                     // the whole config: nothing to take it out of
	v.Mask("store", strings.ToUpper) // empty: left as it is
	assert.Equal(t, view.Setting{Key: "store"}, settings(v)["store"])

	require.NoError(t, v.Default("", 1, "x")) // no mapping holds the whole config
	assert.NotNil(t, v.Node())
}

type failing struct{}

func (failing) MarshalYAML() (any, error) { return nil, errors.New("fails") }

func TestView_EncodeError(t *testing.T) {
	v, err := view.New(&testConfig{})
	require.NoError(t, err)

	assert.Error(t, v.Default("store", failing{}, "x"))

	_, err = view.New(failing{})
	assert.Error(t, err)
}

func TestView_NotAStruct(t *testing.T) {
	v, err := view.New(map[string]int{"a": 0}, view.WithDefaults(nil))
	require.NoError(t, err)
	assert.Equal(t, []view.Setting{{Key: "a", Value: "0"}}, v.Settings())

	v, err = view.New(nil)
	require.NoError(t, err)
	assert.Equal(t, []view.Setting{{}}, v.Settings())
}

func TestView_DefaultsError(t *testing.T) {
	type bad struct {
		N int `default:"x"`
	}

	_, err := view.New(&bad{}, view.WithDefaults(nil))
	assert.Error(t, err)
}

func TestView_WithSources(t *testing.T) {
	c := &testConfig{Store: "/srv", Inbound: ":8443", Old: true}
	c.Log.Sinks = []sink{{Type: "a", Token: "t"}}

	var s source.Sources
	s.Set("store", source.Source{Kind: source.Env, Name: "APP_STORE"})
	s.Set("log.sinks", source.Source{Kind: source.Flag, Name: "sink"})

	v, err := view.New(c, view.WithDefaults(nil), view.WithSources(&s))
	require.NoError(t, err)

	got := settings(v)
	for _, want := range []view.Setting{
		{Key: "store", Value: "/srv", Note: "env APP_STORE"},
		{Key: "log.sinks[0].type", Value: "a", Note: "flag --sink"},
		{Key: "inbound", Value: ":8443", Note: "default"},
		{Key: "old", Value: "true", Note: "default"}, // no source set it
		{Key: "threshold", Value: "0", Note: "default"},
		{Key: "pins", Note: "not set"},
		{Key: "members", Note: "not set"},
	} {
		assert.Equal(t, want, got[want.Key], want.Key)
	}
}

func TestView_ListItemNotes(t *testing.T) {
	type cfg struct {
		Tags []string `yaml:"tags"`
	}

	var s source.Sources
	s.Set("tags[1]", source.Source{Kind: source.Env, Name: "APP_TAGS[1]"})

	v, err := view.New(&cfg{Tags: []string{"a", "b"}}, view.WithSources(&s))
	require.NoError(t, err)

	assert.Equal(t, []view.Setting{
		{Key: "tags[0]", Value: "a", Note: "default"},
		{Key: "tags[1]", Value: "b", Note: "env APP_TAGS[1]"},
	}, v.Settings())
}

func TestView_YAMLAlignsComments(t *testing.T) {
	type cfg struct {
		Name    string            `yaml:"name"`
		Quoted  string            `yaml:"quoted"`
		Text    string            `yaml:"text"`
		Empty   map[string]string `yaml:"empty"`
		None    []string          `yaml:"none"`
		Long    string            `yaml:"long"`
		Nothing string            `yaml:"nothing"`
	}

	v, err := view.New(&cfg{Name: "a", Quoted: "x # y", Text: "l1\nl2 # not a comment", Long: strings.Repeat("v", 90)})
	require.NoError(t, err)

	v.Note("name", "the name")
	v.Note("quoted", "#already a comment")
	v.Note("text", "text")
	v.Note("empty", "none")
	v.Note("none", "empty")
	v.Note("long", "long")

	data, err := v.YAML()
	require.NoError(t, err)
	assert.Equal(t, `name: a         # the name
quoted: 'x # y' # already a comment
text: |-        # text
  l1
  l2 # not a comment
empty: {}       # none
none: []        # empty
long: `+strings.Repeat("v", 90)+` # long
nothing: ""
`, string(data))

	// rendering doesn't change the view
	again, err := v.YAML()
	require.NoError(t, err)
	assert.Equal(t, data, again)
	assert.Equal(t, "none", settings(v)["empty"].Note)
}

// Secrets show masked, in YAML and in Settings; empty ones show empty.
func TestView_Secrets(t *testing.T) {
	type config struct {
		Plain   secrets.Secret[string]         `yaml:"plain"`
		Guarded *secrets.GuardedSecret[string] `yaml:"guarded"`
		Bytes   secrets.Secret[[]byte]         `yaml:"bytes"`
		Str     secrets.StringSecret           `yaml:"str"`
		List    []secrets.Secret[string]       `yaml:"list"`
		Empty   secrets.PlainSecret[string]    `yaml:"empty"`
	}

	v, err := view.New(&config{
		Plain:   secrets.NewSecret("p"),
		Guarded: secrets.NewGuardedSecret("g"),
		Bytes:   secrets.NewEncryptedSecret([]byte("b")),
		Str:     *secrets.NewStringSecret("s").(*secrets.StringSecret),
		List:    []secrets.Secret[string]{secrets.NewSecret("l")},
	})
	require.NoError(t, err)

	y, err := v.YAML()
	require.NoError(t, err)
	assert.Equal(t, "plain: '*****'\nguarded: '*****'\nbytes: '*****'\nstr: '*****'\nlist:\n  - '*****'\nempty: \"\"\n", string(y))

	assert.Equal(t, []view.Setting{
		{Key: "plain", Value: "*****"},
		{Key: "guarded", Value: "*****"},
		{Key: "bytes", Value: "*****"},
		{Key: "str", Value: "*****"},
		{Key: "list[0]", Value: "*****"},
		{Key: "empty"},
	}, v.Settings())
}
