package config

import (
	"bytes"
	_ "embed" // defaults.yml is part of the binary, so a missing file can never mean "no defaults".
	"errors"
	"fmt"
	"io"
	"io/fs"
	"sort"
	"strings"
	"time"

	"go.yaml.in/yaml/v3"

	"github.com/lukassto/zaslon/internal/migrate"
)

//go:embed defaults.yml
var defaultsYAML []byte

// maxFileBytes bounds the user config file. A config of this size was not
// written by a person, and reading it unbounded would let a planted file
// stall every hook call.
const maxFileBytes = 64 << 10

// FS is the part of the file system the config needs. Real code passes
// internal/osfs, tests pass a map backed fake.
type FS interface {
	ReadFile(name string) ([]byte, error)
	WriteFile(name string, data []byte, perm fs.FileMode) error
}

// Sources are the inputs of Resolve. Getenv and Flags may be nil.
type Sources struct {
	FS   FS
	Path string
	// ManagedPath is the managed file, which an administrator owns and the
	// agent cannot write. It is applied after every other layer, so what it
	// sets cannot be changed from below. Empty means no managed layer.
	ManagedPath string
	Getenv      func(string) string
	// Flags maps key names to values from command line flags.
	Flags map[string]string
}

// Defaults returns the embedded defaults. An error means the binary was built
// with a broken defaults.yml, which a test prevents.
func Defaults() (Config, error) {
	var c Config
	if err := decodeStrict(defaultsYAML, &c); err != nil {
		return Config{}, fmt.Errorf("embedded defaults: %w", err)
	}
	if err := Validate(c); err != nil {
		return Config{}, fmt.Errorf("embedded defaults: %w", err)
	}
	return c, nil
}

// decodeStrict decodes with unknown keys rejected, into the values already in dst.
func decodeStrict(data []byte, dst *Config) error {
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	if err := dec.Decode(dst); err != nil && !errors.Is(err, io.EOF) {
		return fmt.Errorf("decode: %w", err)
	}
	return nil
}

// Resolve loads the configuration. A missing user file is not an error. Any
// other problem is, and it names the key, so the caller can fail closed
// instead of guessing what the user meant.
func Resolve(s Sources) (Resolved, error) {
	cfg, err := Defaults()
	if err != nil {
		return Resolved{}, err
	}
	res := Resolved{Config: cfg, Origins: map[string]Origin{}, Path: s.Path}
	for _, k := range Keys() {
		res.Origins[k.Name] = OriginDefault
	}
	if err := res.applyFile(s); err != nil {
		return Resolved{}, err
	}
	if err := res.applyEnv(s.Getenv); err != nil {
		return Resolved{}, err
	}
	if err := res.applyFlags(s.Flags); err != nil {
		return Resolved{}, err
	}
	if err := res.applyManaged(s); err != nil {
		return Resolved{}, err
	}
	return res, nil
}

func (r *Resolved) applyFile(s Sources) error {
	if s.FS == nil || s.Path == "" {
		return nil
	}
	data, err := s.FS.ReadFile(s.Path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return &KeyError{Code: CodeBadFile, Value: err.Error(), Want: s.Path}
	}
	present, cfg, err := parseFile(data, r.Config, s.Path, false)
	if err != nil {
		return err
	}
	r.Config, r.FileExists = cfg, true
	for name := range present {
		r.Origins[name] = OriginFile
	}
	return nil
}

// applyManaged layers the managed file over everything else. A file that
// exists but cannot be read or parsed is an error: the caller fails closed
// instead of running without the rules an administrator set.
func (r *Resolved) applyManaged(s Sources) error {
	if s.FS == nil || s.ManagedPath == "" {
		return nil
	}
	r.ManagedPath = s.ManagedPath
	data, err := s.FS.ReadFile(s.ManagedPath)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return &KeyError{Code: CodeBadFile, Value: err.Error(), Want: s.ManagedPath}
	}
	present, cfg, err := parseFile(data, r.Config, s.ManagedPath, true)
	if err != nil {
		return err
	}
	r.Config, r.ManagedExists = cfg, true
	for name := range present {
		r.Origins[name] = OriginManaged
	}
	return nil
}

func (r *Resolved) applyEnv(getenv func(string) string) error {
	if getenv == nil {
		return nil
	}
	for _, k := range Keys() {
		if v := getenv(k.Env); v != "" {
			if err := k.Set(&r.Config, v); err != nil {
				return err
			}
			r.Origins[k.Name] = OriginEnv
		}
	}
	return nil
}

func (r *Resolved) applyFlags(flags map[string]string) error {
	names := make([]string, 0, len(flags))
	for n := range flags {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, n := range names {
		k, ok := Lookup(n)
		if !ok {
			return &KeyError{Key: n, Code: CodeUnknownKey, Value: n}
		}
		if err := k.Set(&r.Config, flags[n]); err != nil {
			return err
		}
		r.Origins[n] = OriginFlag
	}
	return nil
}

// parseFile checks the file against the key registry (so every error names a
// key), decodes it strictly over base and validates the result. It returns the
// set of keys the file defines.
func parseFile(data []byte, base Config, path string, managed bool) (map[string]bool, Config, error) {
	if len(data) > maxFileBytes {
		return nil, base, &KeyError{Code: CodeBadFile, Value: "file too large", Want: path}
	}
	var doc yaml.Node
	if err := yaml.Unmarshal(data, &doc); err != nil {
		return nil, base, &KeyError{Code: CodeBadFile, Value: err.Error(), Want: path}
	}
	// An older file is upgraded in memory only. This function runs in the hook,
	// which never writes a user file, and `zaslon migrate` is the one writer.
	data, err := upgraded(path, data, &doc)
	if err != nil {
		return nil, base, err
	}
	present := map[string]bool{}
	if len(doc.Content) > 0 {
		if err := checkNode(doc.Content[0], "", present, managed); err != nil {
			return nil, base, err
		}
	}
	cfg := base
	if err := decodeStrict(data, &cfg); err != nil {
		return nil, base, &KeyError{Code: CodeBadFile, Value: err.Error(), Want: path}
	}
	if err := Validate(cfg); err != nil {
		return nil, base, err
	}
	return present, cfg, nil
}

// upgraded brings a decoded file to the current format. It replaces *doc by the
// upgraded tree and returns the matching bytes. Files that are current come back
// untouched. A newer file is an error that names the file.
func upgraded(path string, data []byte, doc *yaml.Node) ([]byte, error) {
	if len(doc.Content) > 0 && doc.Content[0].Kind != yaml.MappingNode {
		return data, nil // checkNode reports the wrong type with the key wording
	}
	up, rep, err := Format().Upgrade(path, doc)
	if err != nil {
		return nil, err
	}
	if !rep.Changed() {
		return data, nil
	}
	out, err := migrate.Encode(up)
	if err != nil {
		return nil, err
	}
	*doc = *up
	return out, nil
}

// checkNode walks a mapping and checks every key and its YAML type.
func checkNode(n *yaml.Node, prefix string, present map[string]bool, managed bool) error {
	if n.Kind != yaml.MappingNode {
		return &KeyError{Key: strings.TrimSuffix(prefix, "."), Code: CodeWrongType, Want: "section"}
	}
	for i := 0; i+1 < len(n.Content); i += 2 {
		if err := checkEntry(prefix+n.Content[i].Value, n.Content[i+1], present, managed); err != nil {
			return err
		}
	}
	return nil
}

// checkEntry checks one key of a mapping, recursing into sections.
func checkEntry(name string, val *yaml.Node, present map[string]bool, managed bool) error {
	switch {
	case name == versionKey:
		return nil // checked by the migration, it is the format and not a setting
	case name == lockKey && managed:
		return checkLock(val) // only the managed file can lock, any other file gets unknown_key
	case name == authKey && managed:
		return checkAuth(val) // only the managed file can require the factor
	case name == presenceKey && managed:
		return checkPresence(val) // only the managed file can change the proof of presence
	}
	if k, ok := Lookup(name); ok {
		if err := checkLeaf(k, val); err != nil {
			return err
		}
		present[name] = true
		return nil
	}
	if !isSection(name) {
		return &KeyError{Key: name, Code: CodeUnknownKey, Value: name}
	}
	return checkNode(val, name+".", present, managed)
}

// checkLock checks the YAML type of the lock field.
func checkLock(n *yaml.Node) error {
	if n.Kind != yaml.ScalarNode || n.ShortTag() != "!!bool" {
		return &KeyError{Key: lockKey, Code: CodeWrongType, Want: string(KindBool)}
	}
	return nil
}

// checkAuth checks the auth section: a mapping whose only field is a boolean.
func checkAuth(n *yaml.Node) error {
	if n.Kind != yaml.MappingNode {
		return &KeyError{Key: authKey, Code: CodeWrongType, Want: "section"}
	}
	for i := 0; i+1 < len(n.Content); i += 2 {
		key, val := n.Content[i].Value, n.Content[i+1]
		if key != authRequiredKey {
			return &KeyError{Key: authKey + "." + key, Code: CodeUnknownKey, Value: authKey + "." + key}
		}
		if val.Kind != yaml.ScalarNode || val.ShortTag() != "!!bool" {
			return &KeyError{Key: authKey + "." + key, Code: CodeWrongType, Want: string(KindBool)}
		}
	}
	return nil
}

// checkPresence checks the presence section: required is a boolean, the two
// strengths are the words weak or strong.
func checkPresence(n *yaml.Node) error {
	if n.Kind != yaml.MappingNode {
		return &KeyError{Key: presenceKey, Code: CodeWrongType, Want: "section"}
	}
	for i := 0; i+1 < len(n.Content); i += 2 {
		key, val := n.Content[i].Value, n.Content[i+1]
		if err := checkPresenceField(key, val); err != nil {
			return err
		}
	}
	return nil
}

// checkPresenceField checks one field of the presence section.
func checkPresenceField(key string, val *yaml.Node) error {
	full := presenceKey + "." + key
	wrong := func(want string) error { return &KeyError{Key: full, Code: CodeWrongType, Want: want} }
	switch key {
	case "required":
		if val.Kind != yaml.ScalarNode || val.ShortTag() != "!!bool" {
			return wrong(string(KindBool))
		}
	case "grace":
		if !graceDuration(val) {
			return wrong("a duration of 0 or more, such as 5m")
		}
	case "terminal_strength", "ui_strength":
		if val.Kind != yaml.ScalarNode || !strengthWord(val.Value, key == "terminal_strength") {
			return wrong("weak or strong, and auto for terminal_strength")
		}
	default:
		return &KeyError{Key: full, Code: CodeUnknownKey, Value: full}
	}
	return nil
}

// graceDuration says whether the node is a duration of 0 or more.
func graceDuration(val *yaml.Node) bool {
	d, err := time.ParseDuration(val.Value)
	return val.Kind == yaml.ScalarNode && err == nil && d >= 0
}

// strengthWord says whether v is a strength: weak or strong, and auto where
// the field allows it.
func strengthWord(v string, allowAuto bool) bool {
	return v == "weak" || v == "strong" || allowAuto && v == "auto"
}

func isSection(name string) bool {
	for _, k := range Keys() {
		if strings.HasPrefix(k.Name, name+".") {
			return true
		}
	}
	return false
}

// yamlTag is the tag a scalar of each kind must have.
func yamlTag(k Kind) string {
	switch k {
	case KindBool:
		return "!!bool"
	case KindInt:
		return "!!int"
	case KindString, KindList:
		return "!!str"
	default:
		return "!!str"
	}
}

func checkLeaf(k Key, n *yaml.Node) error {
	if k.Kind == KindList {
		if n.Kind != yaml.SequenceNode {
			return k.err(CodeWrongType, "", "a list of strings")
		}
		for _, item := range n.Content {
			if item.Kind != yaml.ScalarNode || item.ShortTag() != "!!str" {
				return k.err(CodeWrongType, "", "a list of strings")
			}
		}
		return nil
	}
	if n.Kind != yaml.ScalarNode || n.ShortTag() != yamlTag(k.Kind) {
		return k.err(CodeWrongType, "", string(k.Kind))
	}
	return nil
}

// Rows returns every key with its effective value and origin, in key order.
func (r Resolved) Rows() []Row {
	keys := Keys()
	rows := make([]Row, 0, len(keys))
	for _, k := range keys {
		rows = append(rows, Row{Key: k.Name, Value: k.Get(r.Config), Origin: r.Origins[k.Name]})
	}
	return rows
}
