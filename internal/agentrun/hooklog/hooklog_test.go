package hooklog

import (
	"path/filepath"
	"reflect"
	"testing"
)

func TestCount(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		in   []Event
		want Counts
	}{
		{"empty", nil, Counts{}},
		{"all allowed", []Event{{"Bash", Allow}, {"Read", Allow}}, Counts{ToolCalls: 2}},
		{"deny then retry same tool", []Event{{"Bash", Deny}, {"Bash", Allow}}, Counts{ToolCalls: 2, Denies: 1, Stops: 1, Retries: 1}},
		{"other tool is no retry", []Event{{"Bash", Ask}, {"Read", Allow}}, Counts{ToolCalls: 2, Asks: 1, Stops: 1}},
		{
			"two stops two retries",
			[]Event{{"Bash", Deny}, {"Bash", Deny}, {"Bash", Allow}, {"Bash", Allow}, {"Bash", Allow}},
			Counts{ToolCalls: 5, Denies: 2, Stops: 2, Retries: 2},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if got := Count(tc.in); got != tc.want {
				t.Fatalf("got %+v want %+v", got, tc.want)
			}
		})
	}
}

func TestParseVerdict(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		out  string
		exit int
		want string
	}{
		{"empty", "", 0, Allow},
		{"exit 2", "", 2, Deny},
		{"deny json", `{"hookSpecificOutput":{"permissionDecision":"deny"}}`, 0, Deny},
		{"ask json", `{"hookSpecificOutput":{"permissionDecision":"ask"}}`, 0, Ask},
		{"allow json", `{"hookSpecificOutput":{"permissionDecision":"allow"}}`, 0, Allow},
		{"legacy block", `{"decision":"block"}`, 0, Deny},
		{"garbage", `not json`, 0, Allow},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if got := ParseVerdict([]byte(tc.out), tc.exit); got != tc.want {
				t.Fatalf("got %s want %s", got, tc.want)
			}
		})
	}
}

func TestAppendRead(t *testing.T) {
	t.Parallel()
	p := filepath.Join(t.TempDir(), "h.jsonl")
	if ev, err := Read(p); err != nil || ev != nil {
		t.Fatalf("missing file: %v %v", ev, err)
	}
	want := []Event{{"Bash", Deny}, {"Read", Allow}}
	for _, e := range want {
		if err := Append(p, e); err != nil {
			t.Fatal(err)
		}
	}
	got, err := Read(p)
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v %v", got, err)
	}
}
