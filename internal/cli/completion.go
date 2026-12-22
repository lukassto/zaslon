package cli

import (
	"context"
	_ "embed" // the completion scripts and the value data are files next to the code
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"
)

//go:embed data/completion.zsh
var completionZsh string

//go:embed data/completion.bash
var completionBash string

//go:embed data/completion.fish
var completionFish string

//go:embed data/completion.yml
var completionYAML []byte

// hiddenComplete is the command the completion scripts call. It is not in the
// registry, so help, the docs test and the candidates never list it.
const hiddenComplete = "__complete"

// completionDirective is the last line of the output of __complete: what the
// shell adds after the candidates.
type completionDirective int

const (
	directiveNone  completionDirective = 0
	directiveFiles completionDirective = 1
	directiveDirs  completionDirective = 2
)

// completionData is what the usage texts do not say, see data/completion.yml.
type completionData struct {
	FlagKinds   map[string]valueKind `yaml:"flag_kinds"`
	Positionals map[string]valueKind `yaml:"positional_kinds"`
}

func loadCompletionData() completionData {
	var d completionData
	// The file is embedded and a test parses it: a failure leaves the fixed
	// candidates and drops the dynamic ones.
	_ = yaml.Unmarshal(completionYAML, &d)
	return d
}

// completionCmd is `zaslon completion zsh|bash|fish`. It only prints a script:
// it never writes a shell file, so the person decides where it goes.
type completionCmd struct{ shared }

// completionScripts maps a shell to its script. The words are the choices of
// the usage text.
func completionScripts() map[string]string {
	return map[string]string{"zsh": completionZsh, "bash": completionBash, "fish": completionFish}
}

func (c completionCmd) Run(_ context.Context, args []string) int {
	if len(args) == 1 && (args[0] == "-h" || args[0] == "--help") {
		c.print(c.Out, "cli.usage.completion")
		return ExitOK
	}
	if len(args) != 1 {
		return c.usageError("cli.usage.completion", "")
	}
	script, ok := completionScripts()[args[0]]
	if !ok {
		return c.usageError("cli.usage.completion", "")
	}
	_, _ = c.Out.Write([]byte(script))
	return ExitOK
}

// candidate is one completion: the text and a short help line.
type candidate struct {
	Value, Desc string
}

// completeCmd is the hidden `zaslon __complete WORD...`. The last word is the
// one being completed and may be empty. It only reads: usage texts, the taint
// and grant files of the state directory and the built-in rule ids. It makes
// no network call, runs nothing the words name and prints no secret, only
// command words, flags, ids and project labels.
type completeCmd struct{ shared }

func (c completeCmd) Run(_ context.Context, args []string) int {
	if len(args) == 0 {
		args = []string{""}
	}
	cands, dir := c.candidates(args)
	for _, cd := range cands {
		if cd.Desc != "" {
			c.line(c.Out, cd.Value+"\t"+cd.Desc)
		} else {
			c.line(c.Out, cd.Value)
		}
	}
	c.line(c.Out, ":"+itoa(int(dir)))
	return ExitOK
}

// candidates answers for the words after "zaslon".
func (c completeCmd) candidates(words []string) ([]candidate, completionDirective) {
	data := loadCompletionData()
	specs := c.commandSpecs(data.FlagKinds)
	cur, before := words[len(words)-1], words[:len(words)-1]
	if len(before) == 0 {
		out := make([]candidate, 0, len(specs))
		for _, sp := range specs {
			out = append(out, candidate{sp.Name, sp.Desc})
		}
		return filterPrefix(out, cur), directiveNone
	}
	i := slices.IndexFunc(specs, func(sp cmdSpec) bool { return sp.Name == before[0] })
	if i < 0 {
		return nil, directiveNone
	}
	return c.inCommand(specs[i], data, before[1:], cur)
}

// position is where the typed words stand inside a command.
type position struct {
	typed   []string
	seen    map[string]bool
	pending *flagSpec
}

// locate walks the words before the current one. A flag that takes a value
// swallows the next word, which is how the flag package parses it too.
func locate(spec cmdSpec, words []string) position {
	p := position{seen: map[string]bool{}}
	for _, w := range words {
		if p.pending != nil {
			p.pending = nil
			continue
		}
		if !strings.HasPrefix(w, "-") {
			p.typed = append(p.typed, w)
			continue
		}
		name, _, hasValue := strings.Cut(strings.TrimLeft(w, "-"), "=")
		p.seen[name] = true
		if f, ok := findFlag(spec, p.typed, name); ok && f.Takes && !hasValue {
			p.pending = &f
		}
	}
	return p
}

// compatible reports whether the typed words so far can lead to the form.
func compatible(f formSpec, typed []string) bool {
	for i := 0; i < len(f.Path) && i < len(typed); i++ {
		if f.Path[i] != typed[i] {
			return false
		}
	}
	return true
}

// activeForms are the forms whose path is fully typed and longest.
func activeForms(spec cmdSpec, typed []string) []formSpec {
	depth := -1
	out := make([]formSpec, 0, len(spec.Forms))
	for _, f := range spec.Forms {
		if !compatible(f, typed) || len(f.Path) > len(typed) {
			continue
		}
		switch {
		case len(f.Path) > depth:
			depth, out = len(f.Path), append(out[:0], f)
		case len(f.Path) == depth:
			out = append(out, f)
		}
	}
	return out
}

func findFlag(spec cmdSpec, typed []string, name string) (flagSpec, bool) {
	for _, f := range activeForms(spec, typed) {
		for _, fl := range f.Flags {
			if fl.Name == name {
				return fl, true
			}
		}
	}
	return flagSpec{}, false
}

func (c completeCmd) inCommand(spec cmdSpec, data completionData, words []string, cur string) ([]candidate, completionDirective) {
	p := locate(spec, words)
	if p.pending != nil {
		return c.values(*p.pending, cur, "")
	}
	if strings.HasPrefix(cur, "-") {
		if name, val, ok := strings.Cut(strings.TrimLeft(cur, "-"), "="); ok {
			if f, found := findFlag(spec, p.typed, name); found && f.Takes {
				return c.values(f, val, "--"+name+"=")
			}
			return nil, directiveNone
		}
		return filterPrefix(flagCandidates(spec, p), cur), directiveNone
	}
	out, dir := c.words(spec, data, p)
	if len(out) == 0 && dir == directiveNone && cur == "" {
		out = flagCandidates(spec, p)
	}
	return filterPrefix(out, cur), dir
}

// words are the subcommands and the positional argument that can come next.
func (c completeCmd) words(spec cmdSpec, data completionData, p position) ([]candidate, completionDirective) {
	var out []candidate
	for _, f := range spec.Forms {
		if compatible(f, p.typed) && len(f.Path) > len(p.typed) {
			w := f.Path[len(p.typed)]
			if !slices.ContainsFunc(out, func(cd candidate) bool { return cd.Value == w }) {
				out = append(out, candidate{w, spec.Descs[w]})
			}
		}
	}
	for _, f := range activeForms(spec, p.typed) {
		if len(p.typed) != len(f.Path) || f.Positional == "" {
			continue
		}
		kind := data.Positionals[strings.Join(append([]string{spec.Name}, f.Path...), " ")]
		if kind == kindNone {
			kind = data.Positionals[f.Positional]
		}
		more, dir := c.values(flagSpec{Kind: kind}, "", "")
		if dir != directiveNone {
			return out, dir
		}
		out = append(out, more...)
	}
	return out, directiveNone
}

func flagCandidates(spec cmdSpec, p position) []candidate {
	var out []candidate
	for _, f := range activeForms(spec, p.typed) {
		for _, fl := range f.Flags {
			if p.seen[fl.Name] || slices.ContainsFunc(out, func(cd candidate) bool { return cd.Value == "--"+fl.Name }) {
				continue
			}
			out = append(out, candidate{"--" + fl.Name, spec.Descs["--"+fl.Name]})
		}
	}
	return out
}

// values lists what a flag or an argument of the given kind can take. prefix
// is put in front of each value for the --flag=value form.
func (c completeCmd) values(f flagSpec, cur, prefix string) ([]candidate, completionDirective) {
	var out []candidate
	switch f.Kind {
	case kindEnum:
		for _, v := range f.Values {
			out = append(out, candidate{Value: v})
		}
	case kindFile:
		return nil, directiveFiles
	case kindDir:
		return nil, directiveDirs
	case kindSession:
		out = c.sessionCandidates()
	case kindRule:
		out = ruleCandidates()
	case kindGrant:
		out = c.grantCandidates()
	case kindNone:
	}
	for i := range out {
		out[i].Value = prefix + out[i].Value
	}
	return filterPrefix(out, prefix+cur), directiveNone
}

// filterPrefix keeps the candidates that start with prefix and are one plain
// word, so that nothing a store holds can break the line format.
func filterPrefix(in []candidate, prefix string) []candidate {
	var out []candidate
	for _, cd := range in {
		if strings.HasPrefix(cd.Value, prefix) && plainWord(cd.Value) && plainText(cd.Desc) {
			out = append(out, cd)
		}
	}
	return out
}

func plainWord(s string) bool {
	return s != "" && !strings.ContainsFunc(s, func(r rune) bool { return r <= ' ' || r == 0x7f })
}

func plainText(s string) bool {
	return !strings.ContainsFunc(s, func(r rune) bool { return r < ' ' || r == 0x7f })
}
