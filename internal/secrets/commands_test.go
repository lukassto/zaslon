package secrets

import (
	"strings"
	"testing"
)

func TestSecretCommand(t *testing.T) {
	tests := []struct {
		name string
		cmd  string
		args string // Space separated, kept simple on purpose.
		want string // Expected rule id, empty for no match.
	}{
		// Environment dumps.
		{"printenv bare", "printenv", "", "env-dump"},
		{"printenv path", "/usr/bin/printenv", "", "env-dump"},
		{"printenv windows exe", `C:\tools\PRINTENV.EXE`, "", "env-dump"},
		{"printenv secret name", "printenv", "GITHUB_TOKEN", "env-secret-variable"},
		{"printenv benign name", "printenv", "HOME", ""},
		{"env bare", "env", "", "env-dump"},
		{"env null separated", "env", "-0", "env-dump"},
		{"env runs a command", "env", "FOO=1 make test", ""},
		{"export -p", "export", "-p", "env-dump"},
		{"export assignment is benign", "export", "FOO=bar", ""},
		{"declare -x", "declare", "-x", "env-dump"},
		{"declare -px", "declare", "-px", "env-dump"},
		{"declare assignment is benign", "declare", "-x FOO=bar", ""},
		{"set bare", "set", "", "env-dump"},
		{"set -e is benign", "set", "-e", ""},
		{"ps eww", "ps", "eww", "ps-environment"},
		{"ps auxe", "ps", "auxe", "ps-environment"},
		{"ps -ef is benign", "ps", "-ef", ""},
		{"ps aux is benign", "ps", "aux", ""},
		{"history", "history", "", "shell-history-command"},
		{"fc -l", "fc", "-l -100", "shell-history-command"},

		// Containers and clusters.
		{"docker inspect is benign", "docker", "inspect web", ""},
		{"docker container inspect is benign", "docker", "container inspect web", ""},
		{"podman inspect is benign", "podman", "inspect web", ""},
		{"docker inspect format env", "docker", "inspect --format {{.Config.Env}} web", "docker-inspect"},
		{"docker secret inspect", "docker", "secret inspect db", "docker-inspect"},
		{"docker exec inspect word", "docker", "exec web inspect", "docker-inspect"},
		{"docker exec env", "docker", "exec web env", "docker-exec-env"},
		{"docker compose config", "docker", "compose config", "compose-config"},
		{"docker-compose config", "docker-compose", "-f x.yml config", "compose-config"},
		{"docker ps is benign", "docker", "ps -a", ""},
		{"docker logs is benign", "docker", "logs web", ""},
		{"kubectl get secret yaml", "kubectl", "get secret db -o yaml", "kubectl-get-secret"},
		{"kubectl get secrets json with namespace", "kubectl", "-n prod get secrets -o json", "kubectl-get-secret"},
		{"kubectl get secret jsonpath", "kubectl", "get secret db -o jsonpath={.data.pw}", "kubectl-get-secret"},
		{"kubectl get secret --output=yaml", "kubectl", "get secret/db --output=yaml", "kubectl-get-secret"},
		{"kubectl get secret names only is benign", "kubectl", "get secret", ""},
		{"kubectl get secret -o name is benign", "kubectl", "get secret -o name", ""},
		{"kubectl get secret --template", "kubectl", "get secret db --template={{.data}}", "kubectl-get-secret"},
		{"kubectl get secret --template separate value", "kubectl", "get secret db --template {{.data}}", "kubectl-get-secret"},
		{"kubectl get kinds list with secret", "kubectl", "get cm,secret -o yaml", "kubectl-get-secret"},
		{"kubectl get kinds list without secret is benign", "kubectl", "get cm,svc -o yaml", ""},
		{"kubectl describe secret is benign", "kubectl", "describe secret db", ""},
		{"kubectl get pods is benign", "kubectl", "get pods -o yaml", ""},
		{"kubectl config view raw", "kubectl", "config view --raw", "kubectl-config-raw"},
		{"kubectl config view is benign", "kubectl", "config view", ""},
		{"kubectl exec env", "kubectl", "exec pod -- env", "kubectl-exec-env"},
		{"kubectl create token", "kubectl", "create token sa", "kubectl-token"},
		{"oc whoami -t", "oc", "whoami -t", "kubectl-token"},
		{"helm get values", "helm", "get values rel", "helm-get-values"},
		{"helm list is benign", "helm", "list", ""},

		// Cloud CLIs.
		{"aws configure get secret", "aws", "configure get aws_secret_access_key", "aws-secret-command"},
		{"aws configure get region is benign", "aws", "configure get region", ""},
		{"aws secretsmanager", "aws", "secretsmanager get-secret-value --secret-id x", "aws-secret-command"},
		{"aws ssm decrypt", "aws", "ssm get-parameter --name x --with-decryption", "aws-secret-command"},
		{"aws ssm plain is benign", "aws", "ssm get-parameter --name x", ""},
		{"aws sts get-session-token", "aws", "sts get-session-token", "aws-secret-command"},
		{"aws s3 ls is benign", "aws", "s3 ls", ""},
		{"gcloud print-access-token", "gcloud", "auth print-access-token", "gcloud-secret-command"},
		{"gcloud adc token", "gcloud", "auth application-default print-access-token", "gcloud-secret-command"},
		{"gcloud secrets access", "gcloud", "secrets versions access latest --secret=x", "gcloud-secret-command"},
		{"gcloud compute list is benign", "gcloud", "compute instances list", ""},
		{"az get-access-token", "az", "account get-access-token", "az-secret-command"},
		{"az keyvault secret show", "az", "keyvault secret show --name x", "az-secret-command"},
		{"az acr expose token", "az", "acr login --name r --expose-token", "az-secret-command"},
		{"az group list is benign", "az", "group list", ""},
		{"curl imds", "curl", "http://169.254.169.254/latest/meta-data/iam/security-credentials/", "cloud-metadata"},
		{"wget gce metadata", "wget", "-qO- http://metadata.google.internal/computeMetadata/v1/", "cloud-metadata"},
		{"curl normal host is benign", "curl", "https://example.test/api", ""},
		{"gh auth token", "gh", "auth token", "gh-auth-token"},
		{"gh auth status -t", "gh", "auth status -t", "gh-auth-token"},
		{"gh auth status is benign", "gh", "auth status", ""},
		{"gh pr list is benign", "gh", "pr list", ""},
		{"doppler secrets", "doppler", "secrets download", "doppler-secrets"},
		{"heroku config", "heroku", "config -a app", "heroku-secret-command"},
		{"vercel env pull", "vercel", "env pull", "vercel-env"},

		// Keychains and password managers.
		{"security find-generic-password -w", "security", "find-generic-password -s svc -w", "security-find-password"},
		{"security find-internet-password -ga", "security", "find-internet-password -ga me", "security-find-password"},
		{"security find-generic-password metadata is benign", "security", "find-generic-password -s svc", ""},
		{"security dump-keychain", "security", "dump-keychain -d", "security-dump-keychain"},
		{"security list-keychains is benign", "security", "list-keychains", ""},
		{"secret-tool lookup", "secret-tool", "lookup service x", "secret-tool"},
		{"keyctl print", "keyctl", "print 123", "keyctl-read"},
		{"keyctl show is benign", "keyctl", "show", ""},
		{"cmdkey list", "cmdkey", "/list", "cmdkey-list"},
		{"reg query password", "reg", `query HKCU\Software\X /v Password`, "reg-query-secret"},
		{"op read", "op", "read op://vault/item/field", "op-read"},
		{"op item get", "op", "item get x", "op-read"},
		{"op whoami is benign", "op", "whoami", ""},
		{"vault read", "vault", "read secret/x", "vault-read"},
		{"vault kv get", "vault", "kv get secret/x", "vault-read"},
		{"vault login prints the token", "vault", "login -method=oidc", "vault-login"},
		{"bao login prints the token", "bao", "login -method=userpass username=a", "vault-login"},
		{"bao login --no-print is benign", "bao", "login --no-print -method=oidc", ""},
		{"vault login -no-print is benign", "vault", "login -no-print -method=oidc", ""},
		{"vault login -no-print=false prints", "vault", "login -no-print=false -method=oidc", "vault-login"},
		{"argocd initial password", "argocd", "admin initial-password -n argocd", "argocd-credential"},
		{"argocd generate-token", "argocd", "account generate-token --account ci", "argocd-credential"},
		{"argocd app list is benign", "argocd", "app list", ""},
		{"argocd admin settings is benign", "argocd", "admin settings validate", ""},
		{"vault status is benign", "vault", "status", ""},
		{"bw get password", "bw", "get password x", "bw-get"},
		{"bw status is benign", "bw", "status", ""},
		{"pass show", "pass", "show work/mail", "pass-show"},
		{"pass entry", "pass", "work/mail", "pass-show"},
		{"pass ls is benign", "pass", "ls", ""},
		{"gopass show", "gopass", "show work/mail", "pass-show"},
		{"sops decrypt", "sops", "-d secrets.yaml", "sops-decrypt"},
		{"sops encrypt is benign", "sops", "-e secrets.yaml", ""},
		{"gpg export secret keys", "gpg", "--export-secret-keys ABCD", "gpg-secret"},
		{"gpg list keys is benign", "gpg", "--list-keys", ""},

		// IaC and others.
		{"terraform output json", "terraform", "output -json", "terraform-output"},
		{"terraform output named", "terraform", "output db_password", "terraform-output"},
		{"terraform output plain is benign", "terraform", "output", ""},
		{"terraform show", "terraform", "show", "terraform-show"},
		{"terraform state pull", "terraform", "state pull", "terraform-show"},
		{"terraform plan is benign", "terraform", "plan", ""},
		{"tofu output raw", "tofu", "output -raw token", "terraform-output"},
		{"npm config get token", "npm", "config get //registry.npmjs.org/:_authToken", "npm-config-secret"},
		{"npm config get registry is benign", "npm", "config get registry", ""},
		{"npm install is benign", "npm", "install", ""},
		{"git credential fill", "git", "credential fill", "git-credential-fill"},
		{"git status is benign", "git", "status", ""},
		{"ansible-vault view", "ansible-vault", "view group_vars/all", "ansible-vault-decrypt"},
		{"glab auth status -t", "glab", "auth status --show-token", "glab-auth-token"},
		{"glab config get token", "glab", "config get token", "glab-auth-token"},
		{"age decrypt", "age", "-d -i key.txt data.age", "age-decrypt"},
		{"age encrypt is benign", "age", "-r recipient data", ""},
		{"fly auth token", "fly", "auth token", "fly-auth-token"},
		{"flyctl status is benign", "flyctl", "status", ""},
		{"railway variables", "railway", "variables", "railway-variables"},
		{"doctl kubeconfig show", "doctl", "kubernetes cluster kubeconfig show c1", "doctl-kubeconfig"},
		{"doctl droplets is benign", "doctl", "compute droplet list", ""},
		{"docker compose via docker-compose binary benign", "docker-compose", "up -d", ""},
		{"docker run env", "docker", "run --rm alpine printenv", "docker-exec-env"},
		{"gopass bare entry", "gopass", "work/mail", "pass-show"},
		{"gopass ls is benign", "gopass", "ls", ""},
		{"reg add is benign", "reg", `add HKCU\Software\X`, ""},
		{"cmdkey add is benign", "cmdkey", "/add:srv", ""},
		{"fc without -l is benign", "fc", "-e vi", ""},
		{"helm secrets view", "helm", "secrets view values.yaml", "helm-secrets"},
		{"git config regexp", "git", "config --get-regexp url.*", "git-config-secret"},
		{"git config user is benign", "git", "config user.name", ""},
		{"npm token list", "npm", "token list", "npm-token"},
		{"ansible-vault create is benign", "ansible-vault", "create x.yml", ""},
		{"kubectl get secret -ojson", "kubectl", "get secret x -ojson", "kubectl-get-secret"},
		{"kubectl get secret -o=yaml", "kubectl", "get secret x -o=yaml", "kubectl-get-secret"},
		{"ls is benign", "ls", "-la", ""},
		{"cat is not this package's job", "cat", ".env", ""},
		{"unknown command", "frobnicate", "--password x", ""},
		{"empty name", "", "", ""},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := tr().SecretCommand(tc.cmd, strings.Fields(tc.args))
			if ok != (tc.want != "") {
				t.Fatalf("match = %v (%+v), want rule %q", ok, got, tc.want)
			}
			if ok && got.Rule != tc.want {
				t.Errorf("rule = %q, want %q", got.Rule, tc.want)
			}
			if ok && (got.Category == "" || got.Why == "") {
				t.Errorf("rule %q has an empty category or reason", got.Rule)
			}
		})
	}
}
