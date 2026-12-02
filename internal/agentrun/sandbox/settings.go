package sandbox

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/lukassto/zaslon/internal/agentrun/spec"
)

type hookEntry struct {
	Type      string `json:"type"`
	Command   string `json:"command"`
	Timeout   int    `json:"timeout"`
	OnFailure string `json:"onFailure,omitempty"`
}

type matcherGroup struct {
	Matcher string      `json:"matcher,omitempty"`
	Hooks   []hookEntry `json:"hooks"`
}

type settingsDoc struct {
	Hooks map[string][]matcherGroup `json:"hooks"`
}

// Quote quotes one word for a POSIX shell.
func Quote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

func quoteAll(words []string) string {
	q := make([]string, len(words))
	for i, w := range words {
		q[i] = Quote(w)
	}
	return strings.Join(q, " ")
}

func resolve(root, p string) string {
	if filepath.IsAbs(p) {
		return p
	}
	return filepath.Join(root, p)
}

// HookCommands returns the shell command of every hook of the guard, in the
// order of the guard's hook list.
func HookCommands(g spec.Guard, l Layout, self, repoRoot string) []string {
	if g.Kind == spec.KindBuiltin {
		words := []string{self, "hook", "--builtin", g.Builtin, "--log", l.HookLog}
		if g.Spec != "" {
			words = append(words, "--spec", resolve(repoRoot, g.Spec))
		}
		return []string{quoteAll(words)}
	}
	out := make([]string, 0, len(g.Hooks))
	for _, h := range g.Hooks {
		words := []string{self, "hook", "--home", l.Home}
		if h.Log {
			words = append(words, "--log", l.HookLog)
		}
		words = append(words, "--", resolve(repoRoot, g.Binary))
		out = append(out, quoteAll(append(words, h.Args...)))
	}
	return out
}

func writeSettings(l Layout, in Input) error {
	cmds := HookCommands(in.Guard, l, in.Self, in.RepoRoot)
	doc := settingsDoc{Hooks: map[string][]matcherGroup{}}
	if in.Guard.Kind == spec.KindBuiltin {
		doc.Hooks["PreToolUse"] = []matcherGroup{{Matcher: "*", Hooks: []hookEntry{{Type: "command", Command: cmds[0], Timeout: 10}}}}
	} else {
		for i, h := range in.Guard.Hooks {
			doc.Hooks[h.Event] = append(doc.Hooks[h.Event], matcherGroup{Matcher: h.Matcher, Hooks: []hookEntry{{Type: "command", Command: cmds[i], Timeout: h.Timeout, OnFailure: h.OnFailure}}})
		}
	}
	data, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return fmt.Errorf("encoding settings: %w", err)
	}
	if err := os.WriteFile(l.Settings, data, 0o600); err != nil {
		return fmt.Errorf("writing settings: %w", err)
	}
	return nil
}
