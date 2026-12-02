package taint

import "time"

// merge folds src into st and reports whether st changed. max is the source cap.
func merge(st *State, src Source, now time.Time, limit int) bool {
	changed := !st.Tainted || src.Tier > st.Tier
	st.Tainted = true
	st.Tier = max(st.Tier, src.Tier)
	if src.At.IsZero() {
		src.At = now
	}
	src.At = src.At.UTC()
	for i := range st.Sources {
		if st.Sources[i].Kind == src.Kind && st.Sources[i].Ref == src.Ref {
			if src.Tier > st.Sources[i].Tier {
				st.Sources[i].Tier = src.Tier
				return true
			}
			return changed
		}
	}
	if len(st.Sources) < limit {
		st.Sources = append(st.Sources, src)
		return true
	}
	return evict(st, src) || changed
}

// evict replaces the oldest entry of the lowest tier by src, but only if src
// ranks higher than that entry. The session tier never drops, whatever is evicted.
func evict(st *State, src Source) bool {
	victim := 0
	for i, c := range st.Sources {
		if c.Tier < st.Sources[victim].Tier {
			victim = i
		}
	}
	if src.Tier <= st.Sources[victim].Tier {
		return false
	}
	st.Sources = append(append(st.Sources[:victim:victim], st.Sources[victim+1:]...), src)
	return true
}
