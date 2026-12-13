package app

import (
	"github.com/lukassto/zaslon/internal/hook"
	"github.com/lukassto/zaslon/internal/policy"
	"github.com/lukassto/zaslon/internal/taint"
	"github.com/lukassto/zaslon/internal/toolclass"
)

// ToolClassSource looks up the classification of a tool.
// [toolclass.Store] satisfies it.
type ToolClassSource interface {
	Lookup(tool string) (toolclass.Entry, bool, error)
}

// ToolClasses is what the evaluator needs to judge a tool that tools.yml does
// not list by the class a person gave it.
type ToolClasses struct {
	Config toolclass.Config
	Source ToolClassSource
}

// Why a classified tool asks again, besides the codes of [toolclass.Infer].
const (
	whyTainted  = "tainted"
	whySubagent = "subagent"
	whyClass    = "class"
)

// unknownCall is what the evaluator found out about a call of a tool outside
// tools.yml.
type unknownCall struct {
	// Shape is the shape recorded in the audit entry of the ask: the tool and
	// its class word. Empty for a call that must not count as evidence: a
	// subagent's call is not what the person confirmed.
	Shape string
	// Class is the class the tool is classified as, empty when it is not.
	Class string
	// Why says why a classified tool asks again, empty otherwise.
	Why string
}

// classify judges how a call of an unlisted tool is handled. It returns the
// input to judge: the call as a stand-in tool when the tool is classified and
// this call fits its class, the input as it is otherwise (and then the answer
// is the ask of an unknown tool). A classification is used only in a session
// that saw no untrusted content and not for a subagent, the same limits that
// apply to a typed approval, because it comes from a person's yes in the
// session they talk to.
func (e *Evaluator) classify(in hook.Input, call policy.Call, st taint.State) (hook.Input, unknownCall) {
	tc := e.d.ToolClasses
	if tc == nil || e.tools.known(in.ToolName) {
		return in, unknownCall{}
	}
	inf := tc.Config.Infer(in.ToolInput)
	uc := unknownCall{}
	if !call.Subagent() {
		uc.Shape = inf.Shape(in.ToolName)
	}
	entry, found, err := tc.Source.Lookup(in.ToolName)
	e.report(err)
	if err != nil || !found {
		return in, uc
	}
	uc.Class = entry.Class
	uc.Why = whyNotApplied(entry, inf, call, st)
	cl, ok := tc.Config.Classes[entry.Class]
	if uc.Why != "" || !ok {
		return in, uc
	}
	return standIn(in, cl, inf.Target), uc
}

// whyNotApplied says why a classification does not apply to this call, or
// returns "" when it does.
func whyNotApplied(entry toolclass.Entry, inf toolclass.Inference, call policy.Call, st taint.State) string {
	switch {
	case st.Tainted:
		return whyTainted
	case call.Subagent():
		return whySubagent
	case inf.Class == "":
		return inf.Reason
	case inf.Class != entry.Class:
		return whyClass
	}
	return ""
}

// standIn builds the call of the stand-in tool. Only the target is carried
// over: the other fields were checked to be flags, numbers or descriptions.
func standIn(in hook.Input, cl toolclass.Class, target string) hook.Input {
	in.ToolName = cl.StandIn
	in.ToolInput = map[string]any{}
	if cl.Target != "" {
		in.ToolInput[cl.Target] = target
	}
	return in
}

// unknownReason words the ask of an unlisted tool. A tool the person
// classified says why this call does not fit.
func (e *Evaluator) unknownReason(in hook.Input, uc unknownCall) string {
	if uc.Why == "" {
		return e.d.Msg.Text("app.unknown_tool", "tool", in.ToolName)
	}
	return e.d.Msg.Text("app.unknown_tool_again", "tool", in.ToolName, "class", uc.Class, "why", e.d.Msg.Text("app.unknown_tool_why."+uc.Why))
}

// Unlisted says whether tools.yml leaves the tool out, so that the guard asks
// for it unless a person classified it. A catalog that does not load lists
// nothing, which keeps every tool in the strict case.
func Unlisted(name string) bool {
	c, err := loadToolCatalog(toolsYAML)
	return err != nil || !c.known(name)
}
