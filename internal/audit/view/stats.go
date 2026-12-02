package view

import (
	"sort"
	"time"

	"github.com/lukassto/zaslon/internal/audit"
)

// Count is a name with a number of entries.
type Count struct {
	Name string
	N    int
}

// Day is one bucket of the ask rate.
type Day struct {
	Label      string
	Total, Ask int
}

// Rate is the share of asks in the bucket, 0 for an empty one.
func (d Day) Rate() float64 {
	if d.Total == 0 {
		return 0
	}
	return float64(d.Ask) / float64(d.Total)
}

// Stats summarises entries that carry a verdict.
type Stats struct {
	Entries  int
	Rules    []Count // busiest first, then by name
	Verdicts []Count
	Days     []Day // oldest first
}

// Summarize counts per rule, per verdict and per day. Entries without a
// verdict (rotation or doctor records) are not counted.
func Summarize(entries []audit.Entry, layout, bucket string) Stats {
	rules, verdicts := map[string]int{}, map[string]int{}
	days := map[string]*Day{}
	var s Stats
	for _, e := range entries {
		if e.Verdict == "" {
			continue
		}
		s.Entries++
		verdicts[e.Verdict]++
		if e.Rule != "" {
			rules[e.Rule]++
		}
		if t, err := time.Parse(layout, e.Time); err == nil {
			label := t.UTC().Format(bucket)
			d := days[label]
			if d == nil {
				d = &Day{Label: label}
				days[label] = d
			}
			d.Total++
			if e.Verdict == "ask" {
				d.Ask++
			}
		}
	}
	s.Rules, s.Verdicts = sorted(rules), sorted(verdicts)
	for _, d := range days {
		s.Days = append(s.Days, *d)
	}
	sort.Slice(s.Days, func(i, j int) bool { return s.Days[i].Label < s.Days[j].Label })
	return s
}

func sorted(m map[string]int) []Count {
	out := make([]Count, 0, len(m))
	for k, v := range m {
		out = append(out, Count{k, v})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].N != out[j].N {
			return out[i].N > out[j].N
		}
		return out[i].Name < out[j].Name
	})
	return out
}
