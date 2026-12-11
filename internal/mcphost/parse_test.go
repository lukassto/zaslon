package mcphost

import (
	"errors"
	"strings"
	"testing"
)

const userFile = `{
  "numStartups": 3,
  "history": [{"a": [1, 2, {"mcpServers": {"decoy": {"command": "x"}}}]}],
  "mcpServers": {
    "gh": {"type": "stdio", "command": "npx", "args": ["-y", "gh-mcp"], "env": {"TOKEN": "${GH_TOKEN}"}},
    "web": {"type": "http", "url": "https://mcp.example/api", "headers": {"Authorization": "Bearer x", "X-A": "1"}}
  },
  "projects": {
    "/work/proj": {"allowedTools": [], "mcpServers": {"gh": {"command": "local-gh"}, "db": {"command": "psql-mcp"}}},
    "/work/other": {"mcpServers": {"other": {"command": "o"}}}
  }
}`

func names(defs []Definition) string {
	parts := make([]string, 0, len(defs))
	for _, d := range defs {
		parts = append(parts, string(d.Scope)+":"+d.Name)
	}
	return strings.Join(parts, ",")
}

func TestParse(t *testing.T) {
	for _, tc := range []struct {
		name    string
		kind    FileKind
		text    string
		project string
		want    string
	}{
		{"user and local of one project", FileUser, userFile, testProject, "user:gh,user:web,local:gh,local:db"},
		{"every project when none is named", FileUser, userFile, "", "user:gh,user:web,local:gh,local:db,local:other"},
		{"other project only", FileUser, userFile, "/work/other", "user:gh,user:web,local:other"},
		{"project path is cleaned", FileUser, userFile, "/work/proj/", "user:gh,user:web,local:gh,local:db"},
		{"project file", FileProject, `{"mcpServers":{"a":{"command":"c"}}}`, "", "project:a"},
		{"managed file", FileManaged, `{"mcpServers":{"a":{"url":"https://m.example"}}}`, "", "managed:a"},
		{"project file ignores a projects table", FileProject, `{"projects":{"/x":{"mcpServers":{"a":{"command":"c"}}}}}`, "", ""},
		{"null table", FileProject, `{"mcpServers":null}`, "", ""},
		{"last duplicate name wins", FileProject, `{"mcpServers":{"a":{"command":"one"},"a":{"command":"two"}}}`, "", "project:a"},
		{"no table", FileUser, `{}`, "", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := names(mustParse(t, tc.kind, tc.text, tc.project)); got != tc.want {
				t.Errorf("got %q, want %q", got, tc.want)
			}
		})
	}
}

func TestParseDuplicateNameKeepsLast(t *testing.T) {
	defs := mustParse(t, FileProject, `{"mcpServers":{"a":{"command":"one"},"a":{"command":"two"}}}`, "")
	if len(defs) != 1 || defs[0].Command != "two" {
		t.Fatalf("got %+v", defs)
	}
}

func TestParseRepeatedTableReplacesFirst(t *testing.T) {
	defs := mustParse(t, FileProject, `{"mcpServers":{"a":{"command":"c"}},"mcpServers":{"b":{"command":"c"}}}`, "")
	if got := names(defs); got != "project:b" {
		t.Fatalf("got %q", got)
	}
}

func TestParseFields(t *testing.T) {
	defs := mustParse(t, FileUser, userFile, testProject)
	web := defs[1]
	if web.Type != "http" || web.URL != "https://mcp.example/api" || strings.Join(web.HeaderNames, ",") != "Authorization,X-A" {
		t.Errorf("web: %+v", web)
	}
	gh := defs[0]
	if gh.Command != "npx" || len(gh.Args) != 2 || gh.Env["TOKEN"] != "${GH_TOKEN}" {
		t.Errorf("gh: %+v", gh)
	}
	if defs[2].Project != "/work/proj" {
		t.Errorf("local definition lost its project: %+v", defs[2])
	}
}

func TestParseInvalidEntryFailsOnlyItself(t *testing.T) {
	for _, tc := range []struct{ name, entry string }{
		{"not an object", `[1]`},
		{"command is a number", `{"command": 5}`},
		{"args not strings", `{"command":"c","args":[1]}`},
		{"env value not a string", `{"command":"c","env":{"A":1}}`},
		{"env name with equals", `{"command":"c","env":{"A=B":"x"}}`},
		{"nothing to launch", `{"type":"stdio"}`},
		{"wrong case is not the key", `{"COMMAND":"c"}`},
		{"null entry", `null`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			defs := mustParse(t, FileProject, `{"mcpServers":{"bad":`+tc.entry+`,"ok":{"command":"c"}}}`, "")
			if len(defs) != 2 || !defs[0].Invalid || defs[0].Reason == "" || defs[1].Invalid {
				t.Fatalf("got %+v", defs)
			}
		})
	}
}

func TestParseRejectsFile(t *testing.T) {
	lim := testLimits(t)
	small := lim
	small.MaxConfigBytes = 10
	few := lim
	few.MaxServers = 1
	for _, tc := range []struct {
		name string
		text string
		lim  Limits
		want error
	}{
		{"too large", `{"mcpServers":{}}`, small, ErrTooLarge},
		{"empty", ``, lim, ErrMalformed},
		{"array", `[]`, lim, ErrMalformed},
		{"truncated", `{"mcpServers":{"a":{"command":"c"}`, lim, ErrMalformed},
		{"table is a string", `{"mcpServers":"x"}`, lim, ErrMalformed},
		{"table is a list", `{"mcpServers":[]}`, lim, ErrMalformed},
		{"trailing data", `{} {}`, lim, ErrMalformed},
		{"too many servers", `{"mcpServers":{"a":{"command":"c"},"b":{"command":"c"}}}`, few, ErrTooMany},
		{"skipped value cut short", `{"x":[1,{"y":`, lim, ErrMalformed},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := Parse(FileProject, []byte(tc.text), "", tc.lim); !errors.Is(err, tc.want) {
				t.Fatalf("got %v, want %v", err, tc.want)
			}
		})
	}
}

func TestParseDeepNesting(t *testing.T) {
	lim := testLimits(t)
	for _, tc := range []struct {
		name    string
		depth   int
		wantErr bool
	}{{"within the decoder limit", 5000, false}, {"over the decoder limit", 200000, true}} {
		t.Run(tc.name, func(t *testing.T) {
			deep := strings.Repeat("[", tc.depth) + strings.Repeat("]", tc.depth)
			text := `{"junk":` + deep + `,"mcpServers":{"a":{"command":"c"}}}`
			defs, err := Parse(FileProject, []byte(text), "", lim)
			if (err != nil) != tc.wantErr || (err == nil && len(defs) != 1) {
				t.Fatalf("got %v, %v", defs, err)
			}
			if err != nil && !errors.Is(err, ErrMalformed) {
				t.Fatalf("got %v, want ErrMalformed", err)
			}
		})
	}
}
