package secrets

import "strings"

// scanDockerEnv redacts secret-named entries of a JSON "Env": ["K=V", ...]
// array, the shape of docker inspect and of container runtime configs.
func (s *structural) scanDockerEnv(text string, out []hit) []hit {
	key := s.p.Docker.Key
	for i := 0; ; {
		rel := strings.Index(text[i:], key)
		if rel < 0 {
			return out
		}
		j := i + rel + len(key)
		i = j
		j = skipSpace(text, j)
		if j >= len(text) || text[j] != ':' {
			continue
		}
		j = skipSpace(text, j+1)
		if j >= len(text) || text[j] != '[' {
			continue
		}
		_, end, ok := s.jsonValueSpan(text, j)
		if !ok {
			continue
		}
		out = s.dockerEntries(text, j, end, out)
		i = end
	}
}

// dockerEntries checks every "NAME=value" string element of the array text[j:end].
func (s *structural) dockerEntries(text string, j, end int, out []hit) []hit {
	for k := j + 1; k < end; k++ {
		if text[k] != '"' {
			continue
		}
		se := jsonStringEnd(text, k)
		elem := text[k+1 : max(k+1, se-1)]
		if eq := strings.IndexByte(elem, '='); eq > 0 {
			kind := s.cls.classify(elem[:eq])
			if s.cls.plausible(kind, elem[eq+1:], true, true) {
				out = append(out, s.hit(s.ids.EnvSecret, k+1+eq+1, k+1+len(elem), s.prios.Context))
			}
		}
		k = se - 1
	}
	return out
}
