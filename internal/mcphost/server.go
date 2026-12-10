package mcphost

import (
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
)

// parseServer reads one table entry. Keys are matched exactly, because the
// host does so, and a key that differs in case must not count as the one the
// host reads. Anything that cannot be read makes the entry invalid, never the
// file.
func parseServer(scope Scope, project, name string, raw json.RawMessage, lim Limits) Definition {
	def := Definition{Scope: scope, Name: name, Project: project}
	invalid := func(reason string) Definition {
		return Definition{Scope: scope, Name: name, Project: project, Invalid: true, Reason: reason}
	}
	if len(name) > lim.MaxString {
		return invalid("server name too long")
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(raw, &fields); err != nil || fields == nil {
		return invalid("entry is not an object")
	}
	if err := def.readLaunch(fields, lim); err != nil {
		return invalid(err.Error())
	}
	if err := def.readTables(fields, lim); err != nil {
		return invalid(err.Error())
	}
	if def.Command == "" && def.URL == "" {
		return invalid("neither command nor url")
	}
	return def
}

func (d *Definition) readLaunch(fields map[string]json.RawMessage, lim Limits) error {
	for _, f := range []struct {
		key string
		dst *string
	}{{"type", &d.Type}, {"command", &d.Command}, {"url", &d.URL}, {"headersHelper", &d.HeadersHelper}} {
		raw, ok := fields[f.key]
		if !ok {
			continue
		}
		if err := json.Unmarshal(raw, f.dst); err != nil {
			return fmt.Errorf("%s is not a string", f.key)
		}
		if len(*f.dst) > lim.MaxString {
			return fmt.Errorf("%s too long", f.key)
		}
	}
	if raw, ok := fields["args"]; ok {
		if err := json.Unmarshal(raw, &d.Args); err != nil {
			return errors.New("args is not a list of strings")
		}
		if len(d.Args) > lim.MaxArgs {
			return errors.New("too many args")
		}
		for _, a := range d.Args {
			if len(a) > lim.MaxString {
				return errors.New("an argument is too long")
			}
		}
	}
	return nil
}

func (d *Definition) readTables(fields map[string]json.RawMessage, lim Limits) error {
	if raw, ok := fields["env"]; ok {
		if err := json.Unmarshal(raw, &d.Env); err != nil {
			return errors.New("env is not a table of strings")
		}
		if len(d.Env) > lim.MaxEnv {
			return errors.New("too many env entries")
		}
		for k, v := range d.Env {
			if k == "" || strings.ContainsAny(k, "=\x00") || len(k) > lim.MaxString || len(v) > lim.MaxString {
				return errors.New("an env entry is not usable")
			}
		}
	}
	if raw, ok := fields["headers"]; ok {
		var headers map[string]json.RawMessage
		if err := json.Unmarshal(raw, &headers); err != nil {
			return errors.New("headers is not a table")
		}
		if len(headers) > lim.MaxHeaders {
			return errors.New("too many headers")
		}
		for k := range headers {
			if len(k) > lim.MaxString {
				return errors.New("a header name is too long")
			}
			d.HeaderNames = append(d.HeaderNames, k)
		}
		sort.Strings(d.HeaderNames)
	}
	return nil
}
