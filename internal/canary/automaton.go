package canary

// automaton is an Aho-Corasick matcher over byte strings. It finds every
// needle in one pass over the text, so the cost grows with the text and not
// with the number of needles.
type automaton struct {
	nodes []node
	root  [byteRange]int32
}

type node struct {
	edges []edge
	fail  int32
	out   []int32
}

type edge struct {
	b  byte
	to int32
}

// buildAutomaton indexes needles by their position in the slice.
func buildAutomaton(needles []string) *automaton {
	a := &automaton{nodes: make([]node, 1, 1+len(needles)*16)}
	for id, needle := range needles {
		a.insert(needle, int32(id))
	}
	a.link()
	return a
}

func (a *automaton) insert(needle string, id int32) {
	state := int32(0)
	for i := range len(needle) {
		next := a.child(state, needle[i])
		if next < 0 {
			next = int32(len(a.nodes)) //nolint:gosec // bounded by the sum of needle lengths
			a.nodes = append(a.nodes, node{})
			a.addEdge(state, needle[i], next)
		}
		state = next
	}
	a.nodes[state].out = append(a.nodes[state].out, id)
}

func (a *automaton) addEdge(from int32, b byte, to int32) {
	if from == 0 {
		a.root[b] = to
	}
	a.nodes[from].edges = append(a.nodes[from].edges, edge{b: b, to: to})
}

// child returns the trie child of state for b, or -1.
func (a *automaton) child(state int32, b byte) int32 {
	if state == 0 {
		if to := a.root[b]; to != 0 {
			return to
		}
		return -1
	}
	for _, e := range a.nodes[state].edges {
		if e.b == b {
			return e.to
		}
	}
	return -1
}

// link computes failure links breadth first and merges the outputs of the
// failure chain into each node, so a needle that is a suffix of another is
// reported too.
func (a *automaton) link() {
	queue := make([]int32, 0, len(a.nodes))
	for _, e := range a.nodes[0].edges {
		queue = append(queue, e.to)
	}
	for len(queue) > 0 {
		state := queue[0]
		queue = queue[1:]
		for _, e := range a.nodes[state].edges {
			f := a.fallback(a.nodes[state].fail, e.b)
			a.nodes[e.to].fail = f
			a.nodes[e.to].out = append(a.nodes[e.to].out, a.nodes[f].out...)
			queue = append(queue, e.to)
		}
	}
}

// fallback follows failure links from state until a node has a child for b.
func (a *automaton) fallback(state int32, b byte) int32 {
	for {
		if to := a.child(state, b); to >= 0 {
			return to
		}
		if state == 0 {
			return 0
		}
		state = a.nodes[state].fail
	}
}

// scan reports the id of every needle occurrence. It stops when emit returns false.
func (a *automaton) scan(text string, emit func(id int32) bool) {
	state := int32(0)
	for i := range len(text) {
		state = a.fallback(state, text[i])
		for _, id := range a.nodes[state].out {
			if !emit(id) {
				return
			}
		}
	}
}
