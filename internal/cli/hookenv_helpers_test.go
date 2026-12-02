package cli

import (
	"strconv"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/lukassto/zaslon/internal/config"
)

// runHook runs a hook command the way a person's setup does: the ZASLON_*
// variables of the harness stand for the settings of the config file, because
// the hook reads no such variable (see resolveHook). They are merged into the
// config file for the run and hidden from the hook environment. A test that
// wants to see the hook with live variables sets liveHookEnv.
func (h *harness) runHook(args []string) int {
	if h.liveHookEnv {
		return Run(h.t.Context(), h.env, args)
	}
	h.mergeVarsIntoConfig()
	orig := h.env.Getenv
	h.env.Getenv = func(k string) string {
		if strings.HasPrefix(k, "ZASLON_") {
			return ""
		}
		return orig(k)
	}
	defer func() { h.env.Getenv = orig }()
	return Run(h.t.Context(), h.env, args)
}

func setNested(m map[string]any, path []string, v any) {
	for _, p := range path[:len(path)-1] {
		next, ok := m[p].(map[string]any)
		if !ok {
			next = map[string]any{}
			m[p] = next
		}
		m = next
	}
	m[path[len(path)-1]] = v
}

func typed(k config.Kind, v string) any {
	switch k {
	case config.KindBool:
		return v == "true"
	case config.KindInt:
		n, _ := strconv.Atoi(v)
		return n
	case config.KindList:
		return strings.Split(v, ",")
	case config.KindString:
		return v
	}
	return v
}

// mergeVarsIntoConfig adds the ZASLON_* variables to the config file. A file
// stays byte for byte as it is when no variable is set.
func (h *harness) mergeVarsIntoConfig() {
	merged := map[string]any{}
	if old, ok := h.fs.files[h.configFile()]; ok {
		if err := yaml.Unmarshal(old, &merged); err != nil {
			return // a broken file is the test's subject, leave it alone
		}
	}
	found := false
	for _, k := range config.Keys() {
		if v := h.vars[k.Env]; v != "" {
			setNested(merged, strings.Split(k.Name, "."), typed(k.Kind, v))
			found = true
		}
	}
	if !found {
		return
	}
	data, err := yaml.Marshal(merged)
	if err != nil {
		h.t.Fatal(err)
	}
	h.setConfig(string(data))
}
