package cli

import (
	"strings"
	"testing"

	"github.com/lukassto/zaslon/internal/learn"
	"github.com/lukassto/zaslon/internal/presence"
)

// chainOf builds a chain out of links, in order.
func chainOf(links ...presence.Link) func(presence.Config) presence.Chain {
	return func(presence.Config) presence.Chain { return presence.Chain{Links: links} }
}

func strongLink(res presence.Result, asked *[]presence.Action) presence.Link {
	return presence.Link{Name: presence.LocalAuth, Strength: presence.Strong, P: presence.Fake{Result: res, Asked: asked}}
}

func terminalLink() presence.Link {
	return presence.Link{Name: presence.Terminal, Strength: presence.Weak, P: presence.NewTerminal()}
}

// The script attack: a script file unsets the agent marker and runs the
// client form of the command. No terminal and no system prompt remain, so the
// command refuses and creates nothing.
func TestPresenceScriptAttackIsRefused(t *testing.T) {
	t.Parallel()
	forms := [][]string{
		{"allow", "--dir", "/ws/proj", "--for", "24h", "--ui-confirmed"},
		{"allow", "--session", "s", "--ui-confirmed"},
	}
	for _, args := range forms {
		t.Run(strings.Join(args[:2], " "), func(t *testing.T) {
			h := releaseHarness(t)
			delete(h.vars, "CLAUDECODE") // env -u CLAUDECODE
			h.env.Platform.StdinKind = "null"
			h.env.Tty = nil
			h.env.Presence = chainOf(strongLink(presence.Unavailable, nil), terminalLink())
			if code := h.run(args...); code != ExitFail || h.errorCode() != codePresenceRequired {
				t.Fatalf("exit %d: %s", code, h.out)
			}
			if _, ok := h.fs.files[h.approvalsFile()]; ok {
				t.Error("a refused release left an approval")
			}
		})
	}
}

func TestPresenceTerminalFormWithoutTerminalIsRefused(t *testing.T) {
	t.Parallel()
	h := releaseHarness(t)
	h.env.Tty = nil
	if code := h.run("allow", "--dir", "/ws/proj"); code != ExitFail {
		t.Fatalf("exit %d", code)
	}
	if _, ok := h.fs.files[h.approvalsFile()]; ok {
		t.Error("a release was created without a terminal")
	}
}

func TestPresenceClientNeedsAStrongProvider(t *testing.T) {
	t.Parallel()
	h := releaseHarness(t)
	h.env.Platform.StdinKind = "null"
	h.env.Tty = nil
	// Only the weak terminal provider is left: a client has no terminal, and a
	// weak provider never counts for it.
	h.env.Presence = chainOf(terminalLink())
	if code := h.run("allow", "--session", "s", "--ui-confirmed"); code != ExitFail || h.errorCode() != codePresenceRequired {
		t.Fatalf("exit %d: %s", code, h.out)
	}
}

func TestPresenceDeniedEndsTheChain(t *testing.T) {
	t.Parallel()
	h := releaseHarness(t)
	h.env.Platform.StdinKind = "null"
	h.env.Tty = nil
	var second []presence.Action
	h.env.Presence = chainOf(strongLink(presence.Denied, nil),
		presence.Link{Name: presence.Polkit, Strength: presence.Strong, P: presence.Fake{Result: presence.Granted, Asked: &second}})
	if code := h.run("allow", "--session", "s", "--ui-confirmed"); code != ExitFail || h.errorCode() != codePresenceDenied {
		t.Fatalf("exit %d: %s", code, h.out)
	}
	if len(second) != 0 {
		t.Error("a second provider was asked after the person said no")
	}
	if _, ok := h.fs.files[h.approvalsFile()]; ok {
		t.Error("a denied release left an approval")
	}
}

func TestPresenceFallsThroughToTheNextProvider(t *testing.T) {
	t.Parallel()
	h := releaseHarness(t)
	h.env.Platform.StdinKind = "null"
	h.env.Tty = nil
	var asked []presence.Action
	h.env.Presence = chainOf(strongLink(presence.Unavailable, nil),
		presence.Link{Name: presence.Polkit, Strength: presence.Strong, P: presence.Fake{Result: presence.Granted, Asked: &asked}})
	if code := h.run("allow", "--session", "s", "--ui-confirmed"); code != ExitOK {
		t.Fatalf("exit %d: %s %s", code, h.out, h.errb)
	}
	log := readFile(t, h.auditPath())
	h.mustContain("audit", log, `"event":"presence"`, `"reason":"granted.polkit.strong"`, `"reason":"release.session.ui"`)
}

func TestPresencePromptNamesTheAction(t *testing.T) {
	t.Parallel()
	h := releaseHarness(t)
	h.env.Platform.StdinKind = "null"
	h.env.Tty = nil
	if code := h.run("allow", "--dir", "/ws/proj", "--for", "4h", "--ui-confirmed"); code != ExitOK {
		t.Fatalf("exit %d: %s %s", code, h.out, h.errb)
	}
	if len(h.presenceAsked) != 1 || h.presenceAsked[0].Text != "release /ws/proj for 4h" || h.presenceAsked[0].Terminal {
		t.Fatalf("asked = %+v", h.presenceAsked)
	}
	// The terminal form asks the same prompt after the yes.
	h2 := releaseHarness(t)
	if code := h2.run("allow", "--dir", "/ws/proj", "--for", "2h"); code != ExitOK {
		t.Fatalf("exit %d: %s", code, h2.errb)
	}
	if len(h2.presenceAsked) != 1 || h2.presenceAsked[0].Text != "release /ws/proj for 2h" || !h2.presenceAsked[0].Terminal {
		t.Fatalf("asked = %+v", h2.presenceAsked)
	}
}

func TestPresenceTerminalFormRefusedWhenThePromptIsDeclined(t *testing.T) {
	t.Parallel()
	h := releaseHarness(t)
	h.env.Presence = chainOf(strongLink(presence.Denied, nil), terminalLink())
	if code := h.run("allow", "--dir", "/ws/proj"); code != ExitFail {
		t.Fatalf("exit %d", code)
	}
	if _, ok := h.fs.files[h.approvalsFile()]; ok {
		t.Error("a declined prompt left a release")
	}
	h.mustContain("stderr", h.errb.String(), "was not confirmed by localauth")
}

// On a machine with a strong prompt, the plain yes no longer counts: a script
// that opened a pseudo terminal could type it.
func TestPresenceTerminalNeedsTheStrongPromptWhereOneExists(t *testing.T) {
	t.Parallel()
	h := releaseHarness(t)
	h.env.Presence = chainOf(strongLink(presence.Unavailable, nil), terminalLink())
	if code := h.run("allow", "--dir", "/ws/proj"); code != ExitFail {
		t.Fatalf("exit %d", code)
	}
	if _, ok := h.fs.files[h.approvalsFile()]; ok {
		t.Error("the plain yes created a release next to a strong provider")
	}
	// Nobody to ask (polkit without an agent): the plain yes is all there is.
	h = releaseHarness(t)
	h.env.Presence = chainOf(presence.Link{Name: presence.Polkit, Strength: presence.Strong, P: presence.Fake{Result: presence.Unavailable, Why: "no_agent"}}, terminalLink())
	if code := h.run("allow", "--dir", "/ws/proj"); code != ExitOK {
		t.Fatalf("no agent: exit %d: %s", code, h.errb)
	}
	// The managed file can keep the weak yes.
	h = releaseHarness(t)
	h.env.Presence = chainOf(strongLink(presence.Unavailable, nil), terminalLink())
	h.setManaged("presence:\n  terminal_strength: weak\n")
	if code := h.run("allow", "--dir", "/ws/proj"); code != ExitOK {
		t.Fatalf("managed weak: exit %d: %s", code, h.errb)
	}
}

func TestPresenceTerminalAloneCountsUnlessManagedRaisesIt(t *testing.T) {
	t.Parallel()
	h := releaseHarness(t)
	h.env.Presence = chainOf(terminalLink())
	if code := h.run("allow", "--dir", "/ws/proj"); code != ExitOK {
		t.Fatalf("a yes on the terminal alone: exit %d: %s", code, h.errb)
	}
	h = releaseHarness(t)
	h.env.Presence = chainOf(terminalLink())
	h.setManaged("presence:\n  terminal_strength: strong\n")
	if code := h.run("allow", "--dir", "/ws/proj"); code != ExitFail {
		t.Fatalf("managed strong: exit %d", code)
	}
	h.mustContain("stderr", h.errb.String(), "needs proof that a person is at the machine")
}

func TestPresenceManagedCanTurnItOff(t *testing.T) {
	t.Parallel()
	h := releaseHarness(t)
	h.env.Platform.StdinKind = "null"
	h.env.Tty = nil
	h.env.Presence = nil
	if code := h.run("allow", "--session", "s", "--ui-confirmed"); code != ExitFail || h.errorCode() != codePresenceRequired {
		t.Fatalf("no providers at all must refuse: exit %d: %s", code, h.out)
	}
	h.setManaged("presence:\n  required: false\n")
	if code := h.run("allow", "--session", "s", "--ui-confirmed"); code != ExitOK {
		t.Fatalf("managed off: exit %d: %s", code, h.out)
	}
}

func TestPresenceUserFileCannotTurnItOff(t *testing.T) {
	t.Parallel()
	h := releaseHarness(t)
	h.env.Platform.StdinKind = "null"
	h.env.Tty = nil
	h.env.Presence = nil
	// A user file with the key does not even load, and a config that does not
	// load leaves the strict default.
	h.setConfig("presence:\n  required: false\n")
	if code := h.run("allow", "--session", "s", "--ui-confirmed"); code != ExitFail {
		t.Fatalf("exit %d: %s", code, h.out)
	}
}

func TestPresenceLearnApplyUI(t *testing.T) {
	t.Parallel()
	h := uiHarness(t)
	id := h.suggestionID()
	h.env.Presence = chainOf(strongLink(presence.Denied, nil))
	h.stdin("")
	if code := h.run("learn", "--apply", id, "--ui-confirmed", "--format", "json"); code != ExitFail || h.errorCode() != codePresenceDenied {
		t.Fatalf("exit %d: %s", code, h.out)
	}
	if _, ok := h.fs.files[h.approvalsFile()]; ok {
		t.Error("a declined prompt left an approval")
	}
	h.env.Presence = chainOf(strongLink(presence.Unavailable, nil))
	h.stdin("")
	if code := h.run("learn", "--apply", id, "--ui-confirmed", "--format", "json"); code != ExitFail || h.errorCode() != codePresenceRequired {
		t.Fatalf("exit %d: %s", code, h.out)
	}
	h.env.Presence = fakeChain(presence.Granted, &h.presenceAsked)
	h.stdin("")
	if code := h.run("learn", "--apply", id, "--ui-confirmed", "--format", "json"); code != ExitOK {
		t.Fatalf("exit %d: %s %s", code, h.out, h.errb)
	}
	if len(h.presenceAsked) != 1 || !strings.HasPrefix(h.presenceAsked[0].Text, "allow ") {
		t.Errorf("asked = %+v", h.presenceAsked)
	}
	h.mustContain("audit", readFile(t, h.auditPath()), `"confirmed_by":"ui"`, `"reason":"granted.localauth.strong"`)
	_ = learn.CodeFactorRequired
}

func TestDoctorWarnsWhenTerminalConfirmationIsWeak(t *testing.T) {
	t.Parallel()
	h := releaseHarness(t)
	h.env.Presence = chainOf(terminalLink()) // no strong provider on this machine
	h.run("doctor")
	h.mustContain("doctor", h.out.String(), "a plain yes", "zaslon auth enable")
	h = releaseHarness(t)
	h.run("doctor") // the harness has a strong prompt
	if strings.Contains(h.out.String(), "a plain yes") {
		t.Error("a machine with a strong prompt was warned")
	}
}
