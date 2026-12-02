package canary

// List returns the registered canaries, oldest first. The error reports
// corrupt records, the list holds the valid ones.
func (s *Store) List() ([]Canary, error) {
	snap, err := s.Load()
	return snap.Canaries(), err
}

// Paths returns the decoy paths for the policy to match.
func (s *Store) Paths() ([]string, error) {
	snap, err := s.Load()
	return snap.Paths(), err
}

// Check loads the registry and tests one path, see [Snapshot.Check]. Hooks
// that ask several questions should call [Store.Load] once instead.
func (s *Store) Check(path string) (Canary, bool, error) {
	snap, err := s.Load()
	c, ok := snap.Check(path)
	return c, ok, err
}

// Match loads the registry and searches text, see [Matcher.Match].
func (s *Store) Match(text string) ([]Hit, error) {
	snap, err := s.Load()
	return snap.Match(text), err
}
