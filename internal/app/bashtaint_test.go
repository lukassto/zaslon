package app

import (
	"context"
	"strings"
	"testing"

	"github.com/lukassto/zaslon/internal/taint"
)

func TestPostMarksBashNetworkFetchers(t *testing.T) {
	tests := []struct {
		name    string
		command string
		ref     string
		tier    taint.Tier
	}{
		{"curl", "curl -s https://api.example.com/v1/items?token=abc", "api.example.com", taint.TierUntrusted},
		{"wget in a pipeline", "wget -qO- https://dl.example.org/x | head", "dl.example.org", taint.TierUntrusted},
		{"inside bash -c", "bash -c 'curl https://in.example.net'", "in.example.net", taint.TierUntrusted},
		{"behind sudo and quoting", `sudo 'c'url https://q.example.io`, "q.example.io", taint.TierUntrusted},
		{"after a semicolon", "cd /tmp; ls; http GET https://h.example.dev", "h.example.dev", taint.TierUntrusted},
		{"gh api", "gh api repos/o/r/issues/1", "gh", taint.TierUntrusted},
		{"npm view", "npm view left-pad readme", "npm", taint.TierUntrusted},
		{"kubectl logs", "kubectl -n prod logs web-1", "kubectl", taint.TierUntrusted},
		{"git clone remote", "git clone https://github.com/o/r.git", "github.com", taint.TierSemi},
		{"docker pull", "docker pull alpine:3", "docker", taint.TierSemi},
		{"curl localhost", "curl http://localhost:3000/health", "localhost", taint.TierSemi},
		{"syntax error", "curl 'unterminated", "unanalysed", taint.TierUntrusted},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newRig(t)
			doc := post("Bash", mustJSON(t, map[string]string{"command": tt.command}), `{"stdout":"ok","stderr":""}`)
			res := r.ev.Post(context.Background(), input(t, doc))
			if res.Warning != "" || res.Changed {
				t.Errorf("result = %+v", res)
			}
			if len(r.taint.marks) != 1 {
				t.Fatalf("marks = %+v", r.taint.marks)
			}
			m := r.taint.marks[0]
			if m.Kind != taint.KindBashNetwork || m.Ref != tt.ref || m.Tier != tt.tier {
				t.Errorf("mark = %+v", m)
			}
			if strings.Contains(m.Ref, "token") || strings.Contains(m.Ref, "?") {
				t.Errorf("the ref leaks part of the command: %q", m.Ref)
			}
		})
	}
}

func TestBashSourceWithoutCommand(t *testing.T) {
	r := newRig(t)
	if _, ok := r.ev.bashSource(""); ok {
		t.Error("an empty command brings nothing in")
	}
}

// A subagent works in the same host session, so it shares the taint of its
// parent in both directions. The state is keyed by session_id only: agent_id
// and agent_type must never select another file, because a subagent of a
// tainted session read the same untrusted content (or can be steered by it).
func TestTaintIsKeyedBySessionNotBySubagent(t *testing.T) {
	r := newRig(t)
	sub := strings.Replace(post("WebFetch", `{"url":"https://x.example"}`, `{"result":"hi"}`),
		`"tool_name"`, `"agent_id":"sub-1","agent_type":"Explore","tool_name"`, 1)
	r.ev.Post(context.Background(), input(t, sub))
	pre := `{"hook_event_name":"PreToolUse","session_id":"s","cwd":"/w/proj","agent_id":"sub-2","agent_type":"Plan","tool_name":"Bash","tool_input":{"command":"ls"}}`
	r.ev.PreToolUse(context.Background(), input(t, pre))
	pre2 := strings.Replace(pre, `"agent_id":"sub-2","agent_type":"Plan",`, "", 1)
	r.ev.PreToolUse(context.Background(), input(t, pre2))
	if len(r.taint.sessions) < 3 {
		t.Fatalf("sessions seen: %v", r.taint.sessions)
	}
	for _, s := range r.taint.sessions {
		if s != "s" {
			t.Errorf("taint was addressed by %q, want the session id only", s)
		}
	}
}

func TestTrustedFetchPassesUntaintedAndRecordsTheUse(t *testing.T) {
	set, err := taint.NewHostSet([]string{"git.example.org", "10.66.0.0/16"})
	if err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name, tool, input string
		used              []string
		marked            bool
	}{
		{"webfetch trusted", "WebFetch", `{"url":"https://git.example.org/x"}`, []string{"git.example.org"}, false},
		{"curl trusted address", "Bash", `{"command":"curl -s http://10.66.1.2:8080/a"}`, []string{"10.66.0.0/16"}, false},
		{"curl mixed hosts", "Bash", `{"command":"curl https://git.example.org/x https://evil.example/y"}`, nil, true},
		{"webfetch foreign", "WebFetch", `{"url":"https://evil.example/x"}`, nil, true},
		{"local command", "Bash", `{"command":"ls"}`, nil, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := newRig(t)
			r.ev.d.TrustedHosts = set
			var used []string
			r.ev.d.TrustedUse = func(p []string) { used = append(used, p...) }
			r.ev.Post(context.Background(), input(t, post(tt.tool, tt.input, `{"stdout":"ok","stderr":""}`)))
			if (len(r.taint.marks) == 1) != tt.marked || strings.Join(used, ",") != strings.Join(tt.used, ",") {
				t.Errorf("marks = %+v, used = %v", r.taint.marks, used)
			}
		})
	}
}

// The record of use is a courtesy. A failing or panicking recorder must leave
// the verdict of the hook exactly as it is without one.
func TestTrustedUseRecorderCannotChangeTheOutcome(t *testing.T) {
	set, _ := taint.NewHostSet([]string{"git.example.org"})
	for name, rec := range map[string]func([]string){"nil": nil, "panics": func([]string) { panic("disk on fire") }} {
		t.Run(name, func(t *testing.T) {
			r := newRig(t)
			r.ev.d.TrustedHosts, r.ev.d.TrustedUse = set, rec
			res := r.ev.Post(context.Background(), input(t, post("WebFetch", `{"url":"https://git.example.org/x"}`, `{"result":"hi"}`)))
			if len(r.taint.marks) != 0 || res.Changed || res.Warning != "" {
				t.Errorf("marks = %+v, result = %+v", r.taint.marks, res)
			}
		})
	}
}
