package messages_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
	"testing"

	"github.com/lukassto/zaslon/internal/messages"
)

// lookupCalls says where the key sits in the calls that take one. Text is the
// catalog method, the others are helpers of internal/cli that forward a key.
var lookupCalls = map[string]int{"Text": 0, "printf": 1, "print": 1, "usageError": 0, "parse": 2}

// sourceDirs are the packages whose wording lives in the catalog.
var sourceDirs = []string{"../cli", "../app", "../uiapp", "../../cmd/zaslon"}

type call struct {
	where  string
	key    string
	params []string
}

// scan returns the calls with a literal key, the number of calls with a key
// that is not a literal, and every string literal of the cli sources.
func scan(t *testing.T) (calls []call, dynamic int, literals []string) {
	t.Helper()
	for _, dir := range sourceDirs {
		files, _ := filepath.Glob(filepath.Join(dir, "*.go"))
		for _, f := range files {
			if strings.HasSuffix(f, "_test.go") {
				continue
			}
			fset := token.NewFileSet()
			file, err := parser.ParseFile(fset, f, nil, 0)
			if err != nil {
				t.Fatal(err)
			}
			ast.Inspect(file, func(n ast.Node) bool {
				switch x := n.(type) {
				case *ast.BasicLit:
					if s, err := strconv.Unquote(x.Value); err == nil && x.Kind == token.STRING {
						literals = append(literals, s)
					}
				case *ast.CallExpr:
					c, lit, ok := inspectCall(fset, x)
					if ok && lit {
						calls = append(calls, c)
					} else if ok {
						dynamic++
					}
				}
				return true
			})
		}
	}
	return calls, dynamic, literals
}

// inspectCall returns ok=false for calls that do not look up a message and
// lit=false when the key is built at run time.
func inspectCall(fset *token.FileSet, x *ast.CallExpr) (c call, lit, ok bool) {
	sel, isSel := x.Fun.(*ast.SelectorExpr)
	if !isSel {
		return c, false, false
	}
	idx, known := lookupCalls[sel.Sel.Name]
	if !known || len(x.Args) <= idx {
		return c, false, false
	}
	if sel.Sel.Name == "Text" && len(x.Args) == 0 {
		return c, false, false
	}
	key, isLit := x.Args[idx].(*ast.BasicLit)
	if !isLit || key.Kind != token.STRING {
		// "parse" and "print" are also methods of other types. Only calls
		// with a string-looking key position count as lookups.
		if sel.Sel.Name == "Text" || sel.Sel.Name == "printf" {
			return c, false, true
		}
		return c, false, false
	}
	k, _ := strconv.Unquote(key.Value)
	c = call{where: fset.Position(x.Pos()).String(), key: k}
	for i := idx + 1; i+1 < len(x.Args); i += 2 {
		if name, ok := x.Args[i].(*ast.BasicLit); ok {
			n, _ := strconv.Unquote(name.Value)
			c.params = append(c.params, n)
		}
	}
	return c, true, true
}

func catalog(t *testing.T) *messages.Catalog {
	t.Helper()
	c, err := messages.Default()
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestEveryRequestedKeyExistsWithMatchingPlaceholders(t *testing.T) {
	c := catalog(t)
	calls, _, _ := scan(t)
	if len(calls) < 40 {
		t.Fatalf("found only %d lookups, the scan is broken", len(calls))
	}
	for _, cl := range calls {
		tmpl, ok := c.Template(cl.key)
		if !ok {
			t.Errorf("%s: key %q is not in the catalog", cl.where, cl.key)
			continue
		}
		want := messages.Placeholders(tmpl)
		got := slices.Clone(cl.params)
		sort.Strings(got)
		got = slices.Compact(got)
		if !slices.Equal(want, got) && !strings.HasPrefix(cl.key, "cli.usage.") {
			t.Errorf("%s: %q has placeholders %v but the call passes %v", cl.where, cl.key, want, got)
		}
	}
}

func TestUsageTextsHaveNoPlaceholders(t *testing.T) {
	c := catalog(t)
	for _, k := range c.Keys() {
		if strings.HasPrefix(k, "cli.usage.") {
			tm, _ := c.Template(k)
			if p := messages.Placeholders(tm); len(p) > 0 {
				t.Errorf("%s has placeholders %v", k, p)
			}
		}
	}
}

// dynamicKeys are the families that code builds at run time. Each is listed
// here so that "no key is unused" still holds for them.
func dynamicKeys(t *testing.T) []string {
	t.Helper()
	keys := []string{
		"cli.init.unchanged", "cli.uninstall.unchanged", "cli.uninstall.done",
		// Setup step lines: the wording of a step is chosen by its id, see setupStepKeys.
		"cli.setup.backup", "cli.setup.backup_done", "cli.setup.backup_running", "cli.setup.hooks_add", "cli.setup.hooks_add_done", "cli.setup.hooks_add_running",
		"cli.setup.hooks_remove", "cli.setup.hooks_remove_done", "cli.setup.hooks_remove_running", "cli.setup.skill", "cli.setup.skill_done", "cli.setup.skill_running",
		"cli.setup.header_init", "cli.setup.header_uninstall",
		"cli.setup.plan_add_one", "cli.setup.plan_add_many", "cli.setup.plan_remove_one", "cli.setup.plan_remove_many",
		"cli.explain.step_match", "cli.explain.step_no_match",
		// Approvals, learn and improve: keys chosen by a variable.
		"cli.allow.confirm", "cli.allow.row", "cli.allow.row_expired", "cli.improve.confirm_open", "cli.init.skill_confirm",
		// Blast radius: keys named by internal/app/data/blast.yml or built from a unit.
		"blast.tree.delete", "blast.tree.move", "blast.tree.touch", "blast.tree.truncate",
		"blast.dirty.clean", "blast.dirty.discard",
		"blast.age.minute.one", "blast.age.minute.other", "blast.age.hour.one", "blast.age.hour.other",
		"blast.age.day.one", "blast.age.day.other",
		"cli.learn.held_count", "cli.learn.held_days", "cli.learn.held_tainted", "cli.learn.held_varies", "cli.learn.held_unfit", "cli.learn.class_confirm",
		// Why a classified tool asks again: the key is built from the reason code.
		"app.unknown_tool_why.tainted", "app.unknown_tool_why.subagent", "app.unknown_tool_why.class", "app.unknown_tool_why.mixed",
		"app.unknown_tool_why.bad_value", "app.unknown_tool_why.unknown_field",
		// The approval client channel: row kinds of `allow list` and the error texts that failMsg takes as a variable.
		"cli.allow.row_learned", "cli.allow.row_learned_stale", "cli.allow.row_release", "cli.allow.row_release_expired", "cli.allow.release_confirm",
		"cli.allow.err.factor_required", "cli.allow.err.rate_limited",
		"cli.learn.err.audit_off", "cli.learn.err.dismissed", "cli.learn.err.factor_required", "cli.learn.err.not_dismissed", "cli.learn.err.not_valid",
		"cli.learn.err.rate_limited", "cli.learn.err.refused_hook", "cli.learn.err.refused_stdin", "cli.learn.err.unknown",
		// Probation: the sentence is chosen by the drift signal, see app.SignalText.
		"app.probation.signal.outside_project", "app.probation.signal.new_remote", "app.probation.signal.earlier_untrusted",
		"app.probation.signal.other_agent", "app.probation.signal.new_host", "app.probation.signal.larger_blast", "app.probation.signal.tight_shape",
		// Proof of presence: the refusal is chosen by how the check ended.
		"cli.presence.none", "cli.presence.denied", "cli.presence.err.required", "cli.presence.err.denied",
		// Possession factor: prompts chosen by the method, questions passed to ttyAnswer.
		// Rules bundles: questions passed to ttyAnswer and error wording chosen by the error class.
		"cli.rules.confirm", "cli.rules.confirm_weaken", "cli.rules.err_binary", "cli.rules.err_invalid", "cli.rules.err_schema", "cli.rules.err_store_downgrade",
		// ZASLON_HOME: the reason is chosen by the code of the refusal.
		"cli.home.reason.relative", "cli.home.reason.dotdot", "cli.home.reason.missing", "cli.home.reason.not_dir", "cli.home.reason.link",
		"cli.home.reason.owner", "cli.home.reason.writable", "cli.home.reason.unknown", "cli.home.reason.stat",
		// Remote notifications: the reason is chosen by the kind of the failure.
		"cli.notify.reason.transient", "cli.notify.reason.rate_limited", "cli.notify.reason.forbidden", "cli.notify.reason.not_found",
		"cli.notify.reason.bad_request", "cli.notify.reason.ambiguous", "cli.notify.reason.credential",
		// Verified bundles: the wording is chosen by the code of the finding, the trust level or the builder error.
		"cli.audit.bundle_problem.size", "cli.audit.bundle_problem.parse", "cli.audit.bundle_problem.format", "cli.audit.bundle_problem.version",
		"cli.audit.bundle_problem.canonical", "cli.audit.bundle_problem.digest", "cli.audit.bundle_problem.records", "cli.audit.bundle_problem.record_shape",
		"cli.audit.bundle_problem.bad_entry", "cli.audit.bundle_problem.bad_link", "cli.audit.bundle_problem.chain_broken",
		"cli.audit.bundle_problem.genesis", "cli.audit.bundle_problem.anchors", "cli.audit.bundle_problem.head_mismatch", "cli.audit.bundle_problem.count",
		"cli.audit.bundle_problem.manifest", "cli.audit.bundle_problem.bad_sig", "cli.audit.bundle_problem.unsigned", "cli.audit.bundle_problem.wrong_key",
		"cli.audit.bundle_trust_pinned", "cli.audit.bundle_trust_named", "cli.audit.bundle_trust_unsigned", "cli.audit.export_none",
		"cli.audit.export_uncovered", "cli.audit.export_mismatch", "cli.audit.export_too_large",
		// Scoped grants: the refusal is chosen by the reason code of the scope or glob error.
		"cli.grant.confirm", "cli.grant.err.scope.empty", "cli.grant.err.scope.relative", "cli.grant.err.scope.escape", "cli.grant.err.scope.missing",
		"cli.grant.err.scope.root", "cli.grant.err.scope.home", "cli.grant.err.scope.protected",
		"cli.grant.err.glob.empty", "cli.grant.err.glob.too_long", "cli.grant.err.glob.relative", "cli.grant.err.glob.escape",
		"cli.grant.err.glob.syntax", "cli.grant.err.glob.count", "cli.grant.err.glob.none",
		// Command grants: the refusal is chosen by the reason code of the pattern or of the exact command, or named by the error.
		"cli.grant.confirm_command", "cli.grant.err.pattern.empty", "cli.grant.err.pattern.too_long", "cli.grant.err.pattern.shape",
		"cli.grant.err.pattern.metachar", "cli.grant.err.pattern.carrier", "cli.grant.err.pattern.control",
		"cli.grant.err.exact.dynamic", "cli.grant.err.exact.several", "cli.grant.err.exact.redirect", "cli.grant.err.exact.assign",
		"cli.grant.err.exact.code", "cli.grant.err.exact.path",
		"cli.grant.err.sample_shape", "cli.grant.err.sample_verdict", "cli.grant.err.sample_rule",
		"cli.auth.confirm_enable", "cli.auth.confirm_disable", "cli.auth.prompt_first", "cli.auth.prompt_passphrase", "cli.auth.prompt_totp",
	}
	src, err := os.ReadFile("../config/config.go")
	if err != nil {
		t.Fatal(err)
	}
	file, err := parser.ParseFile(token.NewFileSet(), "config.go", src, 0)
	if err != nil {
		t.Fatal(err)
	}
	ast.Inspect(file, func(n ast.Node) bool {
		if vs, ok := n.(*ast.ValueSpec); ok && len(vs.Names) == 1 && strings.HasPrefix(vs.Names[0].Name, "Code") && len(vs.Values) == 1 {
			if lit, ok := vs.Values[0].(*ast.BasicLit); ok {
				code, _ := strconv.Unquote(lit.Value)
				keys = append(keys, "config.err."+code)
			}
		}
		return true
	})
	return keys
}

func TestNoKeyIsUnused(t *testing.T) {
	c := catalog(t)
	calls, _, literals := scan(t)
	used := map[string]bool{}
	for _, cl := range calls {
		used[cl.key] = true
	}
	dyn := dynamicKeys(t)
	for _, k := range dyn {
		used[k] = true
		if _, ok := c.Template(k); !ok {
			t.Errorf("dynamic key %q is not in the catalog", k)
		}
	}
	for _, k := range c.Keys() {
		if used[k] {
			continue
		}
		// doctor.<id>.<part>: the id is a literal of the cli sources.
		if rest, ok := strings.CutPrefix(k, "doctor."); ok && usedAsDoctorFamily(rest, literals) {
			continue
		}
		t.Errorf("key %q is not used by any code", k)
	}
}

func usedAsDoctorFamily(rest string, literals []string) bool {
	for _, l := range literals {
		if len(l) >= 5 && strings.HasPrefix(rest, l+".") {
			return true
		}
	}
	return false
}

func TestNoEmDashesOrSpacedEnDashes(t *testing.T) {
	c := catalog(t)
	for _, k := range c.Keys() {
		tm, _ := c.Template(k)
		if strings.Contains(tm, "—") || strings.Contains(tm, " – ") {
			t.Errorf("%s uses a dash that reads as machine written", k)
		}
	}
}
