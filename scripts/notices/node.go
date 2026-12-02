package main

import (
	"errors"
	"fmt"
	"slices"
	"strconv"
)

var errConfig = errors.New("config")

func cfgErr(format string, args ...any) error {
	return fmt.Errorf("%w: %s", errConfig, fmt.Sprintf(format, args...))
}

// mapOf checks that n is a map whose keys are all in allowed.
func mapOf(n *node, ctx string, allowed ...string) error {
	if n.kind != kindMap {
		return cfgErr("%s: expected a map", ctx)
	}
	for _, k := range n.keys {
		if !slices.Contains(allowed, k) {
			return cfgErr("%s: unknown key %q", ctx, k)
		}
	}
	return nil
}

func scalarField(n *node, key, ctx string) (string, error) {
	f, ok := n.fields[key]
	if !ok {
		return "", nil
	}
	if f.kind != kindScalar {
		return "", cfgErr("%s.%s: expected a single value", ctx, key)
	}
	return f.scalar, nil
}

// requiredString returns a non-empty string field.
func requiredString(n *node, key, ctx string) (string, error) {
	v, err := scalarField(n, key, ctx)
	if err != nil {
		return "", err
	}
	if v == "" {
		return "", cfgErr("%s.%s: required", ctx, key)
	}
	return v, nil
}

func boolField(n *node, key, ctx string) (bool, error) {
	v, err := requiredString(n, key, ctx)
	if err != nil {
		return false, err
	}
	b, perr := strconv.ParseBool(v)
	if perr != nil {
		return false, cfgErr("%s.%s: expected true or false", ctx, key)
	}
	return b, nil
}

// stringList returns a list of scalars. A missing key is an empty list.
func stringList(n *node, key, ctx string) ([]string, error) {
	f, ok := n.fields[key]
	if !ok {
		return nil, nil
	}
	if f.kind != kindList {
		return nil, cfgErr("%s.%s: expected a list", ctx, key)
	}
	out := make([]string, 0, len(f.items))
	for _, it := range f.items {
		if it.kind != kindScalar || it.scalar == "" {
			return nil, cfgErr("%s.%s: expected plain values", ctx, key)
		}
		out = append(out, it.scalar)
	}
	return out, nil
}

// mapList returns the items of a list of maps. A missing key is an empty list.
func mapList(n *node, key, ctx string) ([]*node, error) {
	f, ok := n.fields[key]
	if !ok {
		return nil, nil
	}
	if f.kind != kindList {
		return nil, cfgErr("%s.%s: expected a list", ctx, key)
	}
	return f.items, nil
}
