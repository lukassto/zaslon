package secrets

import "strings"

// scanTerraform redacts values Terraform itself marks as sensitive: the
// "value" next to "sensitive": true in terraform output -json, and every
// attribute listed as true in "sensitive_values" of terraform show -json and
// of state files. Secret-named attributes such as "password" are caught by the
// assignment rule independently.
func (s *structural) scanTerraform(re structuralRegexes, text string, out []hit) []hit {
	out = s.terraformMarked(re, text, out)
	return s.terraformSensitiveValues(text, out)
}

// terraformMarked handles `"sensitive": true` followed by a "value" key.
func (s *structural) terraformMarked(re structuralRegexes, text string, out []hit) []hit {
	t := s.p.Terraform
	for _, loc := range re.terraformSensitive.FindAllStringIndex(text, t.MaxMatches) {
		window := text[loc[1]:min(len(text), loc[1]+t.ValueWindow)]
		vi := strings.Index(window, t.ValueKey)
		if vi < 0 {
			continue
		}
		p := skipSpace(text, loc[1]+vi+len(t.ValueKey))
		if p >= len(text) || text[p] != ':' {
			continue
		}
		if vs, ve, ok := s.jsonValueSpan(text, p+1); ok && ve > vs {
			out = append(out, s.hit(s.ids.TerraformSensitive, vs, ve, s.prios.Specific))
		}
	}
	return out
}

// terraformSensitiveValues handles the "sensitive_values" objects.
func (s *structural) terraformSensitiveValues(text string, out []hit) []hit {
	key := s.p.Terraform.SensitiveValuesKey
	for i := 0; ; {
		rel := strings.Index(text[i:], key)
		if rel < 0 {
			return out
		}
		j := i + rel + len(key)
		i = j
		for j < len(text) && (text[j] == ':' || isJSONSpace(text[j])) {
			j++
		}
		if j >= len(text) || text[j] != '{' {
			continue
		}
		_, end, ok := s.jsonValueSpan(text, j)
		if !ok {
			continue
		}
		for _, k := range s.trueKeys(text[j:end]) {
			out = s.redactKeyValues(text, `"`+k+`"`, out)
		}
		i = end
	}
}

// trueKeys lists the keys of a JSON object text whose value is the literal
// true, at any nesting depth, up to the configured maximum.
func (s *structural) trueKeys(obj string) []string {
	var keys []string
	for i := 0; i < len(obj) && len(keys) < s.p.Terraform.MaxKeys; i++ {
		if obj[i] != '"' {
			continue
		}
		e := jsonStringEnd(obj, i)
		k := skipSpace(obj, e)
		if k < len(obj) && obj[k] == ':' {
			k = skipSpace(obj, k+1)
			if strings.HasPrefix(obj[k:], "true") && e-i > 2 {
				keys = append(keys, obj[i+1:e-1])
			}
		}
		i = e - 1
	}
	return keys
}

// redactKeyValues redacts the value of every `"key": value` occurrence of
// quoted in text, skipping boolean markers.
func (s *structural) redactKeyValues(text, quoted string, out []hit) []hit {
	n := 0
	for i := 0; n < s.p.Terraform.MaxMatches; n++ {
		rel := strings.Index(text[i:], quoted)
		if rel < 0 {
			break
		}
		p := i + rel + len(quoted)
		i = p
		p = skipSpace(text, p)
		if p >= len(text) || text[p] != ':' {
			continue
		}
		vs, ve, ok := s.jsonValueSpan(text, p+1)
		if !ok || ve <= vs {
			continue
		}
		if v := text[vs:ve]; v == "true" || v == "false" || v == "null" {
			continue
		}
		out = append(out, s.hit(s.ids.TerraformSensitive, vs, ve, s.prios.Specific))
	}
	return out
}
