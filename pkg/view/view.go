// Copyright 2026 Zauberhaus
// Licensed to Zauberhaus under one or more agreements.
// Zauberhaus licenses this file to you under the Apache 2.0 License.
// See the LICENSE file in the project root for more information.

// Package view shows a config as YAML, or as a list of settings, for a
// command like "app config show": settings can be removed, masked, shown
// with their default or marked as not set, each with a comment saying so.
//
// Paths name settings by their keys in the YAML, joined by ".", e.g.
// "log.level". A list's items are named by their index, "sinks.0.type" or
// "sinks[0].type", and "*" stands for every key of a mapping or item of a
// list, e.g. "members.*.name". The empty path is the whole config.
package view

import (
	"bytes"
	"fmt"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/zauberhaus/config/pkg/defaults"
	"github.com/zauberhaus/config/pkg/source"
	"go.yaml.in/yaml/v3"
)

// Setting is a setting of the config, as Settings lists it.
type Setting struct {
	// Key is its path, e.g. tls.cert, members.p1.address or
	// log.sinks[0].type.
	Key string `json:"key"`
	// Value is its value, "" if it is empty.
	Value string `json:"value"`
	// Note is the comment it is shown with, e.g. "default" or "not set".
	Note string `json:"note,omitempty"`
}

// View is a config as YAML shows it.
type View struct {
	root *yaml.Node
}

// Option is an option of New.
type Option func(*options)

type options struct {
	defaults bool
	setter   defaults.Setter
	sources  *source.Sources
}

// WithSources notes for each value where it comes from, as Load recorded it
// with config.WithSources: "file", "storage", "env MY_APP_PORT", "flag
// --port" or "finalizer". A value none of them set is the default, noted
// "default", or, if it is null, "" or empty, "not set". The notes replace
// those of WithDefaults.
func WithSources(s *source.Sources) Option {
	return func(o *options) {
		o.sources = s
	}
}

// WithDefaults marks the settings that have their default value with the
// comment "default": that of their default tag (`default:"..."`), then of
// setter if it isn't nil, as Load sets them with config.WithDefaults. Pass
// Load the same setter. A setting given with the same value as its default is
// marked too.
func WithDefaults(setter defaults.Setter) Option {
	return func(o *options) {
		o.defaults = true
		o.setter = setter
	}
}

// New is the view of cfg, a struct or a pointer to one, as it encodes to
// YAML.
func New(cfg any, opts ...Option) (*View, error) {
	o := &options{}
	for _, opt := range opts {
		opt(o)
	}

	root, err := encode(cfg)
	if err != nil {
		return nil, err
	}

	if o.defaults {
		d, err := defaultsOf(cfg, o.setter)
		if err != nil {
			return nil, err
		}

		markDefaults(root, d)
	}

	if o.sources != nil {
		noteSources(root, "", nil, o.sources)
	}

	return &View{root: root}, nil
}

// Node is the YAML of the view, to change it in ways View has no method for.
func (v *View) Node() *yaml.Node {
	return v.root
}

// YAML is the view as YAML, indented by two spaces, the comments included
// and aligned: they start in one column, after the longest line with a
// comment. Lines longer than MaxCommentColumn don't move that column: their
// comments follow them after one space.
func (v *View) YAML() ([]byte, error) {
	notes, restore := markComments(v.root)
	defer restore()

	var buf bytes.Buffer

	enc := yaml.NewEncoder(&buf)
	enc.SetIndent(2)

	if err := enc.Encode(v.root); err != nil {
		return nil, err
	}

	if err := enc.Close(); err != nil {
		return nil, err
	}

	return alignComments(buf.Bytes(), notes), nil
}

// MaxCommentColumn is the column YAML aligns comments at, at most.
const MaxCommentColumn = 80

var marker = regexp.MustCompile(` *# ?@@view-(\d+)@@`)

// markComments replaces the line comments below n with markers, the n-th
// "@@view-n@@" for notes[n], to find them in the encoded YAML; restore puts
// them back. The comment of a key whose value is an empty mapping or list
// is moved to the value: the encoder drops it on the key of {} or [].
func markComments(n *yaml.Node) (notes []string, restore func()) {
	type saved struct {
		node    *yaml.Node
		comment string
	}

	var undo []saved

	set := func(n *yaml.Node, comment string) {
		undo = append(undo, saved{node: n, comment: n.LineComment})
		n.LineComment = comment
	}

	var walk func(n *yaml.Node)
	walk = func(n *yaml.Node) {
		if n.Kind == yaml.MappingNode {
			for i := 0; i+1 < len(n.Content); i += 2 {
				k, v := n.Content[i], n.Content[i+1]
				if k.LineComment != "" && v.LineComment == "" && len(v.Content) == 0 &&
					(v.Kind == yaml.MappingNode || v.Kind == yaml.SequenceNode) {
					set(v, k.LineComment)
					set(k, "")
				}
			}
		}

		if n.LineComment != "" {
			notes = append(notes, strings.TrimSpace(strings.TrimPrefix(n.LineComment, "#")))
			set(n, fmt.Sprintf("@@view-%d@@", len(notes)-1))
		}

		for _, c := range n.Content {
			walk(c)
		}
	}

	walk(n)

	return notes, func() {
		for _, u := range slices.Backward(undo) {
			u.node.LineComment = u.comment
		}
	}
}

// alignComments replaces the markers in data with their notes, aligned.
func alignComments(data []byte, notes []string) []byte {
	lines := strings.Split(string(data), "\n")
	col := 0

	for _, l := range lines {
		if m := marker.FindStringIndex(l); m != nil {
			if w := utf8.RuneCountInString(l[:m[0]]); w <= MaxCommentColumn {
				col = max(col, w)
			}
		}
	}

	for i, l := range lines {
		m := marker.FindStringSubmatchIndex(l)
		if m == nil {
			continue
		}

		n, _ := strconv.Atoi(l[m[2]:m[3]])
		content := l[:m[0]]
		pad := max(col-utf8.RuneCountInString(content), 0)

		lines[i] = strings.TrimRight(content+strings.Repeat(" ", pad)+" # "+notes[n], " ") + l[m[1]:]
	}

	return []byte(strings.Join(lines, "\n"))
}

// Settings are the settings of the view, one per value, in the order YAML
// shows them. An empty mapping or list, or a null, is one setting without a
// value.
func (v *View) Settings() []Setting {
	var out []Setting

	var walk func(n *yaml.Node, key string, note string)
	walk = func(n *yaml.Node, key string, note string) {
		switch {
		case n.Kind == yaml.MappingNode && len(n.Content) > 0:
			for i := 0; i+1 < len(n.Content); i += 2 {
				k := n.Content[i]
				walk(n.Content[i+1], strings.TrimPrefix(key+"."+k.Value, "."), k.LineComment)
			}
		case n.Kind == yaml.SequenceNode && len(n.Content) > 0:
			for i, item := range n.Content {
				itemNote := note
				if item.LineComment != "" {
					itemNote = item.LineComment
				}

				walk(item, fmt.Sprintf("%s[%d]", key, i), itemNote)
			}
		case n.Kind == yaml.ScalarNode && n.Tag != "!!null":
			out = append(out, Setting{Key: key, Value: n.Value, Note: note})
		default:
			out = append(out, Setting{Key: key, Note: note})
		}
	}

	walk(v.root, "", "")

	return out
}

// Remove takes the settings at the paths out of the view, one path after
// another: after "sinks.0", the item that was "sinks.1" is "sinks.0".
func (v *View) Remove(paths ...string) {
	for _, p := range paths {
		for _, r := range v.find(p) {
			if r.node != nil && r.parent != nil {
				r.remove()
			}
		}
	}
}

// Default shows value, with the note as its comment, for the settings at
// path that are missing or empty: null, "", 0, false or an empty mapping or
// list. A nil value shows them empty. A setting whose mapping is missing is
// left out.
func (v *View) Default(path string, value any, note string) error {
	for _, r := range v.find(path) {
		if r.parent == nil || r.parent.Kind != yaml.MappingNode || (r.node != nil && !isEmpty(r.node)) {
			continue
		}

		n, err := encode(value)
		if err != nil {
			return err
		}

		r.set(n)
		r.note(note)
	}

	return nil
}

// NotSet marks the empty settings at the paths with the comment "not set".
func (v *View) NotSet(paths ...string) {
	for _, p := range paths {
		_ = v.Default(p, nil, "not set")
	}
}

// Note sets the comment of the settings at path.
func (v *View) Note(path string, note string) {
	for _, r := range v.find(path) {
		if r.node != nil {
			r.note(note)
		}
	}
}

// Mask replaces the values of the settings at path that aren't empty with
// what f returns for them, e.g. to hide secrets.
func (v *View) Mask(path string, f func(value string) string) {
	for _, r := range v.find(path) {
		if r.node != nil && r.node.Kind == yaml.ScalarNode && r.node.Tag != "!!null" && r.node.Value != "" {
			r.node.Value = f(r.node.Value)
			r.node.Tag = "!!str"
			r.node.Style = 0
		}
	}
}

// Prune drops the empty settings below the mappings at the paths, at any
// depth: a mapping left empty is shown as {}.
func (v *View) Prune(paths ...string) {
	for _, p := range paths {
		for _, r := range v.find(p) {
			if r.node != nil {
				prune(r.node)
			}
		}
	}
}

// ref is a setting: the value under key in the mapping parent, or the item
// at index key of the list parent; node is nil if the mapping has no key.
type ref struct {
	parent *yaml.Node
	key    string
	node   *yaml.Node
}

var index = regexp.MustCompile(`\[([^\]]*)\]`)

// find are the settings at path.
func (v *View) find(path string) []ref {
	if path == "" {
		return []ref{{node: v.root}}
	}

	parts := strings.Split(index.ReplaceAllString(path, ".$1"), ".")
	nodes := []*yaml.Node{v.root}

	for _, seg := range parts[:len(parts)-1] {
		var next []*yaml.Node

		for _, n := range nodes {
			for _, r := range children(n, seg) {
				if r.node != nil {
					next = append(next, r.node)
				}
			}
		}

		nodes = next
	}

	var out []ref
	for _, n := range nodes {
		out = append(out, children(n, parts[len(parts)-1])...)
	}

	return out
}

// children are the settings of n named seg: a key, an index or "*".
func children(n *yaml.Node, seg string) []ref {
	var out []ref

	switch n.Kind {
	case yaml.MappingNode:
		for i := 0; i+1 < len(n.Content); i += 2 {
			if seg == "*" || n.Content[i].Value == seg {
				out = append(out, ref{parent: n, key: n.Content[i].Value, node: n.Content[i+1]})
			}
		}

		if len(out) == 0 && seg != "*" {
			out = append(out, ref{parent: n, key: seg})
		}
	case yaml.SequenceNode:
		for i, item := range n.Content {
			if seg == "*" || seg == strconv.Itoa(i) {
				out = append(out, ref{parent: n, key: strconv.Itoa(i), node: item})
			}
		}
	}

	return out
}

func (r ref) remove() {
	switch r.parent.Kind {
	case yaml.MappingNode:
		for i := 0; i+1 < len(r.parent.Content); i += 2 {
			if r.parent.Content[i+1] == r.node {
				r.parent.Content = slices.Delete(r.parent.Content, i, i+2)
				return
			}
		}
	case yaml.SequenceNode:
		if i := slices.Index(r.parent.Content, r.node); i >= 0 {
			r.parent.Content = slices.Delete(r.parent.Content, i, i+1)
		}
	}
}

// set puts n as the value of the setting, in its place if it is there, else
// at the end of its mapping.
func (r *ref) set(n *yaml.Node) {
	if r.node != nil {
		if i := slices.Index(r.parent.Content, r.node); i >= 0 {
			r.parent.Content[i] = n
			r.node = n

			return
		}
	}

	k := &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: r.key}
	r.parent.Content = append(r.parent.Content, k, n)
	r.node = n
}

// note sets the comment of the setting: the encoder writes a mapping's line
// comments from its keys, so a list item gets it itself.
func (r ref) note(note string) {
	if r.parent == nil || r.parent.Kind != yaml.MappingNode {
		r.node.LineComment = note
		return
	}

	for i := 0; i+1 < len(r.parent.Content); i += 2 {
		if r.parent.Content[i+1] == r.node {
			r.parent.Content[i].LineComment = note
		}
	}
}

func encode(v any) (*yaml.Node, error) {
	n := &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!null"}
	if v == nil {
		return n, nil
	}

	if err := n.Encode(v); err != nil {
		return nil, err
	}

	return n, nil
}

// defaultsOf is the YAML of a config of the type of cfg with only its
// defaults set, by its default tags and setter; nil if cfg isn't a struct.
func defaultsOf(cfg any, setter defaults.Setter) (*yaml.Node, error) {
	t := reflect.TypeOf(cfg)
	for t != nil && t.Kind() == reflect.Pointer {
		t = t.Elem()
	}

	if t == nil || t.Kind() != reflect.Struct {
		return nil, nil
	}

	d := reflect.New(t).Interface()
	if err := defaults.Set(d, setter); err != nil {
		return nil, err
	}

	return encode(d)
}

// markDefaults marks the settings of the mapping n that have the value they
// have in the mapping d, the defaults, unless that is empty.
func markDefaults(n *yaml.Node, d *yaml.Node) {
	if n == nil || d == nil || n.Kind != yaml.MappingNode || d.Kind != yaml.MappingNode {
		return
	}

	for i := 0; i+1 < len(n.Content); i += 2 {
		k, v := n.Content[i], n.Content[i+1]

		var dv *yaml.Node
		for j := 0; j+1 < len(d.Content); j += 2 {
			if d.Content[j].Value == k.Value {
				dv = d.Content[j+1]
				break
			}
		}

		switch {
		case dv == nil:
		case v.Kind == yaml.MappingNode:
			markDefaults(v, dv)
		case v.Kind == yaml.ScalarNode && dv.Kind == yaml.ScalarNode && !isEmpty(dv) &&
			v.Tag == dv.Tag && v.Value == dv.Value:
			k.LineComment = "default"
		}
	}
}

// noteSources notes the values below n, the setting key, with their
// sources: on the key of a mapping's value, on a list's item itself.
func noteSources(n *yaml.Node, key string, keyNode *yaml.Node, s *source.Sources) {
	switch {
	case n.Kind == yaml.MappingNode && len(n.Content) > 0:
		for i := 0; i+1 < len(n.Content); i += 2 {
			k := n.Content[i]
			noteSources(n.Content[i+1], strings.TrimPrefix(key+"."+k.Value, "."), k, s)
		}
	case n.Kind == yaml.SequenceNode && len(n.Content) > 0:
		for i, item := range n.Content {
			noteSources(item, fmt.Sprintf("%s[%d]", key, i), nil, s)
		}
	case key != "":
		empty := n.Kind != yaml.ScalarNode || n.Tag == "!!null" || n.Value == ""

		note := "default"
		if empty {
			note = "not set"
		}

		if src, ok := s.Get(key); ok {
			note = src.String()
		}

		target := n
		if keyNode != nil {
			target = keyNode
		}

		target.LineComment = note
	}
}

func isEmpty(v *yaml.Node) bool {
	switch v.Kind {
	case yaml.ScalarNode:
		return v.Value == "" || v.Value == "0" || v.Value == "false" || v.Tag == "!!null"
	case yaml.MappingNode, yaml.SequenceNode:
		return len(v.Content) == 0
	}

	return false
}

// prune drops the empty settings of the mapping n, recursively.
func prune(n *yaml.Node) {
	if n.Kind != yaml.MappingNode {
		return
	}

	out := n.Content[:0]

	for i := 0; i+1 < len(n.Content); i += 2 {
		prune(n.Content[i+1])

		if !isEmpty(n.Content[i+1]) {
			out = append(out, n.Content[i], n.Content[i+1])
		}
	}

	n.Content = out

	if len(n.Content) == 0 {
		n.Style = yaml.FlowStyle
	}
}
