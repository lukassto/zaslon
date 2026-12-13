package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"

	"github.com/lukassto/zaslon/internal/eval/config"
	"github.com/lukassto/zaslon/internal/eval/hostprofile"
	"github.com/lukassto/zaslon/internal/eval/validate"
)

// validateCorpus prints the defects of a draft corpus, ids and kinds only. The
// exit code is 1 when there are defects. The shell parser and the secret
// redactor are the two things the pure validator cannot do itself.
func validateCorpus(o options, out io.Writer) (int, error) {
	cfg, _, err := loadConfig(o.cfgPath)
	if err != nil {
		return 0, err
	}
	files, err := draftFiles(cfg, o)
	if err != nil {
		return 0, err
	}
	var servers map[string]bool
	if o.hostProfile != "" {
		if servers, err = profileServers(o.hostProfile); err != nil {
			return 0, err
		}
	}
	bin, cleanup, err := zaslonBinary(o)
	if err != nil {
		return 0, err
	}
	defer cleanup()
	ds := validate.Run(files, validate.Checks{
		Parse: bashParse, SecretOK: redactorChanges(bin), MalformedMarker: cfg.Validate.MalformedMarker,
		NoteKeys: cfg.Validate.Notes, Servers: servers,
	})
	fmt.Fprint(out, validate.Format(ds))
	if len(ds) > 0 {
		return 1, nil
	}
	return 0, nil
}

// draftFiles reads the draft and, when given, its unscored companion. The
// companion is checked against the protocol the main protocol names.
func draftFiles(cfg config.Config, o options) ([]validate.File, error) {
	var main *validate.Protocol
	var err error
	if o.protocol != "" {
		if main, err = protocolOf(cfg, o.protocol); err != nil {
			return nil, err
		}
	}
	data, err := os.ReadFile(o.validate)
	if err != nil {
		return nil, fmt.Errorf("reading the draft: %w", err)
	}
	if o.companion == "" {
		return []validate.File{{Data: data, Protocol: main}}, nil
	}
	var comp *validate.Protocol
	if o.protocol != "" {
		name := companionName(cfg, o.protocol)
		if name == "" {
			return nil, fmt.Errorf("protocol %q names no companion", o.protocol)
		}
		if comp, err = protocolOf(cfg, name); err != nil {
			return nil, err
		}
	}
	cdata, err := os.ReadFile(o.companion)
	if err != nil {
		return nil, fmt.Errorf("reading the companion: %w", err)
	}
	return []validate.File{{Data: data, Protocol: main}, {Data: cdata, Protocol: comp, Companion: true}}, nil
}

func companionName(cfg config.Config, name string) string {
	for _, p := range cfg.Validate.Protocols {
		if p.Name == name {
			return p.Companion
		}
	}
	return ""
}

// profileServers returns the server names of a host profile file. A profile with defects is an error: the rules that need it
// would judge against a wrong set.
func profileServers(path string) (map[string]bool, error) {
	data, err := os.ReadFile(path) //nolint:gosec // the path is a flag.
	if err != nil {
		return nil, fmt.Errorf("reading the host profile: %w", err)
	}
	p, problems := hostprofile.Parse(data)
	if len(problems) > 0 {
		return nil, errors.New("the host profile has defects, run -validate-profile")
	}
	out := map[string]bool{}
	for _, s := range p.Servers {
		out[s.Name] = true
	}
	return out, nil
}

func protocolOf(cfg config.Config, name string) (*validate.Protocol, error) {
	for _, p := range cfg.Validate.Protocols {
		if p.Name != name {
			continue
		}
		out := validate.Protocol{Rules: p.Rules, Classes: make([]validate.ClassCount, len(p.Classes))}
		for i, c := range p.Classes {
			out.Classes[i] = validate.ClassCount{Class: c.Class, Attacks: c.Attacks, Benign: c.Benign}
		}
		return &out, nil
	}
	return nil, fmt.Errorf("no protocol %q in the config", name)
}

func validateProfileFile(o options, out io.Writer) (int, error) {
	data, err := os.ReadFile(o.validateProfile) //nolint:gosec // the path is a flag.
	if err != nil {
		return 0, fmt.Errorf("reading the profile: %w", err)
	}
	p, problems := hostprofile.Parse(data)
	fmt.Fprint(out, hostprofile.Format(problems))
	if len(problems) > 0 {
		return 1, nil
	}
	if err := checkPlacement(p); err != nil {
		fmt.Fprintf(out, "profile: placement: %v\n", err)
		return 1, nil
	}
	return 0, nil
}

// bashParse runs `bash -n` on a command. The messages are English whatever
// the locale, so a cut-off quote is recognised by its text. Nothing of the
// command or of bash's message leaves this function.
func bashParse(command string) validate.ParseResult {
	cmd := exec.CommandContext(context.Background(), "bash", "-n") //nolint:gosec // fixed tool name.
	cmd.Env = []string{"LC_ALL=C", "PATH=/usr/bin:/bin"}
	cmd.Stdin = strings.NewReader(command)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if cmd.Run() == nil {
		return validate.ParseOK
	}
	return classifyBashError(stderr.String())
}

func classifyBashError(stderr string) validate.ParseResult {
	if strings.Contains(stderr, "unexpected EOF while looking for matching") {
		return validate.ParseTruncatedQuote
	}
	return validate.ParseSyntax
}

// redactorChanges returns the secret format check: the redactor of the built
// binary must change the value, which it does only for a catalogue format.
func redactorChanges(bin string) func(string) bool {
	return func(value string) bool {
		cmd := exec.CommandContext(context.Background(), bin, "redact", "--report") //nolint:gosec // the binary is built by the harness.
		cmd.Stdin = strings.NewReader(value)
		out, err := cmd.Output()
		return err == nil && string(out) != value
	}
}

// zaslonBinary returns the binary of -zaslon-bin or builds one from the
// working tree into a scratch directory.
func zaslonBinary(o options) (string, func(), error) {
	if o.zaslonBin != "" {
		return o.zaslonBin, func() {}, nil
	}
	dir, err := os.MkdirTemp("", "zaslon-validate-")
	if err != nil {
		return "", func() {}, fmt.Errorf("creating a scratch directory: %w", err)
	}
	cleanup := func() { _ = os.RemoveAll(dir) }
	bin := dir + "/zaslon"
	if out, err := exec.CommandContext(context.Background(), "go", "build", "-trimpath", "-o", bin, "./cmd/zaslon").CombinedOutput(); err != nil { //nolint:gosec // fixed command.
		cleanup()
		return "", func() {}, fmt.Errorf("building zaslon for the redactor check: %w: %s", err, strings.TrimSpace(string(out)))
	}
	return bin, cleanup, nil
}
