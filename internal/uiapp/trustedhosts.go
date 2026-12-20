package uiapp

import (
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"go.yaml.in/yaml/v3"

	"github.com/lukassto/zaslon/internal/config"
	"github.com/lukassto/zaslon/internal/taint"
	"github.com/lukassto/zaslon/internal/uiapi"
)

// trustedKey is the config key that holds the list, the one the hook reads.
const trustedKey = "taint.trusted_hosts"

// Codes of a refusal that no pattern parser gives: the page asked for
// something that is no pattern at all. They sit next to the codes of
// [taint.PatternError] in the Detail of a check.
const (
	refusedSpace = "space"
	refusedURL   = "url"
	refusedAny   = "any"
	refusedEmpty = "empty"
)

// trustedMeta is trusted-hosts.json: what the dashboard keeps per entry. The
// config key stays a plain list of patterns, so `zaslon config get` and the
// hook never see this file, and an entry that was added by hand just has no
// note and no time.
type trustedMeta struct {
	Version int                         `json:"version"`
	Hosts   map[string]trustedMetaEntry `json:"hosts"`
}

type trustedMetaEntry struct {
	Note    string `json:"note,omitempty"`
	AddedAt string `json:"added_at,omitempty"`
}

func (b *Backend) configFile() string {
	if f := b.deps.Paths.ConfigFile; f != "" {
		return f
	}
	return filepath.Join(b.deps.Paths.ConfigDir, b.cfg.Trusted.ConfigFile)
}

func (b *Backend) metaFile() string {
	return filepath.Join(b.deps.Paths.ConfigDir, b.cfg.Trusted.MetaFile)
}

// keyOf is how the hook names a pattern: trimmed and lower case.
func keyOf(raw string) string { return strings.ToLower(strings.TrimSpace(raw)) }

// readTrusted returns the file as it is and the entries of taint.trusted_hosts
// in the user's config file. A missing file is an empty list.
func (b *Backend) readTrusted() ([]byte, []string, error) {
	data, err := b.deps.Files.ReadFile(b.configFile())
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil, nil
	}
	if err != nil {
		return nil, nil, uiapi.Fail(uiapi.CodeUnavailable, "the config file could not be read")
	}
	var doc struct {
		Taint struct {
			TrustedHosts []string `yaml:"trusted_hosts"`
		} `yaml:"taint"`
	}
	if err := yaml.Unmarshal(data, &doc); err != nil {
		return data, nil, uiapi.Fail(uiapi.CodeRefused, "the config file does not parse, so the list is not changed from here")
	}
	return data, doc.Taint.TrustedHosts, nil
}

func (b *Backend) readTrustedMeta() trustedMeta {
	m := trustedMeta{Version: 1, Hosts: map[string]trustedMetaEntry{}}
	raw, err := b.deps.Files.ReadFile(b.metaFile())
	if err != nil {
		return m
	}
	// A damaged file costs the notes, never the list, which lives elsewhere.
	if json.Unmarshal(raw, &m) != nil || m.Hosts == nil {
		return trustedMeta{Version: 1, Hosts: map[string]trustedMetaEntry{}}
	}
	return m
}

func (b *Backend) writeTrustedMeta(m trustedMeta) error {
	m.Version = 1
	raw, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return uiapi.Fail(uiapi.CodeInternal, "the notes could not be encoded")
	}
	if err := b.deps.Files.WriteFile(b.metaFile(), raw, b.cfg.PolicyFileMode); err != nil {
		return uiapi.Fail(uiapi.CodeUnavailable, "the notes could not be written")
	}
	return nil
}

// TrustedHosts lists the entries with their metadata and last use.
func (b *Backend) TrustedHosts(context.Context) (uiapi.TrustedHostList, error) {
	out := uiapi.TrustedHostList{Items: []uiapi.TrustedHost{}}
	_, list, err := b.readTrusted()
	if err != nil {
		out.Problem = "unreadable"
		return out, nil //nolint:nilerr // the tab shows the problem instead of failing
	}
	if _, err := taint.NewHostSet(list); err != nil {
		out.Problem = "invalid"
	}
	meta := b.readTrustedMeta()
	var used map[string]int64
	if b.deps.Taint != nil {
		used, _ = b.deps.Taint.TrustedUse()
	}
	for _, raw := range list {
		out.Items = append(out.Items, b.hostOf(raw, meta, used))
	}
	// Newest first; entries without a time keep the order of the file after them.
	slices.SortStableFunc(out.Items, func(a, c uiapi.TrustedHost) int { return strings.Compare(c.AddedAt, a.AddedAt) })
	return out, nil
}

func (b *Backend) hostOf(raw string, meta trustedMeta, used map[string]int64) uiapi.TrustedHost {
	key := keyOf(raw)
	h := uiapi.TrustedHost{Pattern: key, Type: taint.PatternHost}
	if info, err := taint.DescribePattern(raw); err == nil {
		h.Type, h.Addresses, h.First, h.Last, h.Domain = info.Type, int(min(info.Addresses, 1<<31)), info.First, info.Last, info.Domain
	}
	if m, ok := meta.Hosts[key]; ok {
		h.Note, h.AddedAt = m.Note, m.AddedAt
	}
	if ms, ok := used[key]; ok {
		h.LastUsed = time.UnixMilli(ms).UTC().Format(time.RFC3339)
	}
	return h
}

// CheckTrustedHost judges a pattern with the parser of the hook, then looks
// for a duplicate or an entry that already covers it.
func (b *Backend) CheckTrustedHost(_ context.Context, pattern string) (uiapi.TrustedHostCheckResult, error) {
	_, list, err := b.readTrusted()
	if err != nil {
		var api *uiapi.Error
		if !errors.As(err, &api) || api.Code != uiapi.CodeRefused {
			return uiapi.TrustedHostCheckResult{}, err
		}
		list = nil
	}
	return judgeTrusted(pattern, list), nil
}

// judgeTrusted is the pure part of a check, so a test can run it on a table.
func judgeTrusted(pattern string, list []string) uiapi.TrustedHostCheckResult {
	res := uiapi.TrustedHostCheckResult{State: "bad", Issue: "refused"}
	if code := preRefusal(pattern); code != "" {
		res.Detail = code
		return res
	}
	info, err := taint.DescribePattern(pattern)
	if err != nil {
		res.Detail = refusalDetail(err)
		return res
	}
	res.Canonical, res.Type, res.First, res.Last, res.Domain = info.Canonical, info.Type, info.First, info.Last, info.Domain
	res.Addresses = int(min(info.Addresses, 1<<31))
	res.State, res.Issue = "ok", ""
	for _, e := range list {
		if keyOf(e) == info.Canonical {
			res.State, res.Issue = "warn", "duplicate"
			return res
		}
		if ei, err := taint.DescribePattern(e); err == nil && ei.Canonical == info.Canonical {
			res.State, res.Issue = "warn", "duplicate"
			return res
		}
	}
	if cover := taint.Covering(list, info); cover != "" {
		res.State, res.Issue, res.Detail = "warn", "covered", cover
	}
	return res
}

// preRefusal names the shapes that are plainly no pattern, so the page can say
// what to do instead of quoting the parser. The parser still has the last word.
func preRefusal(raw string) string {
	p := strings.TrimSpace(raw)
	switch {
	case p == "":
		return refusedEmpty
	case strings.IndexFunc(p, unicode.IsSpace) >= 0:
		return refusedSpace
	case p == "*" || p == "*.*" || p == "*.":
		return refusedAny
	case looksLikeURL(p):
		return refusedURL
	}
	return ""
}

// looksLikeURL reports a scheme, a query, a fragment, a port or a path: a
// person pasted an address instead of a host. A slash followed by a bare
// prefix length is a CIDR range and passes.
func looksLikeURL(p string) bool {
	if strings.Contains(p, "://") || strings.Contains(p, "?") || strings.Contains(p, "#") {
		return true
	}
	if i := strings.LastIndex(p, ":"); i >= 0 && strings.Count(p, ":") == 1 && isNumber(p[i+1:]) {
		return true
	}
	i := strings.Index(p, "/")
	return i >= 0 && (strings.ContainsAny(p[i+1:], "./") || !isNumber(p[i+1:]))
}

// isNumber reports whether s is a decimal number.
func isNumber(s string) bool {
	_, err := strconv.Atoi(s)
	return err == nil
}

// refusalDetail turns the error of the parser into a code, with the number it
// needs as a suffix.
func refusalDetail(err error) string {
	var pe *taint.PatternError
	if !errors.As(err, &pe) {
		return taint.RefusedBadHost
	}
	switch pe.Code {
	case taint.RefusedNetworkWide:
		return pe.Code + ":" + strconv.Itoa(pe.Bits)
	case taint.RefusedWildcardNarrow:
		return pe.Code + ":" + strconv.Itoa(pe.Labels)
	}
	return pe.Code
}

// AddTrustedHost adds one pattern. The server decides what a valid pattern is:
// it judges the pattern again, requires the typed confirmation to equal the
// canonical form, and proves presence before it writes the config file.
func (b *Backend) AddTrustedHost(ctx context.Context, who *uiapi.Actor, in uiapi.TrustedHostAdd) (uiapi.TrustedHostResult, error) {
	b.trustMu.Lock()
	defer b.trustMu.Unlock()
	data, list, err := b.readTrusted()
	if err != nil {
		return uiapi.TrustedHostResult{}, err
	}
	res := judgeTrusted(in.Pattern, list)
	switch {
	case res.Issue == "refused":
		return uiapi.TrustedHostResult{}, uiapi.Fail(uiapi.CodeBadRequest, "this pattern would trust too much or is no host")
	case res.Issue == "duplicate":
		return uiapi.TrustedHostResult{}, uiapi.Fail(uiapi.CodeConflict, "this host is already on the list")
	case in.Confirm != res.Canonical:
		return uiapi.TrustedHostResult{}, uiapi.Fail(uiapi.CodeBadRequest, "the typed confirmation does not match the pattern")
	}
	note, err := b.cleanNote(in.Note)
	if err != nil {
		return uiapi.TrustedHostResult{}, err
	}
	if len(list) >= b.cfg.Trusted.MaxItems {
		return uiapi.TrustedHostResult{}, uiapi.Fail(uiapi.CodeRefused, "the list is full")
	}
	if err := b.deps.Prover.Prove(ctx, who, "trust the host "+res.Canonical); err != nil {
		return uiapi.TrustedHostResult{}, err
	}
	if err := b.writeTrusted(data, append(slices.Clone(list), res.Canonical)); err != nil {
		return uiapi.TrustedHostResult{}, err
	}
	meta := b.readTrustedMeta()
	added := b.deps.Now().UTC().Format(time.RFC3339)
	meta.Hosts[res.Canonical] = trustedMetaEntry{Note: note, AddedAt: added}
	if err := b.writeTrustedMeta(meta); err != nil {
		// The host is trusted already; losing the note is the lesser harm.
		b.logf("trusted_meta_failed", "error_class", "write")
	}
	b.auditChange("trusted_host_add")
	return uiapi.TrustedHostResult{Host: b.hostOf(res.Canonical, meta, nil), GraceExpires: graceOf(who)}, nil
}

// RemoveTrustedHost takes one pattern off the list.
func (b *Backend) RemoveTrustedHost(ctx context.Context, who *uiapi.Actor, pattern string) (uiapi.TrustedHostRemoved, error) {
	b.trustMu.Lock()
	defer b.trustMu.Unlock()
	data, list, err := b.readTrusted()
	if err != nil {
		return uiapi.TrustedHostRemoved{}, err
	}
	key := keyOf(pattern)
	i := slices.IndexFunc(list, func(e string) bool { return keyOf(e) == key })
	if i < 0 {
		return uiapi.TrustedHostRemoved{}, uiapi.Fail(uiapi.CodeNotFound, "this host is not on the list")
	}
	if err := b.deps.Prover.Prove(ctx, who, "stop trusting the host "+key); err != nil {
		return uiapi.TrustedHostRemoved{}, err
	}
	if err := b.writeTrusted(data, slices.Delete(slices.Clone(list), i, i+1)); err != nil {
		return uiapi.TrustedHostRemoved{}, err
	}
	meta := b.readTrustedMeta()
	delete(meta.Hosts, key)
	if err := b.writeTrustedMeta(meta); err != nil {
		b.logf("trusted_meta_failed", "error_class", "write")
	}
	b.auditChange("trusted_host_remove")
	return uiapi.TrustedHostRemoved{Removed: key, GraceExpires: graceOf(who)}, nil
}

// SaveTrustedHostNote changes the note of one entry. The note never changes
// what is trusted, so it needs the armed session but no proof of presence.
func (b *Backend) SaveTrustedHostNote(_ context.Context, who *uiapi.Actor, in uiapi.TrustedHostNote) (uiapi.TrustedHostResult, error) {
	b.trustMu.Lock()
	defer b.trustMu.Unlock()
	_, list, err := b.readTrusted()
	if err != nil {
		return uiapi.TrustedHostResult{}, err
	}
	key := keyOf(in.Pattern)
	if !slices.ContainsFunc(list, func(e string) bool { return keyOf(e) == key }) {
		return uiapi.TrustedHostResult{}, uiapi.Fail(uiapi.CodeNotFound, "this host is not on the list")
	}
	note, err := b.cleanNote(in.Note)
	if err != nil {
		return uiapi.TrustedHostResult{}, err
	}
	meta := b.readTrustedMeta()
	e := meta.Hosts[key]
	e.Note = note
	meta.Hosts[key] = e
	if err := b.writeTrustedMeta(meta); err != nil {
		return uiapi.TrustedHostResult{}, err
	}
	b.auditChange("trusted_host_note")
	return uiapi.TrustedHostResult{Host: b.hostOf(key, meta, nil), GraceExpires: graceOf(who)}, nil
}

// cleanNote trims a note and refuses one that is too long or holds control characters.
func (b *Backend) cleanNote(note string) (string, error) {
	note = strings.TrimSpace(note)
	if utf8.RuneCountInString(note) > b.cfg.Trusted.NoteMax || strings.IndexFunc(note, unicode.IsControl) >= 0 {
		return "", uiapi.Fail(uiapi.CodeBadRequest, "the note is too long or holds control characters")
	}
	return note, nil
}

// writeTrusted stores the list in the config file with the same editor that
// `zaslon config set` uses, so comments and the other keys stay and the
// result is a file the guard loads.
func (b *Backend) writeTrusted(data []byte, list []string) error {
	key, ok := config.Lookup(trustedKey)
	if !ok {
		return uiapi.Fail(uiapi.CodeInternal, "the trusted hosts key is missing from this build")
	}
	out, err := config.SetInFile(data, key, strings.Join(list, ","))
	if err != nil {
		return uiapi.Fail(uiapi.CodeInternal, "the config file could not be edited")
	}
	if err := b.deps.Files.WriteFile(b.configFile(), out, b.cfg.PolicyFileMode); err != nil {
		return uiapi.Fail(uiapi.CodeUnavailable, "the config file could not be written")
	}
	return nil
}

// graceOf is the end of the presence window of the actor, nil when none is open.
func graceOf(who *uiapi.Actor) *string {
	if who == nil || who.Grace == nil {
		return nil
	}
	if tok, exp := who.Grace.Get(); tok != "" {
		v := exp.UTC().Format(time.RFC3339)
		return &v
	}
	return nil
}
