package provenance

// numberHits sets Nth of every hit to the place of its value among the values
// of its kind in vals, which holds all values of the call, hits or not. The
// agent wrote the call, so "the 2nd URL" is enough for it to find the value.
func numberHits(hits []Hit, vals []Value) {
	for i := range hits {
		n := 0
		for _, v := range vals {
			if v.Kind != hits[i].Kind {
				continue
			}
			n++
			if v == hits[i].val {
				hits[i].Nth = n
				break
			}
		}
	}
}
