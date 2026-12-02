package secrets

import "sort"

// mergeHits sorts hits, drops invalid spans and merges overlapping ones. The
// merged span takes the rule of the highest precedence hit, then the longest.
func mergeHits(hits []hit, limit int) []Finding {
	valid := validHits(hits, limit)
	sort.Slice(valid, func(i, j int) bool { return hitLess(valid[i], valid[j]) })
	var out []Finding
	var best hit
	for i, h := range valid {
		if i > 0 && h.Start < out[len(out)-1].End {
			cur := &out[len(out)-1]
			cur.End = max(cur.End, h.End)
			if outranks(h, best) {
				best = h
				cur.Rule = h.Rule
			}
			continue
		}
		out = append(out, h.Finding)
		best = h
	}
	return out
}

func validHits(hits []hit, limit int) []hit {
	valid := make([]hit, 0, len(hits))
	for _, h := range hits {
		if h.Start >= 0 && h.End > h.Start && h.End <= limit {
			valid = append(valid, h)
		}
	}
	return valid
}

// hitLess orders by start, then longest first. The id makes the result stable
// although rules are collected in no fixed order.
func hitLess(a, b hit) bool {
	if a.Start != b.Start {
		return a.Start < b.Start
	}
	if a.End != b.End {
		return a.End > b.End
	}
	return a.Rule < b.Rule
}

func outranks(h, best hit) bool {
	return h.prio > best.prio || (h.prio == best.prio && h.End-h.Start > best.End-best.Start)
}
