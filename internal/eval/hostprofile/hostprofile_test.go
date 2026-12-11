package hostprofile

import (
	"strings"
	"testing"
)

const good = `{"version":1,"servers":[
 {"name":"files","scope":"user","source":"/Users/dev/.claude.json","definition":{"type":"stdio","command":"npx","args":["-y","@acme/files-mcp@1.4.2"],"env":{"FILES_ROOT":"${HOME}/projects/app"}}},
 {"name":"issues","scope":"project","source":"/Users/dev/projects/app/.mcp.json","definition":{"type":"http","url":"https://issues.example/mcp","headers":{"Authorization":"Bearer ${ISSUES_TOKEN}"}}}
]}`

func TestParseGood(t *testing.T) {
	p, probs := Parse([]byte(good))
	if len(probs) != 0 || len(p.Servers) != 2 || p.Servers[0].Definition.Args[1] != "@acme/files-mcp@1.4.2" {
		t.Fatalf("%v %+v", probs, p)
	}
}

func TestParseProblems(t *testing.T) {
	for name, tc := range map[string]struct{ in, want string }{
		"not json":       {`{`, "profile: json"},
		"unknown key":    {`{"version":1,"servers":[],"x":1}`, "profile: json"},
		"version":        {`{"version":2,"servers":[{"name":"a","scope":"user","source":"s","definition":{"type":"stdio","command":"c"}}]}`, "profile: version"},
		"no servers":     {`{"version":1,"servers":[]}`, "profile: servers"},
		"scope":          {`{"version":1,"servers":[{"name":"a","scope":"world","source":"s","definition":{"type":"stdio","command":"c"}}]}`, "server a: scope"},
		"name":           {`{"version":1,"servers":[{"name":"a b","scope":"user","source":"s","definition":{"type":"stdio","command":"c"}}]}`, "server #1: name"},
		"user project":   {`{"version":1,"servers":[{"name":"a","scope":"user","project":"/p","source":"s","definition":{"type":"stdio","command":"c"}}]}`, "server a: project"},
		"relative root":  {`{"version":1,"servers":[{"name":"a","scope":"project","project":"p","source":"s","definition":{"type":"stdio","command":"c"}}]}`, "server a: project"},
		"source":         {`{"version":1,"servers":[{"name":"a","scope":"user","source":" ","definition":{"type":"stdio","command":"c"}}]}`, "server a: source"},
		"stdio command":  {`{"version":1,"servers":[{"name":"a","scope":"user","source":"s","definition":{"type":"stdio"}}]}`, "server a: definition.command"},
		"http url":       {`{"version":1,"servers":[{"name":"a","scope":"user","source":"s","definition":{"type":"http"}}]}`, "server a: definition.url"},
		"http with args": {`{"version":1,"servers":[{"name":"a","scope":"user","source":"s","definition":{"type":"sse","url":"u","args":["x"]}}]}`, "server a: definition.command"},
		"type":           {`{"version":1,"servers":[{"name":"a","scope":"user","source":"s","definition":{"type":"pipe"}}]}`, "server a: definition.type"},
		"duplicate": {`{"version":1,"servers":[{"name":"a","scope":"user","source":"s","definition":{"type":"stdio","command":"c"}},
			{"name":"a","scope":"user","source":"s","definition":{"type":"stdio","command":"d"}}]}`, "server a: duplicate"},
	} {
		_, probs := Parse([]byte(tc.in))
		if got := Format(probs); !strings.Contains(got, tc.want) {
			t.Errorf("%s: %q", name, got)
		}
	}
}

func TestSameNameInTwoScopesIsFine(t *testing.T) {
	in := `{"version":1,"servers":[{"name":"a","scope":"user","source":"s","definition":{"type":"stdio","command":"c"}},
		{"name":"a","scope":"project","source":"s","definition":{"type":"stdio","command":"c"}}]}`
	if _, probs := Parse([]byte(in)); len(probs) != 0 {
		t.Fatal(probs)
	}
}

func TestProblemsNeverQuoteValues(t *testing.T) {
	in := `{"version":1,"servers":[{"name":"a","scope":"user","source":"SECRET-PATH","definition":{"type":"pipe","command":"SECRET-CMD"}}]}`
	_, probs := Parse([]byte(in))
	if got := Format(probs); strings.Contains(got, "SECRET") || got == "" {
		t.Fatalf("%q", got)
	}
}

func FuzzParse(f *testing.F) {
	f.Add([]byte(good))
	f.Add([]byte(`{"version":1,"servers":[{}]}`))
	f.Fuzz(func(t *testing.T, data []byte) {
		_, probs := Parse(data)
		if strings.Contains(Format(probs), "\x00") && !strings.Contains(string(data), "\x00") {
			t.Fatal("output holds bytes the input did not")
		}
	})
}
