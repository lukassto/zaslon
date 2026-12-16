package main

import (
	"fmt"
	"reflect"
	"sort"
	"strconv"
	"strings"
)

// literal renders v as a Go composite literal of its own type. Zero fields are
// left out, an empty but non-nil slice or map is kept so that the generated
// value equals the decoded one under reflect.DeepEqual. Named string types
// print as plain strings, which Go converts as constants.
// ctxfactsPkg is the package whose types the generated code qualifies.
const ctxfactsPkg = "ctxfacts"

func literal(v reflect.Value) (string, error) {
	var b strings.Builder
	if err := write(&b, v, 0, false); err != nil {
		return "", err
	}
	return b.String(), nil
}

func write(b *strings.Builder, v reflect.Value, depth int, elided bool) error {
	switch v.Kind() { //nolint:exhaustive // the default rejects every kind the data does not use.
	case reflect.String:
		b.WriteString(strconv.Quote(v.String()))
	case reflect.Bool:
		b.WriteString(strconv.FormatBool(v.Bool()))
	case reflect.Int, reflect.Int64:
		b.WriteString(strconv.FormatInt(v.Int(), 10))
	case reflect.Uint32:
		b.WriteString(strconv.FormatUint(v.Uint(), 10))
	case reflect.Pointer:
		return writePtr(b, v)
	case reflect.Slice:
		return writeSlice(b, v, depth, elided)
	case reflect.Map:
		return writeMap(b, v, depth, elided)
	case reflect.Struct:
		return writeStruct(b, v, depth, elided)
	default:
		return fmt.Errorf("genbuiltin: unsupported kind %s", v.Kind())
	}
	return nil
}

func writePtr(b *strings.Builder, v reflect.Value) error {
	switch v.Elem().Kind() { //nolint:exhaustive // the default rejects every other pointer.
	case reflect.Int:
		fmt.Fprintf(b, "intPtr(%d)", v.Elem().Int())
	case reflect.Bool:
		fmt.Fprintf(b, "boolPtr(%t)", v.Elem().Bool())
	default:
		return fmt.Errorf("genbuiltin: unsupported pointer to %s", v.Elem().Kind())
	}
	return nil
}

// typeName spells a type without package qualifier, because the generated
// code lives in the package of the types. A type of the ctxfacts package is
// the one exception: the policy config embeds its settings.
func typeName(t reflect.Type) string {
	switch {
	case t.Name() != "" && strings.HasSuffix(t.PkgPath(), "/"+ctxfactsPkg):
		return ctxfactsPkg + "." + t.Name()
	case t.Name() != "":
		return t.Name()
	case t.Kind() == reflect.Slice:
		return "[]" + typeName(t.Elem())
	case t.Kind() == reflect.Map:
		return "map[" + typeName(t.Key()) + "]" + typeName(t.Elem())
	default:
		return t.String()
	}
}

// open writes the type of a composite literal unless the context elides it.
func open(b *strings.Builder, t reflect.Type, elided bool) {
	if !elided {
		b.WriteString(typeName(t))
	}
	b.WriteString("{")
}

func indent(b *strings.Builder, depth int) {
	b.WriteString("\n")
	b.WriteString(strings.Repeat("\t", depth))
}

func writeSlice(b *strings.Builder, v reflect.Value, depth int, elided bool) error {
	open(b, v.Type(), elided)
	multi := v.Type().Elem().Kind() == reflect.Struct
	for i := 0; i < v.Len(); i++ {
		if multi {
			indent(b, depth+1)
		} else if i > 0 {
			b.WriteString(", ")
		}
		if err := write(b, v.Index(i), depth+1, multi || v.Type().Elem().Kind() == reflect.Slice); err != nil {
			return err
		}
		if multi {
			b.WriteString(",")
		}
	}
	if multi && v.Len() > 0 {
		indent(b, depth)
	}
	b.WriteString("}")
	return nil
}

func writeMap(b *strings.Builder, v reflect.Value, depth int, elided bool) error {
	open(b, v.Type(), elided)
	keys := v.MapKeys()
	sort.Slice(keys, func(i, j int) bool { return keys[i].String() < keys[j].String() })
	for _, k := range keys {
		indent(b, depth+1)
		b.WriteString(strconv.Quote(k.String()) + ": ")
		el := v.MapIndex(k)
		if err := write(b, el, depth+1, el.Kind() == reflect.Slice); err != nil {
			return err
		}
		b.WriteString(",")
	}
	if len(keys) > 0 {
		indent(b, depth)
	}
	b.WriteString("}")
	return nil
}

func writeStruct(b *strings.Builder, v reflect.Value, depth int, elided bool) error {
	open(b, v.Type(), elided)
	wrote := false
	for i := 0; i < v.NumField(); i++ {
		f := v.Field(i)
		if f.IsZero() {
			continue
		}
		wrote = true
		indent(b, depth+1)
		b.WriteString(v.Type().Field(i).Name + ": ")
		if err := write(b, f, depth+1, false); err != nil {
			return err
		}
		b.WriteString(",")
	}
	if wrote {
		indent(b, depth)
	}
	b.WriteString("}")
	return nil
}
