package secrets

import "strings"

// scanKubeSecrets redacts the values of data and stringData in Kubernetes
// Secret manifests, in YAML and in JSON. Every value is redacted whatever its
// entropy: base64 is an encoding, not protection, and a short password is as
// secret as a long one. ConfigMaps and other kinds are left alone unless a
// Secret appears in the same YAML document (or anywhere in a JSON text).
func (s *structural) scanKubeSecrets(re structuralRegexes, text string, out []hit) []hit {
	kinds := re.kubeKind.FindAllStringSubmatchIndex(text, s.p.Kubernetes.MaxMatches)
	if len(kinds) == 0 {
		return out
	}
	for _, k := range kinds {
		if isJSONKind(k) {
			out = s.scanJSONDataObjects(re, text, out)
			break
		}
	}
	done := make(map[int]bool)
	for _, k := range kinds {
		if isJSONKind(k) {
			continue
		}
		lo := strings.LastIndex(text[:k[0]], s.p.Kubernetes.DocumentSeparator) + 1
		if done[lo] {
			continue
		}
		done[lo] = true
		hi := len(text)
		if i := strings.Index(text[k[1]:], s.p.Kubernetes.DocumentSeparator); i >= 0 {
			hi = k[1] + i
		}
		out = s.scanYAMLData(re, text, lo, hi, out)
	}
	return out
}

// isJSONKind reports whether the kind match carried an opening quote, which
// marks a JSON document.
func isJSONKind(k []int) bool { return k[3] > k[2] }

// scanJSONDataObjects redacts every string value inside "data" and
// "stringData" objects.
func (s *structural) scanJSONDataObjects(re structuralRegexes, text string, out []hit) []hit {
	for _, loc := range re.jsonDataKey.FindAllStringIndex(text, s.p.Kubernetes.MaxMatches) {
		objStart := loc[1] - 1
		_, objEnd, ok := s.jsonValueSpan(text, objStart)
		if !ok {
			continue
		}
		out = s.jsonObjectValues(text, objStart, objEnd, out)
	}
	return out
}

// jsonObjectValues redacts the values of the keys of the object text[start:end].
func (s *structural) jsonObjectValues(text string, start, end int, out []hit) []hit {
	for j := start + 1; j < end; j++ {
		if text[j] != '"' {
			continue
		}
		keyEnd := jsonStringEnd(text, j)
		k := keyEnd
		for k < end && isJSONSpace(text[k]) {
			k++
		}
		if k < end && text[k] == ':' {
			vs, ve, ok := s.jsonValueSpan(text, k+1)
			if ok && ve > vs && text[vs] != '{' {
				out = append(out, s.hit(s.ids.KubernetesSecretData, vs, min(ve, end), s.prios.Specific))
			}
			j = max(ve, keyEnd) - 1
			continue
		}
		j = keyEnd - 1
	}
	return out
}
