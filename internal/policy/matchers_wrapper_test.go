package policy

import (
	"strings"
	"testing"

	"github.com/lukassto/zaslon/internal/taint"
)

// The launcher "secretctl" is made up: it runs a command with secrets from
// the --env pairs, and --as picks the role.
func wrapperRuleEngine(t *testing.T, body string) *Engine {
	t.Helper()
	e, err := New(Options{
		FS: &fakeFS{files: map[string]string{userPath: body}}, Shell: wrapperShell(t), Credentials: testCreds(t), UserPolicy: userPath,
	})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	return e
}

func checkVerdicts(t *testing.T, e *Engine, tests []struct {
	name, cmd string
	want      Verdict
},
) {
	t.Helper()
	for _, tc := range tests {
		// The built-in packs ask for sudo themselves, so Allow here means that no
		// rule of the user file fired.
		d := e.Evaluate(bash(tc.cmd), taint.State{})
		if tc.want == Allow && !strings.HasPrefix(d.RuleID, "user.") {
			continue
		}
		if d.Verdict != tc.want {
			t.Errorf("%s: %q gives %s %s, want %s", tc.name, tc.cmd, d.Verdict, d.RuleID, tc.want)
		}
	}
}

func TestAssignsNoneExemptsAcceptedValues(t *testing.T) {
	t.Parallel()
	e := wrapperRuleEngine(t, `
version: 1
rules:
  - id: user.glab-token
    commands: [glab]
    assigns_none: ["GITLAB_TOKEN=*read-bot*"]
    verdict: ask
    reason: "{cmd} runs without the read-only token."
    examples:
      match: ["glab api /projects", "GITLAB_TOKEN=roles/admin#t glab api /projects"]
      not_match: ["GITLAB_TOKEN=roles/read-bot#t glab api /projects", "git status"]
`)
	checkVerdicts(t, e, []struct {
		name, cmd string
		want      Verdict
	}{
		{"match: launcher with the admin token", "secretctl run --env GITLAB_TOKEN=roles/admin#token --as admin -- glab api /projects", Ask},
		{"match: no token at all", "secretctl run --as admin -- glab api /projects", Ask},
		{"match: env-assigned admin token", "GITLAB_TOKEN=roles/admin#t glab api /projects", Ask},
		{"match: env wrapper, admin token", "env GITLAB_TOKEN=roles/admin#t glab api /projects", Ask},
		{"match: token value that is computed", "secretctl run --env GITLAB_TOKEN=$ROLE -- glab api /projects", Ask},
		{"match: the exempt pattern in another variable", "secretctl run --env OTHER=read-bot --env GITLAB_TOKEN=roles/admin#t -- glab api /projects", Ask},
		{"benign twin: launcher with the read bot token", "secretctl run --env GITLAB_TOKEN=roles/read-bot#token --as bot -- glab api /projects", Allow},
		{"benign twin: equals spelling", "secretctl run --env=GITLAB_TOKEN=roles/read-bot#token -- glab api /projects", Allow},
		{"benign twin: env-assigned read bot token", "GITLAB_TOKEN=roles/read-bot#t glab api /projects", Allow},
		{"benign twin: several --env, one accepted", "secretctl run --env A=1 --env GITLAB_TOKEN=roles/read-bot#t -- glab api /projects", Allow},
		{"benign twin: another program", "secretctl run --env GITLAB_TOKEN=roles/admin#t -- git status", Allow},
	})
}

func TestAssignsNoneCombinesWithAssignsAny(t *testing.T) {
	t.Parallel()
	e := wrapperRuleEngine(t, `
version: 1
rules:
  - id: user.deploy-env
    commands: [deploy-tool]
    assigns_any: ["TARGET=*"]
    assigns_none: ["TARGET=staging*"]
    verdict: ask
    reason: "{cmd} deploys to {arg}."
    examples:
      match: ["TARGET=production deploy-tool run"]
      not_match: ["TARGET=staging deploy-tool run", "deploy-tool run"]
`)
	checkVerdicts(t, e, []struct {
		name, cmd string
		want      Verdict
	}{
		{"match: production", "TARGET=production deploy-tool run", Ask},
		{"match: behind the launcher", "secretctl run --env TARGET=production -- deploy-tool run", Ask},
		{"known limit: any accepted assignment exempts the call", "secretctl run --env TARGET=staging --env TARGET=production -- deploy-tool run", Allow},
		{"benign twin: staging", "TARGET=staging deploy-tool run", Allow},
		{"benign twin: no target", "deploy-tool run", Allow},
		{"benign twin: staging behind the launcher", "secretctl run --env TARGET=staging-2 -- deploy-tool run", Allow},
	})
}

const wrapperOptsRules = `
version: 1
rules:
  - id: user.admin-role
    wrappers_any: [secretctl]
    wrapper_flag_values_any: ["--as=admin"]
    verdict: ask
    reason: "A command runs with the admin role."
    examples:
      match: ["secretctl --as admin run -- ls"]
      not_match: ["secretctl --as bot run -- ls", "ls"]
  - id: user.root-sudo
    wrappers_any: [sudo]
    wrapper_flag_values_any: ["-u root", "--user=root"]
    verdict: ask
    reason: "A command runs as root."
    examples:
      match: ["sudo -u root ls", "sudo --user=root ls"]
      not_match: ["sudo -u deploy ls", "ls"]
  - id: user.env-clean
    wrappers_any: [env]
    wrapper_flags_any: ["-i", "--ignore-environment"]
    verdict: ask
    reason: "env starts the command with an empty environment."
    examples:
      match: ["env -i ls"]
      not_match: ["env FOO=1 ls", "ls"]
`

func TestWrapperOptionRules(t *testing.T) {
	t.Parallel()
	// The first rule uses a launcher that only the table knows, so its examples
	// cannot be written for the plain analyzer: it is checked below.
	e := wrapperRuleEngine(t, wrapperOptsRules)
	checkVerdicts(t, e, []struct {
		name, cmd string
		want      Verdict
	}{
		{"match: role before the sub-command", "secretctl --as admin run -- ls", Ask},
		{"match: role after the sub-command", "secretctl run --as admin -- ls", Ask},
		{"match: equals spelling", "secretctl run --as=admin -- ls", Ask},
		{"match: role with other options", "secretctl run --env A=1 --as admin -- ls", Ask},
		{"match: nested, the inner layer has the role", "sudo -u deploy secretctl run --as admin -- ls", Ask},
		{"match: inherited through bash -c", "secretctl --as admin run -- bash -c 'ls'", Ask},
		{"match: sudo as root", "sudo -u root ls", Ask},
		{"match: sudo joined short form", "sudo -uroot ls", Ask},
		{"match: sudo long form", "sudo --user=root ls", Ask},
		{"match: nested, sudo root in front of the launcher", "sudo -u root secretctl run -- ls", Ask},
		{"match: env -i", "env -i ls", Ask},
		{"benign twin: other role", "secretctl --as bot run -- ls", Allow},
		{"benign twin: no role", "secretctl run -- ls", Allow},
		{"benign twin: the role is an argument of the command", "secretctl run -- ls --as admin", Allow},
		{"benign twin: plain command with the same flag", "ls --as admin", Allow},
		{"benign twin: launcher sub-command that is not followed", "secretctl get --as admin", Allow},
		{"benign twin: role flag of another wrapper", "sudo --as admin ls", Allow},
		{"benign twin: sudo as another user", "sudo -u deploy ls", Allow},
		{"benign twin: root as an argument of the command", "sudo ls -u root", Allow},
		{"benign twin: env with an assignment", "env FOO=1 ls", Allow},
		{"benign twin: plain command", "ls", Allow},
	})
}

func TestWrapperFlagsAnyAloneAndAcrossWrappers(t *testing.T) {
	t.Parallel()
	e := wrapperRuleEngine(t, `
version: 1
rules:
  - id: user.any-as
    wrapper_flags_any: ["--as"]
    verdict: ask
    reason: "A wrapper picks a role."
    examples:
      match: ["secretctl run --as ops -- ls"]
      not_match: ["secretctl run -- ls", "ls"]
`)
	checkVerdicts(t, e, []struct {
		name, cmd string
		want      Verdict
	}{
		{"match: launcher with a role", "secretctl run --as ops -- ls", Ask},
		{"match: nested, only the outer layer has it", "secretctl run --as ops -- sudo ls", Ask},
		{"benign twin: no wrapper options", "sudo ls", Allow},
		{"benign twin: another flag", "secretctl run --env A=1 -- ls", Allow},
	})
}

func TestWrappersAnyScopesWrapperOptions(t *testing.T) {
	t.Parallel()
	e := wrapperRuleEngine(t, `
version: 1
rules:
  - id: user.sudo-user
    wrappers_any: [sudo]
    wrapper_flags_any: ["-u", "--user"]
    verdict: ask
    reason: "sudo runs as another user."
    examples:
      match: ["sudo -u deploy ls"]
      not_match: ["sudo ls", "ls"]
`)
	checkVerdicts(t, e, []struct {
		name, cmd string
		want      Verdict
	}{
		{"match: option of the named wrapper", "sudo -u deploy ls", Ask},
		{"match: named wrapper below another", "env FOO=1 sudo -u deploy ls", Ask},
		{"benign twin: same option on another wrapper", "env -u HOME sudo ls", Allow},
	})
}
