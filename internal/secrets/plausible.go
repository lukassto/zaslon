package secrets

import "strings"

// plausible decides whether a value found next to a credential name should be
// redacted. envShape is true for a plain NAME=value line of an environment
// dump, where the shape alone already says the value is data and short
// human-chosen passwords are common. Precision matters more than recall here:
// redacting identifiers would damage code the agent has to work with.
func (c *classifier) plausible(kind nameKind, v string, quoted, envShape bool) bool {
	if kind == nameOther || v == "" {
		return false
	}
	lower := strings.ToLower(v)
	if c.looksLikePlaceholder(v, lower) || len(v) < c.minLen(kind, envShape) || c.looksLikePath(v, lower, quoted) {
		return false
	}
	if kind == namePassword {
		// A bare lower case word is more likely a type or a label than a
		// password. Quoted values and environment lines are taken as they are;
		// elsewhere a password needs a digit or a symbol.
		return quoted || envShape || c.hasDigitOrSymbol(v)
	}
	return c.randomEnough(v, quoted)
}

func (c *classifier) looksLikePlaceholder(v, lower string) bool {
	if c.words[lower] || allSame(v) || strings.IndexByte(c.vals.RejectFirst, v[0]) >= 0 {
		return true
	}
	for _, p := range c.parts {
		if strings.Contains(lower, p) {
			return true
		}
	}
	return false
}

func (c *classifier) minLen(kind nameKind, envShape bool) int {
	switch {
	case kind != namePassword:
		return c.vals.Token.MinLen
	case envShape:
		return c.vals.Password.EnvMinLen
	}
	return c.vals.Password.MinLen
}

// looksLikePath rejects unquoted paths and short hex literals.
func (c *classifier) looksLikePath(v, lower string, quoted bool) bool {
	if !quoted {
		for _, p := range c.vals.PathPrefixes {
			if strings.HasPrefix(v, p) {
				return true
			}
		}
	}
	return strings.HasPrefix(lower, c.vals.HexPrefix) && len(v) <= c.vals.HexMaxLen
}

func (c *classifier) hasDigitOrSymbol(v string) bool {
	return strings.ContainsAny(v, c.vals.Digits+c.vals.PasswordSymbols)
}

// randomEnough applies the token rules. Random tokens almost always contain a
// digit (a 32 character base64 token has none with probability 0.4 percent),
// while the false positives that matter, such as string tables and call
// chains, are words. Only a long, highly random value may do without. An
// unquoted dotted identifier such as pkg.Func is code unless it is long and
// random.
func (c *classifier) randomEnough(v string, quoted bool) bool {
	t := c.vals.Token
	h := shannon(v)
	if len(v) < t.StrictMinLen || h < t.MinEntropy || strings.ContainsAny(v, c.vals.Blanks) {
		return false
	}
	if !strings.ContainsAny(v, c.vals.Digits) && (len(v) < t.NoDigitMinLen || h < t.NoDigitMinEntropy) {
		return false
	}
	return quoted || !looksLikeIdentifier(v) || (len(v) >= t.IdentifierMinLen && h >= t.IdentifierMinEntropy)
}
