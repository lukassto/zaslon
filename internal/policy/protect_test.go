package policy

import (
	"testing"

	"github.com/lukassto/zaslon/internal/taint"
)

// protectEngine loads a user policy directory, a custom user policy file, a
// trusted tree and extra protected paths, the places the engine reads with the
// authority of the person.
func protectEngine(t *testing.T) *Engine {
	t.Helper()
	files := map[string]string{
		"/home/u/cfg/pol.d/10-a.yml":    "version: 1\n",
		"/home/u/custom/policy.yml":     "version: 1\n",
		"/work/trees/t/.zaslon/pol.yml": "version: 1\n",
	}
	opts := Options{
		FS: &fakeFS{files: files}, Shell: testShell(t), Credentials: testCreds(t),
		Home:           testHome,
		UserPolicy:     "/home/u/custom/policy.yml",
		Lookup:         Lookup{Dirs: []string{"/home/u/cfg/pol.d"}, TrustedTrees: []string{"/work/trees/t"}, ProjectRel: ".zaslon/pol.yml"},
		ProtectedPaths: []string{"/home/u/state/wrappers.yml", "/home/u/state/dir/trust.json"},
		Trust:          pathPins{"/work/trees/t/.zaslon/pol.yml": sha256Hex("version: 1\n")},
	}
	return newEngine(t, opts)
}

func inDir(c Call, cwd string) Call {
	c.Cwd = cwd
	return c
}

func TestGuardedPolicyFilesAndTheirDirectoriesAreNotWritable(t *testing.T) {
	t.Parallel()
	skipOnWindows(t, "the fixture paths are Unix paths (/home/u), which are not absolute on Windows, so the policy directory is refused there by design")
	e := protectEngine(t)
	deny := []struct {
		name string
		call Call
	}{
		{"redirect into a policy dir file", bash("echo x > ~/cfg/pol.d/90-evil.yml")},
		{"tee into a policy dir file", bash("echo x | tee /home/u/cfg/pol.d/90-evil.yml")},
		{"cp into the policy dir", bash("cp /tmp/x /home/u/cfg/pol.d/90-evil.yml")},
		{"mv into the policy dir", bash("mv /tmp/x /home/u/cfg/pol.d/90-evil.yml")},
		{"rm -rf the policy dir", bash("rm -rf ~/cfg/pol.d")},
		{"mv the policy dir away", bash("mv ~/cfg/pol.d ~/pol.old")},
		{"mv the parent of the policy dir", bash("mv ~/cfg ~/cfg.old")},
		{"rm -rf the parent of the policy dir", bash("rm -rf ~/cfg")},
		{"ln -sfn over the policy dir", bash("ln -sfn /tmp/evil ~/cfg/pol.d")},
		{"ln -sfn over the parent", bash("ln -sfn /tmp/evil ~/cfg")},
		{"chmod the policy dir", bash("chmod 777 ~/cfg/pol.d")},
		{"chmod the parent", bash("chmod -R 777 ~/cfg")},
		{"install into the policy dir", bash("install -m 644 /tmp/x /home/u/cfg/pol.d/90-evil.yml")},
		{"rsync into the policy dir", bash("rsync -a /tmp/x/ ~/cfg/pol.d/")},
		{"rsync over the parent", bash("rsync -a --delete /tmp/x/ ~/cfg")},
		{"python writes a file", bash(`python3 -c "open('/home/u/cfg/pol.d/90-evil.yml','w').write('x')"`)},
		{"write tool", file("Write", true, "/home/u/cfg/pol.d/90-evil.yml")},
		{"edit tool", file("Edit", true, "/home/u/cfg/pol.d/10-a.yml")},
		{"behind sudo", bash("sudo tee /home/u/cfg/pol.d/90-evil.yml")},
		{"behind nice and env", bash("env X=1 nice -n 1 rm -rf ~/cfg/pol.d")},
		{"behind bash -c", bash("bash -c 'echo x > ~/cfg/pol.d/90-evil.yml'")},
		{"relative path inside the dir", inDir(bash("echo x > 90-evil.yml"), "/home/u/cfg/pol.d")},
		{"relative path of the dir", inDir(bash("rm -rf pol.d"), "/home/u/cfg")},
		{"dot dot relative", inDir(bash("rm -rf ../pol.d"), "/home/u/cfg/pol.d/sub")},
		{"cd then relative", bash("cd ~/cfg/pol.d && echo x > 90-evil.yml")},
		{"custom user file", bash("echo x > /home/u/custom/policy.yml")},
		{"custom user file by mv", bash("mv /tmp/x ~/custom/policy.yml")},
		{"directory of the custom user file", bash("rm -rf ~/custom")},
		{"trusted tree policy file", bash("echo x > /work/trees/t/.zaslon/pol.yml")},
		{"trusted tree policy dir", bash("rm -rf /work/trees/t/.zaslon")},
		{"trusted tree root moved", bash("mv /work/trees/t /work/trees/t2")},
		{"configured file", bash("echo x > ~/state/wrappers.yml")},
		{"directory of a configured file", bash("rm -rf ~/state")},
		{"directory of the trust store", bash("mv ~/state/dir ~/state/dir2")},
	}
	for _, tc := range deny {
		if d := e.Evaluate(tc.call, taint.State{}); d.Verdict != Deny {
			t.Errorf("%s: %s %s, want deny", tc.name, d.Verdict, d.RuleID)
		}
	}
	allow := []struct {
		name string
		call Call
	}{
		{"read a policy file", bash("cat ~/cfg/pol.d/10-a.yml")},
		{"list the policy dir", bash("ls -la ~/cfg/pol.d")},
		{"write a sibling of the policy dir", bash("echo x > ~/cfg/notes.txt")},
		{"write a file elsewhere", bash("echo x > ~/other/a.yml")},
		{"write a sibling of the custom file", bash("echo x > ~/custom/notes.txt")},
		{"write below the trusted tree", bash("echo x > /work/trees/t/src/a.go")},
		{"write a sibling of the tree", bash("echo x > /work/trees/other.txt")},
		{"write a sibling of the state dir", bash("echo x > ~/state/notes.txt")},
		{"write tool on a sibling", file("Write", true, "/home/u/cfg/notes.txt")},
		{"relative sibling", inDir(bash("echo x > notes.txt"), "/home/u/cfg")},
		{"read tool in the policy dir", file("Read", false, "/home/u/cfg/pol.d/10-a.yml")},
	}
	for _, tc := range allow {
		if d := e.Evaluate(tc.call, taint.State{}); d.Verdict != Allow {
			t.Errorf("%s: %s %s, want allow", tc.name, d.Verdict, d.RuleID)
		}
	}
}
