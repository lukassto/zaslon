// Package notifydigest turns the audit log and the approvals into the numbers of
// the weekly digest. It only reads, and it passes on counts and rule ids: the
// entries of the log hold no command text, and the digest type has no field
// that could carry any.
package notifydigest
