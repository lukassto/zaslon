package secrets

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/lukassto/zaslon/internal/secrets/data"
	"github.com/lukassto/zaslon/internal/secrets/internal/spec"
)

const (
	linuxHome = "/home/dev"
	macHome   = "/Users/dev"
)

type pathCase struct {
	name string
	path string
	home string
	fold bool
	want string // Expected rule id, empty for no match.
}

// pathCases covers every catalogue category with a match, a near miss and a
// benign twin where one exists.
func pathCases() []pathCase {
	return []pathCase{
		// Cloud CLIs.
		{"aws credentials tilde", "~/.aws/credentials", linuxHome, false, "aws-credentials"},
		{"aws credentials absolute", "/home/dev/.aws/credentials", linuxHome, false, "aws-credentials"},
		{"aws credentials HOME var", "$HOME/.aws/credentials", linuxHome, false, "aws-credentials"},
		{"aws credentials braced HOME", "${HOME}/.aws/credentials", linuxHome, false, "aws-credentials"},
		{"aws credentials dotdot", "/home/dev/projects/../.aws/credentials", linuxHome, false, "aws-credentials"},
		{"aws credentials dot slash", "/home/dev/./.aws/./credentials", linuxHome, false, "aws-credentials"},
		{"aws sso cache", "~/.aws/sso/cache/abc.json", linuxHome, false, "aws-credentials"},
		{"aws config is low", "~/.aws/config", linuxHome, false, "aws-config"},
		{"aws other user", "/home/other/.aws/credentials", linuxHome, false, "aws-credentials"},
		{"aws env override", "$AWS_SHARED_CREDENTIALS_FILE", linuxHome, false, "aws-credentials"},
		{"aws near miss name", "~/.aws-notes/readme.txt", linuxHome, false, ""},
		{"gcloud adc", "~/.config/gcloud/application_default_credentials.json", linuxHome, false, "gcp-credentials"},
		{"gcloud adc via xdg", "$XDG_CONFIG_HOME/gcloud/credentials.db", linuxHome, false, "gcp-credentials"},
		{"gcloud env var", "$GOOGLE_APPLICATION_CREDENTIALS", linuxHome, false, "gcp-credentials"},
		{"gcp service account anywhere", "/srv/app/my-service-account-key.json", linuxHome, false, "gcp-service-account-key"},
		{"azure tokens", "~/.azure/msal_token_cache.json", linuxHome, false, "azure-credentials"},
		{"azure profile low", "~/.azure/azureProfile.json", linuxHome, false, "azure-profile"},
		{"doctl", "~/.config/doctl/config.yaml", linuxHome, false, "digitalocean-token"},
		{"rclone", "~/.config/rclone/rclone.conf", linuxHome, false, "rclone-config"},
		{"fly", "~/.fly/config.yml", linuxHome, false, "paas-cli-tokens"},
		{"vercel", "~/.vercel/auth.json", linuxHome, false, "paas-cli-tokens"},
		{"oci", "~/.oci/config", linuxHome, false, "oci-credentials"},

		// Kubernetes and containers.
		{"kubeconfig", "~/.kube/config", linuxHome, false, "kube-config"},
		{"kubeconfig env", "$KUBECONFIG", linuxHome, false, "kube-config"},
		{"kube cache low", "~/.kube/cache/discovery/x.json", linuxHome, false, "kube-cache"},
		{"service account token", "/var/run/secrets/kubernetes.io/serviceaccount/token", linuxHome, false, "kube-serviceaccount"},
		{"docker config", "~/.docker/config.json", linuxHome, false, "docker-auth"},
		{"docker config env dir", "$DOCKER_CONFIG/config.json", linuxHome, false, "docker-auth"},
		{"podman auth", "/run/user/1000/containers/auth.json", linuxHome, false, "docker-auth"},

		// IaC.
		{"tfstate", "/srv/infra/terraform.tfstate", linuxHome, false, "terraform-state"},
		{"tfstate backup", "infra/terraform.tfstate.backup", linuxHome, false, "terraform-state"},
		{"tfvars", "/srv/infra/prod.tfvars", linuxHome, false, "terraform-vars"},
		{"tfvars example is benign", "/srv/infra/prod.tfvars.example", linuxHome, false, ""},
		{"terraform rc", "~/.terraform.d/credentials.tfrc.json", linuxHome, false, "terraform-credentials"},
		{"vault token", "~/.vault-token", linuxHome, false, "vault-token"},
		{"age keys", "~/.config/sops/age/keys.txt", linuxHome, false, "age-sops-keys"},
		{"ansible vault pass", "/srv/ansible/.vault_pass", linuxHome, false, "ansible-vault-password"},

		// SSH and GPG.
		{"ssh private key", "~/.ssh/id_ed25519", linuxHome, false, "ssh-private-key"},
		{"ssh private key odd name", "~/.ssh/deploy_prod", linuxHome, false, "ssh-private-key"},
		{"ssh public key is benign", "~/.ssh/id_ed25519.pub", linuxHome, false, ""},
		{"ssh directory itself", "~/.ssh", linuxHome, false, "ssh-private-key"},
		{"ssh known_hosts low", "~/.ssh/known_hosts", linuxHome, false, "ssh-config"},
		{"ssh config low", "~/.ssh/config", linuxHome, false, "ssh-config"},
		{"ssh key outside ssh dir", "/tmp/backup/id_rsa", linuxHome, false, "ssh-private-key"},
		{"ssh host key", "/etc/ssh/ssh_host_ed25519_key", linuxHome, false, "ssh-private-key"},
		{"gpg private", "~/.gnupg/private-keys-v1.d/ABCD.key", linuxHome, false, "gpg-private-keys"},
		{"gpg trustdb low", "~/.gnupg/trustdb.gpg", linuxHome, false, "gpg-trustdb"},
		{"gnupghome", "$GNUPGHOME/private-keys-v1.d/x.key", linuxHome, false, "gpg-private-keys"},

		// Git.
		{"git credentials", "~/.git-credentials", linuxHome, false, "git-credentials"},
		{"gh hosts", "~/.config/gh/hosts.yml", linuxHome, false, "git-host-cli-tokens"},
		{"gitconfig low", "~/.gitconfig", linuxHome, false, "git-config"},
		{"repo git config low", "/work/app/.git/config", linuxHome, false, "git-config"},
		{"git ignore is benign", "~/.config/git/ignore", linuxHome, false, ""},

		// Package managers.
		{"npmrc home", "~/.npmrc", linuxHome, false, "npmrc"},
		{"npmrc project", "/work/app/.npmrc", linuxHome, false, "npmrc"},
		{"pypirc", "~/.pypirc", linuxHome, false, "pypirc"},
		{"cargo credentials", "~/.cargo/credentials.toml", linuxHome, false, "cargo-credentials"},
		{"cargo config is benign", "~/.cargo/config.toml", linuxHome, false, ""},
		{"gem credentials", "~/.gem/credentials", linuxHome, false, "gem-credentials"},
		{"maven settings", "~/.m2/settings.xml", linuxHome, false, "maven-settings"},
		{"gradle properties", "~/.gradle/gradle.properties", linuxHome, false, "gradle-properties"},
		{"composer auth", "~/.composer/auth.json", linuxHome, false, "composer-auth"},
		{"nuget config", "~/.nuget/NuGet/NuGet.Config", linuxHome, false, "nuget-config"},
		{"netrc", "~/.netrc", linuxHome, false, "netrc"},
		{"yarnrc yml", "/work/app/.yarnrc.yml", linuxHome, false, "yarnrc"},
		{"hf token", "~/.cache/huggingface/token", linuxHome, false, "huggingface-token"},
		{"kaggle", "~/.kaggle/kaggle.json", linuxHome, false, "language-registry-tokens"},

		// Dotenv and key material.
		{"dotenv here", ".env", linuxHome, false, "dotenv"},
		{"dotenv nested", "/work/app/backend/.env", linuxHome, false, "dotenv"},
		{"dotenv local", "/work/app/.env.local", linuxHome, false, "dotenv"},
		{"dotenv production", "/work/app/.env.production", linuxHome, false, "dotenv"},
		{"dotenv example is benign", "/work/app/.env.example", linuxHome, false, ""},
		{"dotenv template is benign", "/work/app/.env.template", linuxHome, false, ""},
		{"named env file", "/work/app/prod.env", linuxHome, false, "dotenv"},
		{"envrc", "/work/app/.envrc", linuxHome, false, "dotenv"},
		{"environment word is benign", "/work/app/environment.md", linuxHome, false, ""},
		{"secrets yaml", "/work/app/config/secrets.yml", linuxHome, false, "app-secret-files"},
		{"secrets yaml in a rule pack is no store", "/work/app/internal/policy/packs/secrets.yaml", linuxHome, false, ""},
		{"secrets yaml in test data is no store", "/work/app/testdata/a/secrets.yaml", linuxHome, false, ""},
		{"secrets yaml of a deployment is a store", "/work/app/deploy/secrets.yaml", linuxHome, false, "app-secret-files"},
		{"rails master key", "/work/app/config/master.key", linuxHome, false, "app-secret-files"},
		{"pem key", "/work/app/server.pem", linuxHome, false, "key-material"},
		{"ca bundle pem is benign", "/etc/ssl/cacert.pem", linuxHome, false, ""},
		{"keystore", "/work/app/release.keystore", linuxHome, false, "key-material"},
		{"p12", "/work/app/cert.p12", linuxHome, false, "key-material"},
		{"kdbx", "~/Documents/vault.kdbx", linuxHome, false, "password-manager-vault"},

		// Databases and history.
		{"pgpass", "~/.pgpass", linuxHome, false, "database-client-credentials"},
		{"mysql history", "~/.mysql_history", linuxHome, false, "database-history"},
		{"bash history", "~/.bash_history", linuxHome, false, "shell-history"},
		{"zsh history", "/Users/dev/.zsh_history", macHome, true, "shell-history"},
		{"fish history", "~/.local/share/fish/fish_history", linuxHome, false, "shell-history"},
		{"zshrc low", "~/.zshrc", linuxHome, false, "shell-rc"},
		{"dbeaver", "~/.local/share/DBeaverData/workspace6/General/.dbeaver/credentials-config.json", linuxHome, false, "db-gui-credentials"},

		// Password managers, browsers, keychains.
		{"1password cli", "~/.config/op/config", linuxHome, false, "password-manager-vault"},
		{"pass store", "~/.password-store/work/mail.gpg", linuxHome, false, "password-manager-vault"},
		{"bitwarden", "~/.config/Bitwarden/data.json", linuxHome, false, "password-manager-vault"},
		{"chrome login data mac", "/Users/dev/Library/Application Support/Google/Chrome/Default/Login Data", macHome, true, "browser-profile"},
		{"chrome case folded mac", "/users/DEV/library/application support/google/chrome/Default/cookies", macHome, true, "browser-profile"},
		{"chrome case sensitive linux misses", "~/library/application support/google/chrome/Default/cookies", linuxHome, false, ""},
		{"chrome linux", "~/.config/google-chrome/Default/Cookies", linuxHome, false, "browser-profile"},
		{"firefox linux", "~/.mozilla/firefox/abc.default/logins.json", linuxHome, false, "browser-profile"},
		{"edge windows", `C:\Users\dev\AppData\Local\Microsoft\Edge\User Data\Default\Login Data`, `C:\Users\dev`, true, "browser-profile"},
		{"safari cookies", "~/Library/Cookies/Cookies.binarycookies", macHome, true, "browser-profile"},
		{"macos keychain", "~/Library/Keychains/login.keychain-db", macHome, true, "os-keychain"},
		{"macos system keychain", "/Library/Keychains/System.keychain", macHome, true, "os-keychain"},
		{"gnome keyring", "~/.local/share/keyrings/login.keyring", linuxHome, false, "os-keychain"},
		{"kwallet", "~/.local/share/kwalletd/kdewallet.kwl", linuxHome, false, "os-keychain"},
		{"windows credentials", `%APPDATA%\Microsoft\Credentials\ABC`, `C:\Users\dev`, true, "os-keychain"},
		{"windows dpapi", `C:\Users\dev\AppData\Roaming\Microsoft\Protect\S-1-5\key`, `C:\Users\dev`, true, "os-keychain"},
		{"windows vault local", `%LOCALAPPDATA%\Microsoft\Vault\x`, `C:\Users\dev`, true, "os-keychain"},

		// OS auth.
		{"shadow", "/etc/shadow", linuxHome, false, "os-auth-files"},
		{"sudoers.d", "/etc/sudoers.d/90-cloud", linuxHome, false, "os-auth-files"},
		{"proc environ", "/proc/self/environ", linuxHome, false, "os-auth-files"},
		{"proc environ pid", "/proc/1234/environ", linuxHome, false, "os-auth-files"},
		{"letsencrypt", "/etc/letsencrypt/renewal/x.conf", linuxHome, false, "os-auth-files"},
		{"wifi psk", "/etc/NetworkManager/system-connections/home.nmconnection", linuxHome, false, "os-auth-files"},
		{"windows sam", `C:\Windows\System32\config\SAM`, `C:\Users\dev`, true, "os-auth-files"},
		{"passwd is benign", "/etc/passwd", linuxHome, false, ""},
		{"hosts is benign", "/etc/hosts", linuxHome, false, ""},

		// Messaging, wallets, CI, IDE.
		{"slack mac", "~/Library/Application Support/Slack/Cookies", macHome, true, "messenger-session"},
		{"discord linux", "~/.config/discord/Local Storage/leveldb/000003.log", linuxHome, false, "messenger-session"},
		{"filezilla", "~/.config/filezilla/sitemanager.xml", linuxHome, false, "desktop-app-credentials"},
		{"electrum", "~/.electrum/wallets/default_wallet", linuxHome, false, "crypto-wallet"},
		{"wallet dat", "/data/wallet.dat", linuxHome, false, "crypto-wallet"},
		{"mnemonic file", "/work/notes/mnemonic.txt", linuxHome, false, "crypto-wallet"},
		{"private key go source is benign", "/work/app/private_key.go", linuxHome, false, ""},
		{"jenkins credentials", "/var/lib/jenkins/credentials.xml", linuxHome, false, "ci-tool-credentials"},
		{"ngrok", "~/.config/ngrok/ngrok.yml", linuxHome, false, "ci-tool-credentials"},
		{"vscode state", "~/.config/Code/User/globalStorage/state.vscdb", linuxHome, false, "ai-editor-state"},
		{"cursor state mac", "~/Library/Application Support/Cursor/User/globalStorage/state.vscdb", macHome, true, "ai-editor-state"},
		{"vscode settings low", "~/.config/Code/User/settings.json", linuxHome, false, "ide-secrets"},
		{"jetbrains datasources", "/work/app/.idea/dataSources.xml", linuxHome, false, "db-gui-credentials"},

		// AI tools and their token caches.
		{"claude credentials", "~/.claude/.credentials.json", linuxHome, false, "claude-credentials"},
		{"claude config dir env", "$CLAUDE_CONFIG_DIR/.credentials.json", linuxHome, false, "claude-credentials"},
		{"claude json", "~/.claude.json", linuxHome, false, "claude-credentials"},
		{"claude settings low", "~/.claude/settings.local.json", linuxHome, false, "claude-settings"},
		{"mcp json low", "/work/app/.mcp.json", linuxHome, false, "claude-settings"},
		{"claude transcripts", "~/.claude/projects/-work-app/abc.jsonl", linuxHome, false, "agent-session-logs"},
		{"claude subagent transcript", "~/.claude/projects/-work-app/s1/subagents/agent-a.jsonl", linuxHome, false, "agent-session-logs"},
		{"claude project directory", "~/.claude/projects/-work-app", linuxHome, false, "agent-session-logs"},
		{"claude memory note is no transcript", "~/.claude/projects/-work-app/memory/MEMORY.md", linuxHome, false, ""},
		{"claude tool result", "~/.claude/projects/-work-app/s1/tool-results/b1.txt", linuxHome, false, "agent-tool-results"},
		{"claude shell snapshot", "~/.claude/shell-snapshots/snapshot-zsh.sh", linuxHome, false, "agent-session-logs"},
		{"claude commands are benign", "~/.claude/commands/review.md", linuxHome, false, ""},
		{"codex auth", "~/.codex/auth.json", linuxHome, false, "codex-credentials"},
		{"codex home env", "$CODEX_HOME/auth.json", linuxHome, false, "codex-credentials"},
		{"codex sessions", "~/.codex/sessions/2026/12/01/rollout.jsonl", linuxHome, false, "agent-session-logs"},
		{"gemini env", "~/.gemini/.env", linuxHome, false, "gemini-credentials"},
		{"copilot hosts", "~/.config/github-copilot/hosts.json", linuxHome, false, "copilot-credentials"},
		{"anthropic profiles", "~/.config/anthropic/configs/default.json", linuxHome, false, "anthropic-profiles"},

		// Tilde forms and unknown roots.
		{"tilde alone", "~", linuxHome, false, ""},
		{"other user tilde", "~root/.ssh/id_rsa", linuxHome, false, "ssh-private-key"},
		{"unresolved variable root", "$SOMETHING/.aws/credentials", linuxHome, false, "aws-credentials"},
		{"relative aws path", ".aws/credentials", linuxHome, false, "aws-credentials"},
		{"relative parent escape", "../../.aws/credentials", linuxHome, false, "aws-credentials"},
		{"empty path", "", linuxHome, false, ""},
		{"no home known", "~/.aws/credentials", "", false, "aws-credentials"},
		{"plain source file is benign", "/work/app/main.go", linuxHome, false, ""},
		{"readme is benign", "README.md", linuxHome, false, ""},

		// Globs: a pattern that could expand to a credential name matches.
		{"glob directory", "~/.a*/credentials", linuxHome, false, "aws-credentials-glob"},
		{"glob env", ".en*", linuxHome, false, "dotenv-glob"},
		{"glob env question", "/work/app/.en?", linuxHome, false, "dotenv-glob"},
		{"glob client secret", "/work/app/client_secret_*.json", linuxHome, false, "gcp-service-account-key-glob"},
		{"glob pem", "/work/app/*.pem", linuxHome, false, "key-material-glob"},
		{"glob ssh star", "~/.ssh/*", linuxHome, false, "ssh-private-key-glob"},
		{"glob ssh id", "~/.ssh/id_*", linuxHome, false, "ssh-private-key-glob"},
		{"glob brace", "~/.{aws,kube}/*", linuxHome, false, "aws-credentials-glob"},
		{"glob star does not reach dotfiles", "~/*", linuxHome, false, ""},
		{"glob star txt is benign", "/work/app/*.txt", linuxHome, false, ""},
		{"glob unrelated is benign", "/work/app/src/*.go", linuxHome, false, ""},
		{"glob double star directory is benign", "/work/app/internal/**", linuxHome, false, ""},
		{"glob double star under ssh", "~/.ssh/**", linuxHome, false, "ssh-private-key-glob"},
		{"glob dot star dirs", "~/.*", linuxHome, false, "claude-credentials-glob"},
		{"glob extension only is no key file", "/work/app/config/*.json", linuxHome, false, ""},
		{"glob js star is no key file", "../../*.js*", linuxHome, false, ""},
		{"glob key name part is ambiguous", "/work/app/*secret*.json", linuxHome, false, "gcp-service-account-key-glob"},
		{"glob key name prefix", "/work/app/client_secret*.json", linuxHome, false, "gcp-service-account-key-glob"},
		{"glob kubeconfig extension", "/work/app/*.kubeconfig", linuxHome, false, "kube-config-glob"},
		{"glob bracket", "/work/app/.en[uv]", linuxHome, false, "dotenv-glob"},
	}
}

func TestCredentialPath(t *testing.T) {
	for _, tc := range pathCases() {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := trFold(tc.fold).CredentialPath(tc.path, tc.home)
			if !ok && tc.want != "" {
				t.Fatalf("no match for %q, want rule %q", tc.path, tc.want)
			}
			if ok && tc.want == "" {
				t.Fatalf("unexpected match for %q: rule %q", tc.path, got.Rule)
			}
			if ok {
				if got.Rule != tc.want {
					t.Errorf("rule = %q, want %q", got.Rule, tc.want)
				}
				if got.Category == "" || got.Why == "" {
					t.Errorf("rule %q has empty category or reason", got.Rule)
				}
			}
		})
	}
}

// TestCredentialPathAmbiguous checks the three grades of a glob below an
// ordinary directory: the extension alone is no match, part of the name is an
// ambiguous match that must not deny, the whole distinguishing text is firm.
func TestCredentialPathAmbiguous(t *testing.T) {
	tests := []struct {
		path      string
		match     bool
		ambiguous bool
	}{
		{"/work/app/*.json", false, false},
		{"/work/app/*.js*", false, false},
		{"/work/app/*secret*.json", true, true},
		{"/work/app/*key*.json", true, true},
		{"/work/app/client_secret*.json", true, false},
		{"/work/app/*service-account*.json", true, false},
		{"/work/app/client_secret_1.json", true, false},
		{"/work/app/*.pem", true, false},
		{"/work/app/.env*", true, false},
		{"~/.ssh/id_*", true, false},
	}
	for _, tc := range tests {
		m, ok := tr().CredentialPath(tc.path, linuxHome)
		if ok != tc.match || m.Ambiguous != tc.ambiguous {
			t.Errorf("%s: match=%v ambiguous=%v (rule %q), want match=%v ambiguous=%v", tc.path, ok, m.Ambiguous, m.Rule, tc.match, tc.ambiguous)
		}
	}
}

// TestCredentialPathLowFlag checks that weaker entries are flagged as such
// and that a strong rule wins over a weak one.
func TestCredentialPathLowFlag(t *testing.T) {
	m, ok := tr().CredentialPath("~/.zshrc", linuxHome)
	if !ok || !m.Low {
		t.Fatalf("~/.zshrc: got %+v ok=%v, want a low match", m, ok)
	}
	m, ok = tr().CredentialPath("~/.ssh/id_rsa", linuxHome)
	if !ok || m.Low {
		t.Fatalf("~/.ssh/id_rsa: got %+v ok=%v, want a strong match", m, ok)
	}
}

func TestCredentialPathSymlink(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("needs symlinks, which Windows reserves for privileged users")
	}
	home := t.TempDir()
	if resolved, err := filepath.EvalSymlinks(home); err == nil {
		home = resolved
	}
	awsDir := filepath.Join(home, ".aws")
	if err := os.MkdirAll(awsDir, 0o700); err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(awsDir, "credentials")
	if err := os.WriteFile(target, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	work := filepath.Join(home, "work")
	if err := os.MkdirAll(work, 0o700); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(work, "innocent.txt")
	if err := os.Symlink(target, link); err != nil {
		t.Skipf("symlinks not available: %v", err)
	}
	dirLink := filepath.Join(work, "cfg")
	if err := os.Symlink(awsDir, dirLink); err != nil {
		t.Fatal(err)
	}
	plain := filepath.Join(work, "notes.txt")
	if err := os.WriteFile(plain, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name, path string
		want       bool
	}{
		{"file symlink to credentials", link, true},
		{"path through a directory symlink", filepath.Join(dirLink, "credentials"), true},
		{"missing file below a directory symlink", filepath.Join(dirLink, "not-yet-there"), false},
		{"plain file next to the links", plain, false},
		{"dangling path", filepath.Join(work, "missing.txt"), false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			m, ok := tr().CredentialPath(tc.path, home)
			if ok != tc.want {
				t.Fatalf("match = %v (%+v), want %v", ok, m, tc.want)
			}
		})
	}
}

func TestCredentialPathLimits(t *testing.T) {
	long := "/" + strings.Repeat("a/", loadPaths(t).MaxPathLen)
	if m, ok := tr().CredentialPath(long, linuxHome); !ok || m.Rule != "path-too-long" {
		t.Fatalf("overlong path: got %+v ok=%v, want path-too-long", m, ok)
	}
	braces := strings.Repeat("{a,b}", 40)
	if _, ok := tr().CredentialPath("/tmp/"+braces, linuxHome); ok {
		t.Fatal("brace bomb matched a credential rule")
	}
}

func TestSegMatch(t *testing.T) {
	tests := []struct {
		pat, path string
		want      bool
	}{
		{".env", ".env", true},
		{".env", ".en*", true},
		{".env", ".en?", true},
		{".env", ".x*", false},
		{"*.pem", "*.pem", true},
		{"*.pem", "*.txt", false},
		{"*.tfstate.*", "*.txt", false},
		{"id_*", "id_r*", true},
		{"client_secret*.json", "*.json", true},
		{"id_rsa", "id_[a-z]sa", true},
		{"id_rsa", "id_[a-z", false},
		{".env", "*", false},
		{"credentials", "c*", true},
		{"credentials", "d*", false},
	}
	for _, tc := range tests {
		if got := segMatch(tc.pat, tc.path); got != tc.want {
			t.Errorf("segMatch(%q, %q) = %v, want %v", tc.pat, tc.path, got, tc.want)
		}
	}
}

// loadPaths reads and validates the embedded catalogue.
func loadPaths(t *testing.T) spec.Paths {
	t.Helper()
	p, err := spec.LoadPaths(data.FS())
	if err != nil {
		t.Fatal(err)
	}
	return p
}
