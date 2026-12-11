package secrets

// Literals reports the secret literals in s: spans that match one of the
// rules of limits.yml literal_rules, the formats with a fixed provider prefix.
// It is meant for a command line or a tool input before the call runs, where
// the generic and context rules of Redact would flag too much ordinary text.
// Findings never carry text and never overlap. No encoding is decoded and no
// structural scanner runs: a literal that is hidden by an encoding is the
// business of Redact on the output side.
//
// A rule that cannot run is reported as a finding with the scan-limit id, so
// a broken catalogue asks instead of staying quiet. Input beyond MaxInput is
// reported the same way for the part that was not scanned.
func (r *Redactor) Literals(s string) []Finding {
	if s == "" {
		return nil
	}
	eng, err := r.rules.get(r.buildRules)
	if err != nil {
		return []Finding{{Rule: r.limits.SystemRules.ScanLimit, Start: 0, End: len(s)}}
	}
	keep := eng.idx.literalSet(r.limits.LiteralRules)
	scan, tail := s, ""
	if len(s) > r.limits.MaxInput {
		scan, tail = s[:r.limits.MaxInput], s[r.limits.MaxInput:]
	}
	var hits []hit
	size, overlap := r.limits.ChunkSize, r.limits.ChunkOverlap
	for start := 0; start < len(scan); start += size {
		end := min(start+size+overlap, len(scan))
		hits = eng.runOnly(scan[start:end], start, hits, keep)
	}
	if tail != "" {
		hits = append(hits, hit{Finding{Rule: r.limits.SystemRules.Oversize, Start: len(scan), End: len(s)}, r.limits.Priorities.Generic})
	}
	return mergeHits(hits, len(s))
}
