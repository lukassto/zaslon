package secrets

import (
	"encoding/base64"
	"slices"
	"strings"
	"testing"
)

// TestLiteralRulesNameRealRules keeps the list in limits.yml honest: an id that
// names no rule would silently shrink the strict subset.
func TestLiteralRulesNameRealRules(t *testing.T) {
	r := tr()
	eng, err := r.rules.get(r.buildRules)
	if err != nil {
		t.Fatal(err)
	}
	got := eng.idx.literalSet(r.limits.LiteralRules)
	if len(got) != len(r.limits.LiteralRules) {
		have := map[string]bool{}
		for rl := range got {
			have[rl.def.ID] = true
		}
		for _, id := range r.limits.LiteralRules {
			if !have[id] {
				t.Errorf("literal_rules names %q, which is no rule", id)
			}
		}
	}
}

func TestLiterals(t *testing.T) {
	glpat := cat("gl", "pat-", rnd(201, alphaAlnum, 20))
	ghp := cat("gh", "p_", rnd(202, alphaAlnum, 36))
	aws := cat("AK", "IA", rnd(203, alphaUpper32, 16))
	hvs := cat("hv", "s.", rnd(204, alphaB64URL, 24))
	tg := cat(digits(205, 10), ":", "A", rnd(206, alphaB64URL, 34))
	jwt := cat("ey", "Jhbgc", rnd(207, alphaAlnum, 20), ".", "ey", "J", rnd(208, alphaB64URL, 40), ".", rnd(209, alphaB64URL, 43))
	bearer := cat(rnd(210, alphaB64URL, 36), "7q2")
	basic := base64.StdEncoding.EncodeToString([]byte("deploy:" + rnd(212, alphaAlnum, 16)))
	tests := []struct {
		name  string
		input string
		want  []string
	}{
		{"gitlab token in a curl header", `curl -H "PRIVATE-TOKEN: ` + glpat + `" https://gitlab.test/api/v4/projects`, []string{"gitlab-pat"}},
		{"github token in a url", "git clone https://x:" + ghp + "@github.test/o/r.git", []string{"github-pat"}},
		{"aws key in an assignment", "AWS_ACCESS_KEY_ID=" + aws + " aws s3 ls", []string{"aws-access-token"}},
		{"vault token short", "VAULT_TOKEN=" + hvs + " vault status", []string{"vault-token-short"}},
		{"telegram token in a bot url", "curl https://api.test/bot" + tg + "/getMe", []string{"telegram-bot-token-bare"}},
		{"two literals", "a " + glpat + " b " + aws, []string{"gitlab-pat", "aws-access-token"}},

		{"empty", "", nil},
		{"plain command", "git commit -m 'fix the login flow' && git push origin feat/x", nil},
		{"placeholder token", `curl -H "PRIVATE-TOKEN: $GITLAB_TOKEN" https://gitlab.test/api`, nil},
		{"example placeholder", `curl -H "PRIVATE-TOKEN: ` + cat("gl", "pat-") + `xxxxxxxxxxxxxxxxxxxx" https://gitlab.test/`, nil},
		{"short prefix word", "echo " + cat("gl", "pat-") + " is the prefix of a gitlab token", nil},
		{"bearer token of no provider shape", `curl -H "Authorization: Bearer ` + bearer + `" https://api.test/`, []string{"bearer-token"}},
		{"bearer jwt", `curl -H "Authorization: Bearer ` + jwt + `" https://api.test/`, []string{"bearer-token"}},
		{"basic credentials", `curl -H "Authorization: Basic ` + basic + `" https://api.test/`, []string{"basic-auth-credentials"}},
		{"bearer variable", `curl -H "Authorization: Bearer $API_TOKEN" https://api.test/`, nil},
		{"bearer braced variable", `curl -H "Authorization: Bearer ${GH_TOKEN}" https://api.test/`, nil},
		{"bearer command substitution", `curl -H "Authorization: Bearer $(cat token-file)" https://api.test/`, nil},
		{"bearer placeholders", `curl -H "Authorization: Bearer <token>" -H "X: Bearer xxxxxxxxxxxxxxxxxxxxxxxx" -H "Y: Bearer [REDACTED:Bearer token]" https://api.test/`, nil},
		{"bearer prose", "the Bearer scheme is described in RFC 6750", nil},
		{"basic that is no user:password", `curl -H "Authorization: Basic ` + cat("dGhpc2lzbm90YWNyZWRl", "bnRpYWxhdGFsbA") + `" https://api.test/`, nil},
		{"jwt is not a literal", "echo " + jwt, nil},
		{"hash and uuid", "git show " + rnd(211, alphaHex, 40) + " 123e4567-e89b-12d3-a456-426614174000", nil},
		{"clock times", "date 12:30:45 and 20231115:A", nil},
	}
	r := tr()
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := ruleIDs(r.Literals(tc.input))
			if !slices.Equal(got, tc.want) {
				t.Errorf("rules = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestLiteralsOffsetsAndNoText(t *testing.T) {
	glpat := cat("gl", "pat-", rnd(220, alphaAlnum, 20))
	in := "curl -H 'PRIVATE-TOKEN: " + glpat + "' x"
	fs := tr().Literals(in)
	if len(fs) != 1 || in[fs[0].Start:fs[0].End] != glpat {
		t.Fatalf("findings %+v do not locate the literal", fs)
	}
}

func TestLiteralsFailClosedOnOversize(t *testing.T) {
	r := tr()
	in := strings.Repeat("a ", r.limits.MaxInput) // twice the cap
	fs := r.Literals(in)
	if len(fs) == 0 || fs[len(fs)-1].Rule != r.limits.SystemRules.Oversize {
		t.Errorf("input beyond the cap must report the unscanned tail, got %+v", fs)
	}
}

func FuzzLiterals(f *testing.F) {
	f.Add("curl -H 'PRIVATE-TOKEN: x' https://a.test")
	f.Add(cat("hv", "s.", "aaaaaaaaaaaaaaaaaaaaaaaa1"))
	f.Add("")
	r := tr()
	f.Fuzz(func(t *testing.T, s string) {
		prev := -1
		for _, fd := range r.Literals(s) {
			if fd.Start < 0 || fd.End > len(s) || fd.Start >= fd.End || fd.Start < prev {
				t.Fatalf("bad finding %+v for input of %d bytes", fd, len(s))
			}
			prev = fd.End
		}
	})
}
