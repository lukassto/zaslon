package mcphost

// ResolveEntry picks the entry the host starts for a server name from the
// entries of every file that was read, by the same scope order as [Set.Resolve].
// An entry that could not be read has no identity: ErrInvalid. The entries
// carry names and scopes only, so the digest of the winner is what a caller
// compares to a record.
func ResolveEntry(entries []Entry, managedPresent bool, server string) (Entry, error) {
	defs := make([]Definition, len(entries))
	for i, e := range entries {
		defs[i] = Definition{Scope: e.Scope, Name: e.Name, Project: e.Project}
	}
	res, err := NewSet(defs, managedPresent).Resolve(server)
	if err != nil {
		return Entry{}, err
	}
	for _, e := range entries {
		if e.Scope == res.Effective.Scope && e.Name == res.Effective.Name {
			if e.Invalid {
				return Entry{}, ErrInvalid
			}
			return e, nil
		}
	}
	return Entry{}, ErrNotFound
}
