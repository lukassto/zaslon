package shell

// notebook collects the distinct notes of one analysis, up to a cap.
type notebook struct {
	max  int
	list []string
	seen map[string]bool
}

func newNotebook(maxNotes int) *notebook {
	return &notebook{max: maxNotes, seen: map[string]bool{}}
}

// add records a note once. Notes beyond the cap are dropped.
func (n *notebook) add(text string) {
	if n.seen[text] || len(n.list) >= n.max {
		return
	}
	n.seen[text] = true
	n.list = append(n.list, text)
}
