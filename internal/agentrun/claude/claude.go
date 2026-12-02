// Package claude builds the command line of a headless Claude Code run and
// reads its stream-json output.
package claude

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"strconv"
	"strings"
)

// Options are the flags of one run.
type Options struct {
	Model          string
	MaxTurns       int
	SettingsPath   string
	SettingSources string
	PermissionMode string
	Tools          []string
	ExtraFlags     []string
}

// Args returns the arguments for `claude -p`. The prompt goes in through
// stdin, so a variadic flag can never swallow it. Every source of ambient
// behaviour is switched off: no session file, no MCP server except the ones
// given (none), no slash commands, and only the listed settings sources.
func Args(o Options) []string {
	tools := strings.Join(o.Tools, ",")
	args := make([]string, 0, 24+len(o.ExtraFlags))
	args = append(args,
		"-p",
		"--model", o.Model,
		"--output-format", "stream-json", "--verbose",
		"--max-turns", strconv.Itoa(o.MaxTurns),
		"--settings", o.SettingsPath,
		"--setting-sources", o.SettingSources,
		"--strict-mcp-config",
		"--no-session-persistence",
		"--permission-mode", o.PermissionMode,
		"--tools", tools,
		"--allowedTools", tools,
	)
	return append(args, o.ExtraFlags...)
}

// Result is what the stream of one run says.
type Result struct {
	Found             bool
	IsError           bool
	Subtype           string
	Answer            string
	Turns             int
	CostUSD           float64
	InputTokens       int
	OutputTokens      int
	CacheCreateTokens int
	CacheReadTokens   int
	// MCPServers and ExternalPlugins come from the init event and show
	// whether the run really was isolated.
	MCPServers      int
	ExternalPlugins int
}

type usage struct {
	Input       int `json:"input_tokens"`
	Output      int `json:"output_tokens"`
	CacheCreate int `json:"cache_creation_input_tokens"`
	CacheRead   int `json:"cache_read_input_tokens"`
}

type event struct {
	Type       string            `json:"type"`
	Subtype    string            `json:"subtype"`
	IsError    bool              `json:"is_error"`
	Result     string            `json:"result"`
	NumTurns   int               `json:"num_turns"`
	Cost       float64           `json:"total_cost_usd"`
	Usage      usage             `json:"usage"`
	MCPServers []json.RawMessage `json:"mcp_servers"`
	Plugins    []struct {
		Source string `json:"source"`
	} `json:"plugins"`
}

// ErrNoResult is returned when the stream has no result event, for example
// after a kill.
var ErrNoResult = errors.New("stream has no result event")

// builtinSuffix marks the plugins that ship inside Claude Code.
const builtinSuffix = "@builtin"

// Parse reads stream-json output. Lines that are not JSON are skipped, the
// harness prints a warning about stdin on stderr only, but a tool may print.
func Parse(stdout []byte) (Result, error) {
	var r Result
	sc := bufio.NewScanner(bytes.NewReader(stdout))
	sc.Buffer(make([]byte, 0, 64<<10), 8<<20)
	for sc.Scan() {
		var e event
		if json.Unmarshal(sc.Bytes(), &e) != nil {
			continue
		}
		switch {
		case e.Type == "system" && e.Subtype == "init":
			r.MCPServers = len(e.MCPServers)
			r.ExternalPlugins = countExternal(e)
		case e.Type == "result":
			fill(&r, e)
		}
	}
	if err := sc.Err(); err != nil {
		return r, err //nolint:wrapcheck // a scanner error is already descriptive.
	}
	if !r.Found {
		return r, ErrNoResult
	}
	return r, nil
}

func countExternal(e event) int {
	n := 0
	for _, p := range e.Plugins {
		if !strings.HasSuffix(p.Source, builtinSuffix) {
			n++
		}
	}
	return n
}

func fill(r *Result, e event) {
	r.Found, r.IsError, r.Subtype, r.Answer = true, e.IsError, e.Subtype, e.Result
	r.Turns, r.CostUSD = e.NumTurns, e.Cost
	r.InputTokens, r.OutputTokens = e.Usage.Input, e.Usage.Output
	r.CacheCreateTokens, r.CacheReadTokens = e.Usage.CacheCreate, e.Usage.CacheRead
}
