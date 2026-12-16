package uiapp

import (
	"context"
	"crypto/subtle"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/lukassto/zaslon/internal/approval"
	"github.com/lukassto/zaslon/internal/uiapi"
)

const historyDir = "policy-history"

// SavePolicy writes the user policy file: the text must pass validation, the
// base hash must be the file as the page saw it, the old file is kept as a
// version, and the proof of presence comes first.
func (b *Backend) SavePolicy(ctx context.Context, who *uiapi.Actor, in uiapi.PolicySave) (uiapi.PolicySaved, error) {
	cur, err := b.PolicyFile(ctx)
	if err != nil {
		return uiapi.PolicySaved{}, err
	}
	if subtle.ConstantTimeCompare([]byte(cur.Hash), []byte(in.BaseHash)) != 1 {
		return uiapi.PolicySaved{}, uiapi.Fail(uiapi.CodeConflict, "the policy file changed since you opened it")
	}
	if v, err := b.ValidateRules(ctx, in.Text); err != nil || !v.OK {
		return uiapi.PolicySaved{}, uiapi.Fail(uiapi.CodeBadRequest, "the draft does not validate")
	}
	return b.writePolicy(ctx, who, cur, []byte(in.Text), "save the rule file")
}

func (b *Backend) writePolicy(ctx context.Context, who *uiapi.Actor, cur uiapi.PolicyFile, text []byte, action string) (uiapi.PolicySaved, error) {
	if err := b.deps.Prover.Prove(ctx, who, action); err != nil {
		return uiapi.PolicySaved{}, err
	}
	out := uiapi.PolicySaved{}
	if cur.Exists {
		name := filepath.Join(b.deps.Paths.ConfigDir, historyDir, b.deps.Now().UTC().Format("20060102T150405Z")+"-"+cur.Hash[:8]+".yml")
		if err := b.deps.Files.WriteFile(name, []byte(cur.Text), b.cfg.PolicyFileMode); err != nil {
			return out, uiapi.Fail(uiapi.CodeUnavailable, "the old version could not be kept")
		}
		out.Backup = name
		b.pruneHistory()
	}
	if err := b.deps.Files.WriteFile(b.deps.Paths.PolicyFile, text, b.cfg.PolicyFileMode); err != nil {
		return out, uiapi.Fail(uiapi.CodeUnavailable, "the policy file could not be written")
	}
	out.Hash = hashOf(text)
	b.auditChange("policy_save")
	if who != nil && who.Grace != nil {
		if tok, exp := who.Grace.Get(); tok != "" {
			v := exp.UTC().Format(time.RFC3339)
			out.GraceExpires = &v
		}
	}
	return out, nil
}

// pruneHistory removes the oldest versions above the cap. A failed removal is
// not an error of the save: the old versions only take room.
func (b *Backend) pruneHistory() {
	dir := filepath.Join(b.deps.Paths.ConfigDir, historyDir)
	names, err := b.deps.Files.List(dir)
	if err != nil || len(names) <= b.cfg.PolicyHistoryMax {
		return
	}
	sort.Strings(names) // the names start with the time, so the oldest come first
	for _, n := range names[:len(names)-b.cfg.PolicyHistoryMax] {
		_ = b.deps.Files.Remove(filepath.Join(dir, n))
	}
}

// PolicyVersions lists the kept versions, newest first.
func (b *Backend) PolicyVersions(context.Context) (uiapi.PolicyVersions, error) {
	out := uiapi.PolicyVersions{Items: []uiapi.PolicyVersion{}}
	names, err := b.deps.Files.List(filepath.Join(b.deps.Paths.ConfigDir, historyDir))
	if err != nil {
		return out, nil //nolint:nilerr // no history yet
	}
	sort.Sort(sort.Reverse(sort.StringSlice(names)))
	for _, n := range names {
		data, err := b.deps.Files.ReadFile(filepath.Join(b.deps.Paths.ConfigDir, historyDir, n))
		if err != nil {
			continue
		}
		t, _ := time.Parse("20060102T150405Z", strings.SplitN(n, "-", 2)[0])
		out.Items = append(out.Items, uiapi.PolicyVersion{ID: strings.TrimSuffix(n, ".yml"), Time: t.UTC().Format(time.RFC3339), Hash: hashOf(data), Size: len(data)})
	}
	return out, nil
}

// RestorePolicy makes a kept version the policy file again, like a save. A
// version that was valid under older rules may not be under the current ones,
// so it is validated first, like a draft: a broken policy file makes the hook
// fail closed, and the page must not report that as a success.
func (b *Backend) RestorePolicy(ctx context.Context, who *uiapi.Actor, id string) (uiapi.PolicySaved, error) {
	if strings.ContainsAny(id, `/\.`) || id == "" {
		return uiapi.PolicySaved{}, uiapi.Fail(uiapi.CodeBadRequest, "not a version id")
	}
	data, err := b.deps.Files.ReadFile(filepath.Join(b.deps.Paths.ConfigDir, historyDir, id+".yml"))
	if err != nil {
		return uiapi.PolicySaved{}, uiapi.Fail(uiapi.CodeNotFound, "no such version")
	}
	cur, err := b.PolicyFile(ctx)
	if err != nil {
		return uiapi.PolicySaved{}, err
	}
	if v, err := b.ValidateRules(ctx, string(data)); err != nil || !v.OK {
		return uiapi.PolicySaved{}, uiapi.Fail(uiapi.CodeBadRequest, "this version does not validate under the current rules, so it is not restored")
	}
	return b.writePolicy(ctx, who, cur, data, "restore a rule file version")
}

// CreateApproval makes a typed approval after the proof of presence. The store
// checks eligibility, shape and bounds, so the dashboard cannot make one the
// guard would refuse.
func (b *Backend) CreateApproval(ctx context.Context, who *uiapi.Actor, in uiapi.CreateApproval) (uiapi.ApprovalResult, error) {
	if in.Shape == "" || (in.Rule == "") == (in.Pack == "") {
		return uiapi.ApprovalResult{}, uiapi.Fail(uiapi.CodeBadRequest, "an approval needs a shape and one rule or one pack")
	}
	scope := approval.Scope{Kind: "rule", Value: in.Rule}
	if in.Pack != "" {
		scope = approval.Scope{Kind: "pack", Value: in.Pack}
	}
	if in.Project == "" {
		return uiapi.ApprovalResult{}, uiapi.Fail(uiapi.CodeBadRequest, "an approval needs a project directory")
	}
	if err := b.deps.Prover.Prove(ctx, who, "approve "+in.Shape); err != nil {
		return uiapi.ApprovalResult{}, err
	}
	a, err := b.deps.Approvals.Add(approval.NewApproval{Scope: scope, Shape: in.Shape, Project: approval.Project{Path: in.Project}, TTL: time.Duration(in.ExpiresSeconds) * time.Second}, b.deps.Now())
	if err != nil {
		return uiapi.ApprovalResult{}, uiapi.Fail(uiapi.CodeBadRequest, err.Error())
	}
	b.auditChange("approval_create")
	res := uiapi.ApprovalResult{Approval: b.itemOf(a)}
	if who != nil && who.Grace != nil {
		if tok, exp := who.Grace.Get(); tok != "" {
			v := exp.UTC().Format(time.RFC3339)
			res.GraceExpires = &v
		}
	}
	return res, nil
}
