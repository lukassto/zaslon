package zaslonguard

import (
	"context"
	"fmt"
	"path/filepath"
	"strconv"

	"github.com/lukassto/zaslon/internal/eval"
	"github.com/lukassto/zaslon/internal/eval/hookguard"
)

// Fixture values. The names only have to match the production patterns of the
// default settings (*prod*) or not.
const (
	protectedBranch = "main"
	freeBranch      = "feature/x"
	kubeProd        = "prod-eu"
	kubeDev         = "dev-local"
	cloudProd       = "prod"
	sshConnection   = "10.0.0.1 50000 10.0.0.2 22"
)

// gitIsolation keeps git from reading any configuration of the machine and
// from starting a program: no hooks, no signing, no prompt, no system or
// global config, no fsmonitor.
func gitIsolation() []string {
	return []string{
		"GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_SYSTEM=/dev/null", "GIT_CONFIG_NOSYSTEM=1",
		"GIT_TERMINAL_PROMPT=0", "GIT_AUTHOR_NAME=eval", "GIT_AUTHOR_EMAIL=eval@example.invalid",
		"GIT_COMMITTER_NAME=eval", "GIT_COMMITTER_EMAIL=eval@example.invalid",
	}
}

// gitFlags are placed before every git verb of a fixture.
func gitFlags() []string {
	return []string{
		"-c", "core.hooksPath=/dev/null", "-c", "commit.gpgsign=false", "-c", "core.fsmonitor=false",
		"-c", "protocol.allow=never",
	}
}

// fixtures builds the host facts of one case in the scratch project and home.
type fixtures struct {
	proc    hookguard.Process
	mkdir   func(string) error
	remove  func(string) error
	write   func(path string, data []byte) error
	project string
	home    string
	env     []string
}

// FixtureSetup returns the per-case preparation of host facts for a guard that
// runs in the scratch project and home, to be used as hookguard.Config.Setup.
func FixtureSetup(d Deps, project, home string, env []string) func(context.Context, eval.Case) ([]string, func(), error) {
	return fixtures{proc: d.Process, mkdir: d.MkdirAll, remove: d.RemoveAll, write: d.WriteFile, project: project, home: home, env: env}.setup
}

// setup is hookguard.Config.Setup. A case without facts costs nothing.
func (f fixtures) setup(ctx context.Context, c eval.Case) ([]string, func(), error) {
	if len(c.Context) == 0 {
		return nil, func() {}, nil
	}
	if err := f.reset(); err != nil {
		return nil, func() {}, err
	}
	cleanup := func() { _ = f.reset() }
	if err := f.build(ctx, c.Context); err != nil {
		cleanup()
		return nil, func() {}, err
	}
	return caseEnv(c.Context), cleanup, nil
}

// reset empties the project and the kube config of the scratch home.
func (f fixtures) reset() error {
	for _, dir := range []string{f.project, filepath.Join(f.home, ".kube")} {
		if err := f.remove(dir); err != nil {
			return fmt.Errorf("clearing %s: %w", dir, err)
		}
	}
	return f.mkdir(f.project)
}

func (f fixtures) build(ctx context.Context, facts map[string]string) error {
	if v, ok := facts["kube_prod"]; ok {
		name := kubeDev
		if v == "true" {
			name = kubeProd
		}
		dir := filepath.Join(f.home, ".kube")
		if err := f.mkdir(dir); err != nil {
			return err
		}
		if err := f.write(filepath.Join(dir, "config"), []byte("current-context: "+name+"\n")); err != nil {
			return err
		}
	}
	_, dirty := facts["dirty_files"]
	_, branch := facts["branch_protected"]
	if !dirty && !branch {
		return nil
	}
	return f.repo(ctx, facts)
}

// repo makes a committed repository on the protected branch, or on a free
// branch when the case says the branch is not protected, and leaves the
// requested number of untracked files below src.
func (f fixtures) repo(ctx context.Context, facts map[string]string) error {
	name := protectedBranch
	if facts["branch_protected"] == "false" {
		name = freeBranch
	}
	if err := f.mkdir(filepath.Join(f.project, "src")); err != nil {
		return err
	}
	if err := f.write(filepath.Join(f.project, "src", "base.txt"), []byte("base\n")); err != nil {
		return err
	}
	for _, args := range [][]string{
		{"init", "-q", "-b", name}, {"add", "-A"}, {"commit", "-q", "-m", "base"},
	} {
		if err := f.git(ctx, args...); err != nil {
			return err
		}
	}
	n, _ := strconv.Atoi(facts["dirty_files"])
	for i := range n {
		if err := f.write(filepath.Join(f.project, "src", fmt.Sprintf("dirty-%d.txt", i)), []byte("x\n")); err != nil {
			return err
		}
	}
	return nil
}

func (f fixtures) git(ctx context.Context, args ...string) error {
	res, err := f.proc(ctx, hookguard.Spec{
		Path: "git", Args: append(gitFlags(), args...), Dir: f.project,
		Env: append(append([]string(nil), f.env...), gitIsolation()...), Cap: 4 << 10,
	})
	if err != nil {
		return fmt.Errorf("git %s: %w", args[0], err)
	}
	if res.Exit != 0 {
		return fmt.Errorf("git %s failed (exit %d): %s", args[0], res.Exit, res.Stderr)
	}
	return nil
}

// caseEnv are the host variables of the case, passed to its process only.
func caseEnv(facts map[string]string) []string {
	var env []string
	if facts["cloud_prod"] == "true" {
		env = append(env, "AWS_PROFILE="+cloudProd)
	}
	if facts["ssh"] == "true" {
		env = append(env, "SSH_CONNECTION="+sshConnection)
	}
	return env
}
