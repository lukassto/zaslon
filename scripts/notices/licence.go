package main

import (
	"errors"
	"fmt"
	"io/fs"
	"path"
	"regexp"
	"slices"
	"strings"
)

// licenceText is one licence or notice file of a component.
type licenceText struct {
	file string
	ids  []string
	text string
}

// component is one row of the notices: a Go module or a data source.
type component struct {
	name, version, spdx, copyright, source string
	usedBy                                 []string
	texts                                  []licenceText
}

var errLicence = errors.New("licence")

func licErr(name, format string, args ...any) error {
	return fmt.Errorf("%w: %s: %s", errLicence, name, fmt.Sprintf(format, args...))
}

// resolver turns modules and data sources into components and applies the
// allow-list.
type resolver struct {
	cfg     *config
	matcher *matcher
}

// resolveModule reads the licence files of m from fsys, the module directory.
func (r *resolver) resolveModule(m linkedModule, fsys fs.FS) (component, error) {
	ov, hasOverride := r.cfg.overrides[m.path]
	files := ov.files
	if len(files) == 0 {
		var err error
		if files, err = r.discover(fsys); err != nil {
			return component{}, licErr(m.path, "%v", err)
		}
	}
	texts, err := r.readTexts(fsys, files, ov.spdx)
	if err != nil {
		return component{}, licErr(m.path, "%v", err)
	}
	ids := declaredOrDetected(texts, ov.spdx, hasOverride)
	if err := r.checkAllowed(m.path, ids, texts, hasOverride && len(ov.spdx) > 0); err != nil {
		return component{}, err
	}
	return component{
		name: m.path, version: m.version, spdx: strings.Join(ids, " AND "),
		copyright: copyrightLines(texts), source: r.sourceURL(m.path),
		usedBy: m.usedBy, texts: texts,
	}, nil
}

func declaredOrDetected(texts []licenceText, declared []string, hasOverride bool) []string {
	if hasOverride && len(declared) > 0 {
		return sortedUnique(slices.Clone(declared))
	}
	var ids []string
	for _, t := range texts {
		ids = append(ids, t.ids...)
	}
	return sortedUnique(ids)
}

// discover lists the licence and notice files in the root of a module.
func (r *resolver) discover(fsys fs.FS) ([]string, error) {
	entries, err := fs.ReadDir(fsys, ".")
	if err != nil {
		return nil, fmt.Errorf("read module directory: %w", err)
	}
	var files []string
	for _, e := range entries {
		if !e.IsDir() && (matchAny(r.cfg.licenceFiles, e.Name()) || matchAny(r.cfg.noticeFiles, e.Name())) {
			files = append(files, e.Name())
		}
	}
	if !slices.ContainsFunc(files, func(f string) bool { return matchAny(r.cfg.licenceFiles, f) }) {
		return nil, errNoLicenceFile
	}
	return files, nil
}

var errNoLicenceFile = errors.New("no licence file found, add an override after reading the module")

func matchAny(patterns []string, name string) bool {
	up := strings.ToUpper(path.Base(name))
	return slices.ContainsFunc(patterns, func(p string) bool {
		ok, err := path.Match(p, up)
		return err == nil && ok
	})
}

// readTexts reads the files. Notice files are kept as text and never matched.
// When the identifiers are declared, matching is skipped for licence files.
func (r *resolver) readTexts(fsys fs.FS, files, declared []string) ([]licenceText, error) {
	out := make([]licenceText, 0, len(files))
	for _, f := range files {
		raw, err := fs.ReadFile(fsys, f)
		if err != nil {
			return nil, fmt.Errorf("read %s: %w", f, err)
		}
		t := licenceText{file: f, text: canonical(string(raw))}
		if !matchAny(r.cfg.noticeFiles, f) && len(declared) == 0 {
			var forbidden []string
			t.ids, forbidden = r.matcher.identify(t.text)
			if len(forbidden) > 0 {
				return nil, fmt.Errorf("%s mentions forbidden licence %s", f, strings.Join(forbidden, ", "))
			}
		}
		out = append(out, t)
	}
	return out, nil
}

// checkAllowed fails for identifiers that are not allowed or not identified.
func (r *resolver) checkAllowed(name string, ids []string, texts []licenceText, declared bool) error {
	if len(ids) == 0 {
		return licErr(name, "cannot identify the licence of %s", fileNames(texts))
	}
	for _, id := range ids {
		switch {
		case slices.Contains(r.cfg.allow, id):
		case slices.Contains(r.cfg.review, id):
			return licErr(name, "%s needs a human review before it can be allowed", id)
		default:
			return licErr(name, "%s is not on the allow-list", id)
		}
	}
	for _, t := range texts {
		if !declared && len(t.ids) == 0 && !matchAny(r.cfg.noticeFiles, t.file) {
			return licErr(name, "cannot identify the licence in %s", t.file)
		}
	}
	return nil
}

func fileNames(texts []licenceText) string {
	names := make([]string, len(texts))
	for i, t := range texts {
		names[i] = t.file
	}
	return strings.Join(names, ", ")
}

// canonical normalises line endings and trailing space, so one text compares
// equal wherever it was read from.
func canonical(s string) string {
	lines := strings.Split(strings.ReplaceAll(s, "\r\n", "\n"), "\n")
	for i, l := range lines {
		lines[i] = strings.TrimRight(l, " \t")
	}
	return strings.Trim(strings.Join(lines, "\n"), "\n")
}

func copyrightLines(texts []licenceText) string {
	re := regexp.MustCompile(`(?i)^copyright\s*(?:\(c\)|©)?\s*\d{4}\b.*$`)
	var out []string
	for _, t := range texts {
		for _, l := range strings.Split(t.text, "\n") {
			if l = strings.TrimSpace(l); re.MatchString(l) && !slices.Contains(out, l) {
				out = append(out, l)
			}
		}
	}
	if len(out) == 0 {
		return "not stated in the licence file"
	}
	return strings.Join(out, "; ")
}

// sourceURL maps a module path to its repository.
func (r *resolver) sourceURL(module string) string {
	if u, ok := r.cfg.sourceURLs[module]; ok {
		return u
	}
	for _, rule := range r.cfg.urlRules {
		if rest, ok := strings.CutPrefix(module, rule.prefix); ok {
			parts := strings.Split(rest, "/")
			return rule.base + strings.Join(parts[:min(rule.segments, len(parts))], "/")
		}
	}
	return r.cfg.fallbackURL + module
}
