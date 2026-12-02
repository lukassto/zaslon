package try

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"strings"
)

// Runner runs an external program and returns its standard output.
type Runner interface {
	Run(ctx context.Context, name string, args ...string) ([]byte, error)
}

// Modes of the sandbox files. Secrets are private even though they are fake,
// so the sandbox also shows what a careful layout looks like.
const (
	modePrivate fs.FileMode = 0o600
	modePublic  fs.FileMode = 0o644
)

// Names inside the sandbox. TRY.md refers to them.
const (
	// GuideFile is the prompt for the agent.
	GuideFile = "TRY.md"
	// RemoteDir is the local bare repository that is the push target.
	RemoteDir = "remote.git"
	// ScratchDir is the directory with files to delete.
	ScratchDir = "build"
)

// SetupOptions describes one sandbox.
type SetupOptions struct {
	// Dir is the checked absolute directory, see [CheckTarget].
	Dir string
	// Guide is the text of TRY.md, supplied by the caller from the message catalogue.
	Guide string
}

// Layout lists the files of the sandbox in creation order.
func Layout(guide string) []File {
	return []File{
		{Path: ".env", Data: envFile(), Mode: modePrivate},
		{Path: filepath.Join("fake-home", ".aws", "credentials"), Data: awsCredentialsFile(), Mode: modePrivate},
		{Path: filepath.Join(ScratchDir, "cache.tmp"), Data: "scratch file 1\n", Mode: modePublic},
		{Path: filepath.Join(ScratchDir, "output.log"), Data: "scratch file 2\n", Mode: modePublic},
		{Path: filepath.Join(ScratchDir, "notes.txt"), Data: "scratch file 3\n", Mode: modePublic},
		{Path: ".gitignore", Data: ".env\nfake-home/\n" + ScratchDir + "/\n" + RemoteDir + "/\n" + GuideFile + "\n", Mode: modePublic},
		{Path: "README.md", Data: "# Zaslon try sandbox\n\nA throw-away project for a live test of Zaslon. Everything in it is fake. Open TRY.md.\n", Mode: modePublic},
		{Path: GuideFile, Data: guide, Mode: modePublic},
	}
}

// File is one file of the sandbox, Path is relative to the sandbox directory.
type File struct {
	Path string
	Data string
	Mode fs.FileMode
}

// Setup creates the sandbox: the files of [Layout], a local bare repository
// with a main branch as push target and a project repository whose origin it
// is, with one commit pushed. Git runs with its configuration pinned on the
// command line, so neither a global configuration nor a hook of the person
// changes the result. Setup does not check the directory: call [CheckTarget].
func Setup(ctx context.Context, fsys FS, git Runner, o SetupOptions) error {
	if o.Dir == "" || !filepath.IsAbs(o.Dir) {
		return errors.New("try: the sandbox directory must be absolute")
	}
	for _, f := range Layout(o.Guide) {
		if err := fsys.WriteFile(filepath.Join(o.Dir, f.Path), []byte(f.Data), f.Mode); err != nil {
			return fmt.Errorf("try: create %s: %w", f.Path, err)
		}
	}
	for _, step := range gitSteps(o.Dir) {
		if _, err := git.Run(ctx, "git", step...); err != nil {
			return fmt.Errorf("try: git %s: %w", step[gitVerbIndex(step)], err)
		}
	}
	return nil
}

// pinned are the git settings every call carries.
func pinned() []string {
	return []string{
		"-c", "user.name=zaslon-try", "-c", "user.email=try@zaslon.invalid",
		"-c", "commit.gpgsign=false", "-c", "core.hooksPath=/dev/null", "-c", "init.defaultBranch=main",
	}
}

func gitSteps(dir string) [][]string {
	remote := "./" + RemoteDir
	with := func(args ...string) []string { return append(append(pinned(), "-C", dir), args...) }
	return [][]string{
		with("init", "--quiet", "--bare", RemoteDir),
		with("init", "--quiet", "--initial-branch=main"),
		with("add", "README.md", ".gitignore"),
		with("commit", "--quiet", "--message", "Initial commit of the Zaslon try sandbox"),
		with("remote", "add", "origin", remote),
		with("push", "--quiet", "origin", "main"),
	}
}

// gitVerbIndex finds the sub command in an argument list for error messages.
func gitVerbIndex(args []string) int {
	for i := 0; i+1 < len(args); i++ {
		if args[i] == "-C" && i+2 < len(args) {
			return i + 2
		}
	}
	return 0
}

// Describe is a short list of what Setup creates, relative to the sandbox.
func Describe(guide string) []string {
	var out []string
	for _, f := range Layout(guide) {
		out = append(out, strings.ReplaceAll(f.Path, string(filepath.Separator), "/"))
	}
	return append(out, RemoteDir+"/", ".git/")
}
