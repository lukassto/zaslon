// Package approval holds typed, expiring approvals: a person lowers the verdict
// of one kind of call from ask to allow, for one rule or pack, one command
// shape, one project and a limited time.
//
// An approval can only turn an ask into an allow. It never covers a deny, a
// guard rule (selfprotect, canary, fail-closed), an internal answer, or a call
// of a tainted session, see [Config.Eligible]. The command shape is a
// generalised argument pattern, never the raw command, so an approval file
// holds no secret and "git push --force origin main" and
// "git push --force origin topic" share one shape.
//
// A scoped release is the second kind: it lowers every ask inside one directory
// tree or one session for a limited time, without a rule or a shape. It never
// covers what an approval never covers, nor the credential and secret rules
// that [ReleaseCfg] names, and it cannot be extended, see [Config.MatchRelease].
//
// The package reads and writes files through a small interface and takes the
// time from its caller. It has no network code.
package approval
