package config

import (
	"reflect"
	"strconv"
	"strings"
)

// Kind is the value type of a key.
type Kind string

// Key kinds.
const (
	KindString Kind = "string"
	KindBool   Kind = "bool"
	KindInt    Kind = "int"
	KindList   Kind = "list"
)

// Key describes one setting. The registry is derived from the Config struct
// by reflection, so a field that is added to Config is a key at once, and the
// tests fail until it has a validator decision, a default and a description.
type Key struct {
	Name string
	Kind Kind
	// Env is the environment variable that overrides the key.
	Env   string
	index []int
}

// Keys returns every key in declaration order.
func Keys() []Key {
	var keys []Key
	walk(reflect.TypeFor[Config](), nil, "", &keys)
	return keys
}

func walk(t reflect.Type, index []int, prefix string, out *[]Key) {
	for i := range t.NumField() {
		f := t.Field(i)
		name := f.Tag.Get("yaml")
		if name == "" || f.Tag.Get("key") == "-" {
			continue
		}
		if prefix != "" {
			name = prefix + "." + name
		}
		idx := append(append([]int(nil), index...), i)
		if f.Type.Kind() == reflect.Struct {
			walk(f.Type, idx, name, out)
			continue
		}
		*out = append(*out, Key{Name: name, Kind: kindOf(f.Type), Env: envName(name), index: idx})
	}
}

func kindOf(t reflect.Type) Kind {
	switch t.Kind() { //nolint:exhaustive // every other reflect kind is a string key
	case reflect.Bool:
		return KindBool
	case reflect.Int:
		return KindInt
	case reflect.Slice:
		return KindList
	default:
		return KindString
	}
}

// envName maps hook.max_input_bytes to ZASLON_HOOK_MAX_INPUT_BYTES.
func envName(key string) string {
	return "ZASLON_" + strings.ToUpper(strings.ReplaceAll(key, ".", "_"))
}

// Lookup finds a key by name.
func Lookup(name string) (Key, bool) {
	for _, k := range Keys() {
		if k.Name == name {
			return k, true
		}
	}
	return Key{}, false
}

func (k Key) field(c *Config) reflect.Value {
	return reflect.ValueOf(c).Elem().FieldByIndex(k.index)
}

func (k Key) err(code, value, want string) *KeyError {
	return &KeyError{Key: k.Name, Code: code, Value: value, Want: want}
}

// Get renders the value of the key. Lists are joined with commas.
func (k Key) Get(c Config) string {
	v := k.field(&c)
	switch k.Kind {
	case KindBool:
		return strconv.FormatBool(v.Bool())
	case KindInt:
		return strconv.FormatInt(v.Int(), 10)
	case KindList:
		list, _ := v.Interface().([]string)
		return strings.Join(list, ",")
	case KindString:
		return v.String()
	default:
		return v.String()
	}
}

// Set parses raw for the key, validates it and stores it in c. On an error c
// is unchanged.
func (k Key) Set(c *Config, raw string) error {
	next := *c
	if err := k.assign(&next, raw); err != nil {
		return err
	}
	if err := k.validate(next); err != nil {
		return err
	}
	*c = next
	return nil
}

func (k Key) assign(c *Config, raw string) *KeyError {
	v := k.field(c)
	switch k.Kind {
	case KindBool:
		b, err := strconv.ParseBool(raw)
		if err != nil {
			return k.err(CodeBadBool, raw, "true, false")
		}
		v.SetBool(b)
	case KindInt:
		n, err := strconv.Atoi(strings.TrimSpace(raw))
		if err != nil {
			return k.err(CodeBadInt, raw, "")
		}
		v.SetInt(int64(n))
	case KindList:
		v.Set(reflect.ValueOf(splitList(raw)))
	case KindString:
		v.SetString(raw)
	}
	return nil
}

func splitList(raw string) []string {
	out := []string{}
	for p := range strings.SplitSeq(raw, ",") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

// Validate checks every key of c and returns the first failure.
func Validate(c Config) error {
	for _, k := range Keys() {
		if err := k.validate(c); err != nil {
			return err
		}
	}
	return nil
}

// validate runs the key's validator. A nil *KeyError becomes a nil error.
func (k Key) validate(c Config) error {
	check, ok := validators()[k.Name]
	if !ok {
		return nil
	}
	if err := check(k, k.Get(c)); err != nil {
		return err
	}
	return nil
}
