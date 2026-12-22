package grant

import (
	"regexp"
	"strings"
)

// extensionOnly matches a name part that is wildcards and an extension, like
// "*.md": the extension alone does not name a file.
var extensionOnly = regexp.MustCompile(`\.[A-Za-z0-9]+$`)

// IsBroad says that a glob has no literal file-name part: "*", "**", "*.md"
// and "**/*.md" match files all over the scope, while "AGENTS.md",
// ".husky/*" and "lint*.yml" name something. A broad glob is allowed, the
// person is warned.
func IsBroad(glob string) bool {
	for _, seg := range strings.Split(strings.TrimPrefix(glob, "./"), "/") {
		if literalName(seg) {
			return false
		}
	}
	return true
}

// literalName says that a segment names something: it has no wildcard, or it
// keeps a literal character once the wildcards and a trailing extension are
// taken away.
func literalName(seg string) bool {
	if seg == "" || seg == "**" {
		return false
	}
	if !strings.ContainsAny(seg, "*?[") {
		return true
	}
	rest := extensionOnly.ReplaceAllString(seg, "")
	return strings.Trim(rest, "*?[].") != ""
}

// BroadGlobs returns the globs of a list that are broad.
func BroadGlobs(globs []string) []string {
	var out []string
	for _, g := range globs {
		if IsBroad(g) {
			out = append(out, g)
		}
	}
	return out
}
