package secrets

import "sort"

// segment is a stretch of an output text and the stretch of the original input
// it stands for: either unredacted text copied one to one, or a placeholder
// standing for a whole finding.
type segment struct {
	outStart, outEnd   int
	origStart, origEnd int
	placeholder        bool
}

// segments describes the output that replacing findings in the original input
// produces. Empty stretches are left out.
func (r *Redactor) segments(findings []Finding, origLen int) []segment {
	ph := r.limits.Placeholder
	var segs []segment
	out, prev := 0, 0
	for _, f := range findings {
		if f.Start > prev {
			segs = append(segs, segment{out, out + f.Start - prev, prev, f.Start, false})
			out += f.Start - prev
		}
		n := len(ph.Prefix) + len(f.Rule) + len(ph.Suffix)
		segs = append(segs, segment{out, out + n, f.Start, f.End, true})
		out += n
		prev = f.End
	}
	if prev < origLen {
		segs = append(segs, segment{out, out + origLen - prev, prev, origLen, false})
	}
	return segs
}

// mapBack translates hits found in an output text into hits on the original
// input. A boundary inside a placeholder moves to the edge of the finding the
// placeholder stands for, so a hit that touches a placeholder covers the whole
// finding. The precedence of the hit is kept. origLen is the length of the
// original input.
func (r *Redactor) mapBack(hits []hit, findings []Finding, origLen int) []hit {
	segs := r.segments(findings, origLen)
	out := make([]hit, 0, len(hits))
	for _, h := range hits {
		start, ok1 := mapPoint(segs, h.Start, true)
		end, ok2 := mapPoint(segs, h.End, false)
		if ok1 && ok2 && end > start {
			out = append(out, hit{Finding{Rule: h.Rule, Start: start, End: end}, h.prio})
		}
	}
	return out
}

// mapPoint maps an offset of the output to one of the original input. A start
// belongs to the segment it begins in, an end to the segment it ends in.
func mapPoint(segs []segment, at int, isStart bool) (int, bool) {
	var i int
	if isStart {
		i = sort.Search(len(segs), func(k int) bool { return segs[k].outEnd > at })
	} else {
		i = sort.Search(len(segs), func(k int) bool { return segs[k].outEnd >= at })
	}
	if i == len(segs) {
		return 0, false
	}
	s := segs[i]
	switch {
	case !s.placeholder:
		return s.origStart + (at - s.outStart), true
	case isStart:
		return s.origStart, true
	}
	return s.origEnd, true
}
