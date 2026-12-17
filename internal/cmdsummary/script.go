package cmdsummary

import (
	"slices"
	"strconv"
	"strings"

	"github.com/lukassto/zaslon/internal/policy"
)

// addScript summarises an interpreter that was given code, with the paths its
// code names.
func (r *run) addScript(cl *call) {
	lines := strings.Count(strings.TrimSpace(cl.c.Code), "\n") + 1
	text := r.text("script.one", "program", cl.lead)
	if lines > 1 {
		text = r.text("script.many", "program", cl.lead, "n", strconv.Itoa(lines))
	}
	w := Notable
	if len(cl.bypass)+len(cl.env) > 0 || cl.sudo != "" {
		w = Danger
	}
	r.push(step{text: text, weight: w})
	writes, reads := r.scriptPaths(cl.c.Code)
	if list := r.pathList(writes); list != "" {
		r.push(step{text: r.text("script.writes", "paths", list), weight: r.listWeight(writes, true)})
	}
	if list := r.pathList(reads); list != "" {
		r.push(step{text: r.text("script.reads", "paths", list), weight: r.listWeight(reads, false)})
	}
}

// scriptPaths splits the paths the code names into those it can write and
// those it only reads.
func (r *run) scriptPaths(code string) (writes, reads []string) {
	found := slices.DeleteFunc(policy.ScriptAccesses(code), func(a policy.PathAccess) bool { return !r.pathLike(a.Path) })
	for _, a := range found {
		if a.Write {
			writes = append(writes, a.Path)
		}
	}
	for _, a := range found {
		if !a.Write && !slices.Contains(writes, a.Path) && !slices.Contains(reads, a.Path) {
			reads = append(reads, a.Path)
		}
	}
	return writes, reads
}

// pathLike says a string that a script passes to a file call looks like a
// path: it has a directory part or a file name with an extension, or it is a
// sensitive name. A bare word or a suffix such as ".bak" is a fragment the
// analysis cannot place, so it is not shown as a file.
func (r *run) pathLike(p string) bool {
	if strings.Contains(p, "/") || r.sensitive(p) {
		return true
	}
	i := strings.LastIndex(p, ".")
	return i > 0 && i < len(p)-1
}

// pathList names the first paths and counts the rest, without duplicates.
func (r *run) pathList(paths []string) string {
	var uniq []string
	for _, p := range paths {
		if p = r.short(p); !slices.Contains(uniq, p) {
			uniq = append(uniq, p)
		}
	}
	n := r.d.Limits.ScriptPaths
	if len(uniq) <= n {
		return strings.Join(uniq, ", ")
	}
	return r.text("paths.more", "paths", strings.Join(uniq[:n], ", "), "n", strconv.Itoa(len(uniq)-n))
}
