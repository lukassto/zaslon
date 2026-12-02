package app

import (
	"bytes"
	"encoding/json"
	"strings"

	"github.com/lukassto/zaslon/internal/audit"
	"github.com/lukassto/zaslon/internal/fingerprint"
	"github.com/lukassto/zaslon/internal/hook"
	"github.com/lukassto/zaslon/internal/secrets"
)

// remember fingerprints the secrets of a tool output: the spans the redactor
// reported, and the tokens of a credential file the agent read. Only a keyed
// fingerprint is stored. A failure is a warning, because losing the record
// silently lowers the guard for the rest of the session.
func (e *Evaluator) remember(in hook.Input, found []string, res *PostResult) {
	f := e.d.Fingerprints
	if f == nil {
		return
	}
	cfg := f.cfg
	var values []fingerprintValue
	for _, v := range found {
		if fingerprint.Eligible(v, fingerprint.ClassFinding, cfg) {
			values = append(values, fingerprintValue{v, fingerprint.ClassFinding})
		}
	}
	for _, v := range e.credentialTokens(in) {
		values = append(values, fingerprintValue{v, fingerprint.ClassCredentialFile})
	}
	if len(values) == 0 {
		return
	}
	ids, err := f.store(in.SessionID, values)
	if err != nil {
		e.report(err)
		res.Warning = joinWarnings(res.Warning, e.d.Msg.Text("app.post.fingerprint_failed", "tool", in.ToolName))
		return
	}
	if len(ids) > 0 {
		e.record(audit.Entry{
			Event: eventFingerprint, Session: in.SessionID, Tool: in.ToolName,
			Rule: ruleSessionSecretEgress, Reason: reasonStored,
			InputSHA256: audit.HashInput(in.ToolResponse), Preview: previewIDs(ids),
		})
	}
}

type fingerprintValue struct {
	text  string
	class fingerprint.Class
}

// store adds the values to the session's set under the session lock and returns
// the ids of the fingerprints that are new. A stored set that cannot be read is
// replaced by an empty one and reported, so one damaged file does not end the
// protection of the session.
func (f *Fingerprints) store(session string, values []fingerprintValue) ([]string, error) {
	var ids []string
	var damaged error
	err := f.files.UpdateSidecar(session, f.cfg.FileSuffix, func(old []byte) ([]byte, error) {
		set, err := f.openSet(old)
		if err != nil {
			damaged = err
			if set, err = fingerprint.NewSet(f.rand, f.cfg); err != nil {
				return nil, err
			}
		}
		for _, v := range values {
			if id, ok := set.Add(v.text, v.class, f.cfg); ok {
				ids = append(ids, id)
			}
		}
		return set.Marshal()
	})
	if err != nil {
		return nil, err
	}
	return ids, damaged
}

// openSet parses the stored set, or starts a new one when there is none.
func (f *Fingerprints) openSet(old []byte) (*fingerprint.Set, error) {
	if old == nil {
		return fingerprint.NewSet(f.rand, f.cfg)
	}
	return fingerprint.Unmarshal(old, f.cfg)
}

// credentialTokens returns the tokens of a credential file that the agent read.
func (e *Evaluator) credentialTokens(in hook.Input) []string {
	f := e.d.Fingerprints
	if !f.readsFiles(in.ToolName) {
		return nil
	}
	call := BuildCall(in, e.d.Call)
	if len(call.Paths) == 0 {
		return nil
	}
	if _, ok := secrets.CredentialPath(call.Paths[0], call.Home); !ok {
		return nil
	}
	var texts []string
	var v any
	dec := json.NewDecoder(bytes.NewReader(in.ToolResponse))
	if dec.Decode(&v) != nil {
		return nil
	}
	collectStrings(v, &texts)
	var out []string
	for _, t := range texts {
		out = append(out, fingerprint.Tokens(t, fingerprint.ClassCredentialFile, f.cfg)...)
	}
	return out
}

func previewIDs(ids []string) string {
	if len(ids) > maxAuditIDs {
		ids = ids[:maxAuditIDs]
	}
	return strings.Join(ids, ",")
}
