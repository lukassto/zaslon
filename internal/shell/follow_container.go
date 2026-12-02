package shell

import "strings"

func (b *builder) followDocker(fc *followCall) { b.followContainer(fc, false) }

func (b *builder) followKube(fc *followCall) { b.followContainer(fc, true) }

// followContainer records the command that docker, podman, nerdctl and
// kubectl run inside a container. It is parsed as an argument vector, not as
// a shell string, because that is how those tools hand it over.
func (b *builder) followContainer(fc *followCall, kube bool) {
	global := b.cfg.cmds.docker.global
	if kube {
		global = b.cfg.cmds.kube.global
	}
	i := skipOpts(fc.args, global)
	if i >= len(fc.args) {
		return
	}
	sub := fc.args[i].text
	i++
	if !kube {
		var ok bool
		if sub, i, ok = b.nestedSubcommand(fc.args, sub, i); !ok {
			return
		}
	}
	if !b.cfg.cmds.container.execSubs[sub] {
		return
	}
	rest := fc.args[i:]
	var words []field
	if kube {
		words = b.kubeCommand(rest)
	} else {
		words = b.dockerCommand(rest)
	}
	if len(words) == 0 {
		return
	}
	inner := child(fc.c, fc.name+" "+sub)
	b.simpleCommand(words, inner, cmdInput{raw: b.raw(joinTexts(words))})
}

// nestedSubcommand steps over a subcommand that groups more subcommands
// ("docker compose exec", "docker container run"). It returns the subcommand
// that counts, the index after it, and false when none follows.
func (b *builder) nestedSubcommand(args []field, sub string, i int) (string, int, bool) {
	t := b.cfg.cmds
	if !t.container.nestedSubs[sub] {
		return sub, i, true
	}
	if sub == t.container.compose {
		i += skipOpts(args[i:], t.docker.composeGlobal)
	}
	if i >= len(args) {
		return "", i, false
	}
	return args[i].text, i + 1, true
}

// kubeCommand returns the command of "kubectl exec POD -- cmd".
func (b *builder) kubeCommand(rest []field) []field {
	for i, f := range rest {
		if !f.dyn && f.text == "--" {
			return rest[i+1:]
		}
	}
	// The old form without "--": POD, then the command.
	i := skipOpts(rest, b.cfg.cmds.kube.execOpts)
	if i+1 >= len(rest) {
		return nil
	}
	return rest[i+1:]
}

// dockerCommand returns the command after the container or image. An
// --entrypoint replaces the image's own command word.
func (b *builder) dockerCommand(rest []field) []field {
	i, entry := b.scanDockerOpts(rest)
	i = min(i+1, len(rest)) // skip the container or image
	words := rest[i:]
	if entry != nil {
		return append([]field{*entry}, words...)
	}
	return words
}

// scanDockerOpts reads the options before the container or image. It returns
// the index of the first word that is not an option and the last entrypoint
// override it saw.
func (b *builder) scanDockerOpts(rest []field) (int, *field) {
	t := &b.cfg.cmds.docker
	var entry *field
	i := 0
	for i < len(rest) {
		f := rest[i]
		if f.dyn || f.glob {
			break
		}
		if f.text == "--" {
			i++
			break
		}
		if !isOption(f.text) {
			break
		}
		if e := entrypointOf(rest, i, t.entrypoint); e != nil {
			entry = e
		}
		i++
		if t.runOpts[f.text] {
			i++
		}
	}
	return i, entry
}

// entrypointOf returns the override that the option at rest[i] sets, or nil
// when it is not the entrypoint option. Both "--entrypoint X" and
// "--entrypoint=X" are accepted.
func entrypointOf(rest []field, i int, opt string) *field {
	t := rest[i].text
	if t == opt && i+1 < len(rest) {
		e := rest[i+1]
		return &e
	}
	if v, ok := strings.CutPrefix(t, opt+"="); ok {
		return &field{text: v}
	}
	return nil
}
