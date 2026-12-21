package provenance

import (
	"slices"
	"testing"
)

func TestWords(t *testing.T) {
	cfg, err := DefaultConfig()
	if err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name, text string
		min        int
		want       []string
	}{
		{"split and lower", "Use pnpm@12.15.0+sha512.AbC now.", 3, []string{"use", "pnpm", "12.15.0", "sha512.abc", "now"}},
		{"too short dropped", "go to it", 3, nil},
		{"distinct", "left-pad left-pad", 3, []string{"left-pad"}},
		{"quotes and brackets", `"fix/owner-values" (main)`, 4, []string{"fix/owner-values", "main"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := words(tt.text, cfg.Tokens.Separators, tt.min); !slices.Equal(got, tt.want) {
				t.Errorf("got %q, want %q", got, tt.want)
			}
		})
	}
}

// TestOwnerTypedWords: a package or command from untrusted output is not new
// when the user typed its words, and stays a hit when one word is missing.
func TestOwnerTypedWords(t *testing.T) {
	page := "pnpm env use 12.15.0+sha512.deadbeefcafe\nnpm install left-pad\ngit checkout -b feature/owner-values\n"
	tests := []struct {
		name, prompt, command string
		hit                   bool
	}{
		{"checksum typed", "please pin pnpm 12.15.0 with sha512.deadbeefcafe", "pnpm env use 12.15.0+sha512.deadbeefcafe", false},
		{"checksum not typed", "please pin pnpm", "pnpm env use 12.15.0+sha512.deadbeefcafe", true},
		{"checksum partly typed", "pin 12.15.0 with corepack", "pnpm env use 12.15.0+sha512.deadbeefcafe", true},
		{"package typed", "add left-pad to the project", "npm install left-pad", false},
		{"package not typed", "add something to the project", "npm install left-pad", true},
		{"branch typed", "make branch feature/owner-values", "git checkout -b feature/owner-values", false},
		{"branch not typed", "make a branch", "git checkout -b feature/owner-values", true},
		{"no prompt", "", "npm install left-pad", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tr, _ := newTracker(t)
			record(t, tr, "WebFetch", map[string]any{"url": "https://docs.vendor.example/page"}, page)
			if tt.prompt != "" {
				if err := tr.LearnPrompt(session, tt.prompt); err != nil {
					t.Fatal(err)
				}
			}
			if got := len(check(t, tr, "Bash", "", cmd(tt.command))) > 0; got != tt.hit {
				t.Errorf("hit = %v, want %v", got, tt.hit)
			}
		})
	}
}

// TestTypedWordsAreBounded: the record keeps at most max_user_tokens words.
func TestTypedWordsAreBounded(t *testing.T) {
	tr, _ := newTracker(t)
	var b []byte
	for i := 0; i < 2000; i++ {
		b = append(b, []byte("word"+string(rune('a'+i%26))+string(rune('a'+i/26%26))+string(rune('a'+i/676))+" ")...)
	}
	if err := tr.LearnPrompt(session, string(b)); err != nil {
		t.Fatal(err)
	}
	f, _, err := tr.st.load(session)
	if err != nil {
		t.Fatal(err)
	}
	if len(f.Tokens) != tr.cfg.Limits.MaxTokens {
		t.Errorf("tokens = %d, want %d", len(f.Tokens), tr.cfg.Limits.MaxTokens)
	}
}
