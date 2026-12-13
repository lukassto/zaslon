package provenance

import (
	"slices"
	"strings"
)

// researchAllowed drops the hits of a fetch that the session's own search
// asked for. A research session searches, then fetches the URLs the search
// returned, and each of those would otherwise ask. The URL must be the whole
// value that a source tool returned, so nothing can be appended to it, and an
// origin passes only [Config.Research] PerOrigin times. A URL that was only
// seen inside a fetched page is not a search result and keeps its hit, and so
// does every other value of the same call.
func (t *Tracker) researchAllowed(session, tool string, hits []Hit) ([]Hit, error) {
	if !t.research || !slices.Contains(t.cfg.Research.Tools, tool) {
		return hits, nil
	}
	urls, hosts, err := t.passedOrigins(session, hits)
	if err != nil {
		return hits, err
	}
	return slices.DeleteFunc(hits, func(h Hit) bool {
		return t.isSource(h) && (h.Kind == KindURL && urls[h.val.Text] || h.Kind == KindHost && hosts[h.val.Text])
	}), nil
}

// passedOrigins returns the search result URLs, and their hosts, whose origin
// has fetches left.
func (t *Tracker) passedOrigins(session string, hits []Hit) (urls, hosts map[string]bool, err error) {
	urls, hosts = map[string]bool{}, map[string]bool{}
	for _, h := range hits {
		if h.Kind != KindURL || !t.isSource(h) {
			continue
		}
		origin := originOf(h.val.Text)
		n, err := t.st.Fetched(session, origin)
		if err != nil {
			return nil, nil, err
		}
		if n < t.cfg.Research.PerOrigin {
			urls[h.val.Text] = true
			hosts[hostOf(strings.TrimPrefix(origin, schemeOf(origin)+"://"))] = true
		}
	}
	return urls, hosts, nil
}

func (t *Tracker) isSource(h Hit) bool { return slices.Contains(t.cfg.Research.Sources, h.Tool) }

// noteFetch counts a fetch of the research tools against its origin.
func (t *Tracker) noteFetch(session, tool string, input map[string]any) error {
	if !slices.Contains(t.cfg.Research.Tools, tool) {
		return nil
	}
	for _, v := range t.x.ExtractLeaves(inputLeaves(input, t.cfg.SkipFields, t.cfg.Limits.MaxInput)) {
		if v.Kind == KindURL {
			return t.st.NoteFetched(session, originOf(v.Text))
		}
	}
	return nil
}

func schemeOf(u string) string {
	s, _, _ := strings.Cut(u, "://")
	return s
}

// originOf is scheme, host and port of a URL value, which the extractor has
// already lower cased and stripped of user information in the host.
func originOf(u string) string {
	scheme, rest, ok := strings.Cut(u, "://")
	if !ok {
		return u
	}
	return scheme + "://" + hostPart(rest)
}
