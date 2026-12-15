package cli

import (
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/lukassto/zaslon/internal/app"
	"github.com/lukassto/zaslon/internal/approval"
	"github.com/lukassto/zaslon/internal/audit"
	"github.com/lukassto/zaslon/internal/config"
	"github.com/lukassto/zaslon/internal/hook"
	"github.com/lukassto/zaslon/internal/learn"
	"github.com/lukassto/zaslon/internal/toolclass"
	"github.com/lukassto/zaslon/internal/version"
)

// Tool classifications in `zaslon learn`. A suggestion with a class names a
// tool that tools.yml does not list and the class its calls always had. Taking
// it creates no approval and no allow: the tool is judged as the stand-in of
// the class from then on, see internal/toolclass. It goes through the same
// gates as a learned approval, and the same limit of applies per day.

// kindToolClass is the kind of a classification in the documents of a client.
const kindToolClass = "tool-class"

// classStore opens the classification file.
func (c learnCmd) classStore(cfg config.Config) (*toolclass.Store, error) {
	tc, err := toolclass.DefaultConfig()
	if err != nil {
		return nil, err
	}
	return c.toolClassStore(cfg, tc)
}

// classInForce drops the suggestions of tools that are classified already. A
// classification does not end the evidence in the log, so without this the
// suggestion would stay on the screen for the rest of the window.
func (c learnCmd) classInForce(cfg config.Config, list []learn.Suggestion) []learn.Suggestion {
	store, err := c.classStore(cfg)
	if err != nil {
		return list
	}
	have, err := store.List()
	if err != nil {
		return list
	}
	return slices.DeleteFunc(list, func(s learn.Suggestion) bool {
		return s.Class != "" && slices.ContainsFunc(have, func(e toolclass.Entry) bool {
			return e.Tool == learn.ToolOf(s.Shape) && e.Class == s.Class
		})
	})
}

// applyClass is `--apply ID` for a classification, with the terminal question.
func (c learnCmd) applyClass(cfg config.Config, s learn.Suggestion) int {
	store, err := c.classStore(cfg)
	if err != nil {
		return c.fail(err)
	}
	tool := learn.ToolOf(s.Shape)
	c.printf(c.Out, "cli.learn.class_preview", "tool", tool, "class", s.Class, "stand_in", c.standIn(s.Class), "project", s.Project)
	if !c.ttyWeakenFor("learn", c.Msg.Text("cli.presence.text.learn_class", "tool", tool, "class", s.Class), "cli.learn.class_confirm") {
		return ExitFail
	}
	e, err := store.Add(tool, s.Class, s.ID, evidenceOf(s), c.Now())
	if err != nil {
		return c.fail(err)
	}
	c.printf(c.Out, "cli.learn.class_created", "id", e.ID, "tool", tool, "class", s.Class)
	return ExitOK
}

// standIn names the tool a class is judged as, for the messages.
func (c learnCmd) standIn(class string) string {
	tc, err := toolclass.DefaultConfig()
	if err != nil {
		return ""
	}
	return tc.Classes[class].StandIn
}

func evidenceOf(s learn.Suggestion) *toolclass.Evidence {
	return &toolclass.Evidence{Runs: s.Ran, Days: s.Days, First: s.First.UTC().Format(time.RFC3339), Last: s.Last.UTC().Format(time.RFC3339)}
}

// createClass stores the classification and the audit entry. Without the entry
// there is no classification: the entry is the rate limit and the record. It
// has the fields of a learned approval and no new ones, the rule and the shape
// name the tool and the class.
func (c learnCmd) createClass(cfg config.Config, o learnOpts, s learn.Suggestion, grace *learn.GraceDoc) int {
	store, err := c.classStore(cfg)
	if err != nil {
		return c.failJSON(o, learn.CodeInternal, err)
	}
	e, err := store.Add(learn.ToolOf(s.Shape), s.Class, s.ID, evidenceOf(s), c.Now())
	if err != nil {
		code := learn.CodeInternal
		if strings.Contains(err.Error(), "revoke some") {
			code = learn.CodeStoreFull
		}
		return c.failJSON(o, code, err)
	}
	sink := c.openAudit(cfg)
	if sink == nil {
		_ = store.Revoke(e.ID)
		return c.failMsg(o, learn.CodeAuditOff, "cli.learn.err.audit_off")
	}
	entry := audit.Entry{
		Version: 1, Event: eventLearnApply, Tool: "learn", Rule: s.Scope.Value, Shape: s.Shape, Project: s.Project,
		Approval: e.ID, ConfirmedBy: confirmedByUI, Reason: kindToolClass, ZaslonVersion: version.Version,
	}
	if err := sink.Append(entry); err != nil {
		_ = store.Revoke(e.ID)
		return c.failJSON(o, learn.CodeInternal, err)
	}
	doc := learn.ApprovalDoc{
		ID: e.ID, Kind: kindToolClass, Rule: s.Scope.Value, Shape: s.Shape, Project: s.Project,
		Created: e.Created, Suggestion: s.ID, InForce: true,
	}
	return c.jsonOut(learn.ApplyOut{Schema: learn.Schema, Approval: doc, Grace: grace}, ExitOK)
}

// unknownAsk is askOf for a tool that tools.yml does not list. The call asks
// as long as the tool is not classified as the class of this call. The call of
// a classified tool that no longer fits asks too, but then there is nothing to
// suggest: its shape is not one a class covers.
func (c learnCmd) unknownAsk(cfg config.Config, in hook.Input, project string) (rule, shape string, ok bool) {
	tc, err := toolclass.DefaultConfig()
	if err != nil {
		return "", "", false
	}
	inf := tc.Infer(in.ToolInput)
	if inf.Class == "" {
		return "", "", false
	}
	store, err := c.toolClassStore(cfg, tc)
	if err != nil {
		return "", "", false
	}
	if e, found, err := store.Lookup(in.ToolName); err != nil || (found && e.Class == inf.Class) {
		return "", "", false
	}
	return toolclass.RuleUnknownTool, inf.Shape(in.ToolName), project != ""
}

// unlisted says whether the guard has no list entry for the tool.
func unlisted(in hook.Input) bool { return app.Unlisted(in.ToolName) }

// classRows prints the classifications for `allow list`.
func (c allowCmd) classRows(cfg config.Config) int {
	store, err := learnCmd(c).classStore(cfg)
	if err != nil {
		return 0
	}
	list, err := store.List()
	if err != nil {
		return 0
	}
	for _, e := range list {
		c.printf(c.Out, "cli.allow.row_class", "id", e.ID, "tool", e.Tool, "class", e.Class, "created", e.Created)
	}
	return len(list)
}

// revokeClass is `allow revoke ID` for the id of a classification.
func (c allowCmd) revokeClass(cfg config.Config, id string) int {
	store, err := learnCmd(c).classStore(cfg)
	if err != nil {
		return c.fail(err)
	}
	if err := store.Revoke(id); err != nil {
		if errors.Is(err, toolclass.ErrNotFound) {
			return c.fail(approval.ErrNotFound)
		}
		return c.fail(err)
	}
	c.printf(c.Out, "cli.allow.revoked", "id", id)
	return ExitOK
}
