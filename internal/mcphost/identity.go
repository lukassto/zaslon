package mcphost

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"sort"
)

// canonVersion is part of the digested text, so a change of the canonical form
// can never produce a digest that an older form also produces.
const canonVersion = 1

// Summary is what a person is shown about a definition: everything the digest
// covers, with the values of the environment left out.
type Summary struct {
	Scope         Scope    `json:"scope"`
	Name          string   `json:"name"`
	Project       string   `json:"project,omitempty"`
	Type          string   `json:"type,omitempty"`
	Command       string   `json:"command,omitempty"`
	Args          []string `json:"args,omitempty"`
	URL           string   `json:"url,omitempty"`
	HeaderNames   []string `json:"header_names,omitempty"`
	HeadersHelper string   `json:"headers_helper,omitempty"`
	EnvNames      []string `json:"env_names,omitempty"`
}

// Entry is the identity of one definition. An invalid definition has no digest.
type Entry struct {
	Scope   Scope   `json:"scope"`
	Name    string  `json:"name"`
	Project string  `json:"project,omitempty"`
	Digest  string  `json:"digest,omitempty"`
	Summary Summary `json:"summary"`
	Invalid bool    `json:"invalid,omitempty"`
	Reason  string  `json:"reason,omitempty"`
}

type envPair struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}

// canon is the text that is digested. Field order is the struct order, and the
// environment is sorted by name, so equal definitions give equal bytes.
type canon struct {
	V             int       `json:"v"`
	Type          string    `json:"type"`
	Command       string    `json:"command"`
	Args          []string  `json:"args"`
	URL           string    `json:"url"`
	HeaderNames   []string  `json:"header_names"`
	HeadersHelper string    `json:"headers_helper,omitempty"`
	Env           []envPair `json:"env"`
}

// Identify computes the identity of a definition. The digest is an HMAC under
// the local random key of the state directory, over the whole canonical text.
// A plain hash would let anyone who reads a stored digest test guesses of a
// short token in an argument, a URL query or an environment value; the keyed
// digest cannot be tested without the key. Environment values enter the text as
// written, so a rotated literal token changes the digest and a ${VAR}
// reference does not.
func Identify(d Definition, key []byte, lim Limits) (Entry, error) {
	if len(key) < lim.MinKeyBytes {
		return Entry{}, ErrKey
	}
	e := Entry{Scope: d.Scope, Name: d.Name, Project: d.Project, Summary: summarize(d)}
	if d.Invalid {
		e.Invalid, e.Reason = true, d.Reason
		return e, nil
	}
	c := canon{
		V: canonVersion, Type: normalizedType(d), Command: d.Command, Args: nonNil(d.Args), URL: d.URL,
		HeaderNames: nonNil(d.HeaderNames), HeadersHelper: d.HeadersHelper, Env: envPairs(d.Env),
	}
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(c); err != nil {
		return Entry{}, fmt.Errorf("mcphost: canonical form: %w", err)
	}
	mac := hmac.New(sha256.New, key)
	mac.Write(buf.Bytes())
	e.Digest = hex.EncodeToString(mac.Sum(nil))
	return e, nil
}

// normalizedType makes the transport that the host defaults to explicit, so a
// file that omits "type" and one that writes "stdio" are the same server.
func normalizedType(d Definition) string {
	if d.Type == "" && d.Command != "" && d.URL == "" {
		return "stdio"
	}
	return d.Type
}

func summarize(d Definition) Summary {
	names := make([]string, 0, len(d.Env))
	for n := range d.Env {
		names = append(names, n)
	}
	sort.Strings(names)
	return Summary{
		Scope: d.Scope, Name: d.Name, Project: d.Project, Type: normalizedType(d), Command: d.Command,
		Args: d.Args, URL: d.URL, HeaderNames: d.HeaderNames, HeadersHelper: d.HeadersHelper, EnvNames: names,
	}
}

func envPairs(env map[string]string) []envPair {
	pairs := make([]envPair, 0, len(env))
	for name, value := range env {
		pairs = append(pairs, envPair{name, value})
	}
	sort.Slice(pairs, func(i, j int) bool { return pairs[i].Name < pairs[j].Name })
	return pairs
}

func nonNil(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}
