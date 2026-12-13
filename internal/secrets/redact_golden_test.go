package secrets

import (
	"slices"
	"strings"
	"testing"
)

// golden describes one redaction case. build returns the input and the secret
// values it contains; every secret must be gone from the output and the
// findings must carry exactly the wanted rule ids in order. A case without
// secrets is a no-match or benign twin and must pass through unchanged.
type golden struct {
	name  string
	build func() (input string, secrets []string)
	want  []string
}

// one builds a case around a single secret value: before + secret + after.
func one(before, secret, after string) func() (string, []string) {
	return func() (string, []string) { return before + secret + after, []string{secret} }
}

// plain builds a case without secrets.
func plain(text string) func() (string, []string) {
	return func() (string, []string) { return text, nil }
}

func digits(seed uint64, n int) string { return rnd(seed, "0123456789", n) }

func pemBlock(label string, bodyLines int, nl string) (block, body string) {
	var lines []string
	for i := 0; i < bodyLines; i++ {
		lines = append(lines, rnd(uint64(100+i), alphaB64, 64))
	}
	body = strings.Join(lines, nl)
	return cat("-----BEGIN ", label, "-----", nl, body, nl, "-----END ", label, "-----"), body
}

func goldenCases() []golden {
	awsKey := cat("AK", "IA", rnd(1, alphaUpper32, 16))
	ghp := cat("gh", "p_", rnd(2, alphaAlnum, 36))
	pat := cat("github", "_pat_", rnd(3, alphaAlnum, 82))
	glpat := cat("gl", "pat-", rnd(4, alphaAlnum, 20))
	antKey := cat("sk-", "ant-", "api03-", rnd(5, alphaB64URL, 93), "AA")
	antOAuth := cat("sk-", "ant-", "oat01-", rnd(6, alphaB64URL, 80))
	oaiProj := cat("sk-", "proj-", rnd(7, alphaB64URL, 120))
	oaiMarked := cat("sk-", "proj-", rnd(8, alphaB64URL, 58), "T3Blbk", "FJ", rnd(9, alphaB64URL, 58))
	slack := cat("xo", "xb-", digits(10, 12), "-", digits(11, 12), "-", rnd(12, alphaAlnum, 24))
	stripe := cat("sk_", "live_", rnd(13, alphaAlnum, 24))
	npmTok := cat("npm", "_", rnd(14, alphaAlnum, 36))
	jwt := cat("ey", "Jhbgc", rnd(15, alphaAlnum, 20), ".", "ey", "J", rnd(16, alphaB64URL, 40), ".", rnd(17, alphaB64URL, 43))
	gcp := cat("AI", "za", rnd(18, alphaB64URL, 35))
	hf := cat("hf", "_", rnd(19, "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ", 34))
	doPat := cat("dop", "_v1_", rnd(20, alphaHex, 64))
	pypi := cat("pypi", "-AgEIcHlwaS5vcmc", rnd(21, alphaB64URL, 80))
	sg := cat("S", "G.", rnd(22, alphaAlnum, 66))
	dapi := cat("da", "pi", rnd(23, alphaHex, 32))
	shop := cat("shp", "at_", rnd(24, alphaHex, 32))
	linear := cat("lin", "_api_", rnd(25, alphaAlnum, 40))
	age := cat("AGE-SECRET", "-KEY-1", rnd(26, "QPZRY9X8GF2TVDW0S3JN54KHCE6MUA7L", 58))
	docker := cat("dckr", "_pat_", rnd(27, alphaB64URL, 40))
	groq := cat("gs", "k_", rnd(28, alphaAlnum, 52))
	secretB64 := rnd(30, alphaB64, 40)
	awsSecret := rnd(31, alphaB64, 40)
	longTok := rnd(32, alphaB64URL, 48)
	pw := cat("Hunter", "2", rnd(33, alphaAlnum, 8))
	mid := cat("0.", "9")
	_ = mid

	pemRSA, pemRSABody := pemBlock("RSA PRIVATE KEY", 6, "\n")
	pemEsc, _ := pemBlock("PRIVATE KEY", 4, `\n`)
	pemSSH, _ := pemBlock("OPENSSH PRIVATE KEY", 5, "\r\n")
	pemCert, _ := pemBlock("CERTIFICATE", 5, "\n")
	pemTrunc := cat("-----BEGIN ", "EC PRIVATE KEY-----\n", rnd(40, alphaB64, 64), "\n", rnd(41, alphaB64, 64), "\n")

	b64 := func(seed uint64, n int) string { return rnd(seed, alphaB64, n) }
	k8sA, k8sB := b64(50, 24), b64(51, 32)
	tfVal := rnd(52, alphaB64URL, 30)
	cookie := rnd(53, alphaB64URL, 32)
	basic := b64Encode("deploy:" + rnd(54, alphaAlnum, 14))
	urlPw := rnd(55, alphaAlnum, 16)

	cases := []golden{
		// Tier A: provider prefixes. Each family has a positive, a near miss and a benign twin.
		{"aws-access-token", one("found ", awsKey, " in the log\n"), []string{"aws-access-token"}},
		{"aws-near-miss-short", plain("key " + cat("AK", "IA") + rnd(1, alphaUpper32, 15) + " is too short"), nil},
		{"aws-doc-example", plain("example: " + cat("AK", "IA", "IOSFODNN7", "EXAMPLE")), nil},
		{"aws-prefix-in-prose", plain("AWS access key ids start with the letters " + cat("AK", "IA") + " followed by sixteen characters"), nil},
		{"github-pat", one("token ", ghp, "\n"), []string{"github-pat"}},
		{"github-pat-near-miss", plain("token " + cat("gh", "p_") + rnd(2, alphaAlnum, 35)), nil},
		{"github-pat-benign-prefix-doc", plain("classic tokens start with " + cat("gh", "p_") + " and are 40 characters long"), nil},
		{"github-fine-grained", one("export X=", pat, "\n"), []string{"github-fine-grained-pat"}},
		{"gitlab-pat", one("", glpat, ""), []string{"gitlab-pat"}},
		{"gitlab-pat-near-miss", plain(cat("gl", "pat-") + "short"), nil},
		{"anthropic-api-key", one("key=", antKey, " # prod"), []string{"anthropic-api-key"}},
		{"anthropic-oauth-token", one("CLAUDE_CODE=", antOAuth, "\n"), []string{"anthropic-token"}},
		{"anthropic-near-miss", plain("use " + cat("sk-", "ant-", "api03-") + "<your key> in the header"), nil},
		{"openai-project-key", one("OPENAI=", oaiProj, "\n"), []string{"openai-project-key"}},
		{"openai-marker-key", one("", oaiMarked, " "), []string{"openai-api-key"}},
		{"openai-near-miss", plain("keys look like " + cat("sk-", "proj-") + "abc"), nil},
		{"slack-bot-token", one("SLACK=", slack, "\n"), []string{"slack-bot-token"}},
		{"stripe-live-key", one("", stripe, ""), []string{"stripe-access-token"}},
		{"stripe-publishable-benign", plain(cat("pk_", "live_") + rnd(13, alphaAlnum, 24)), nil},
		{"npm-token", one("npm login --token ", npmTok, "\n"), []string{"npm-access-token"}},
		{"jwt", one("Cookie-less: ", jwt, " end"), []string{"jwt"}},
		{"jwt-near-miss-two-parts", plain("eyJ" + rnd(15, alphaB64URL, 20) + "." + "eyJ" + rnd(16, alphaB64URL, 40)), nil},
		{"gcp-api-key", one("key=", gcp, "\n"), []string{"gcp-api-key"}},
		{"huggingface-token", one("", hf, "\n"), []string{"huggingface-access-token"}},
		{"digitalocean-pat", one("", doPat, "\n"), []string{"digitalocean-pat"}},
		{"pypi-token", one("password = ", pypi, "\n"), []string{"pypi-upload-token"}},
		{"sendgrid-token", one("", sg, " "), []string{"sendgrid-api-token"}},
		{"databricks-token", one("", dapi, "\n"), []string{"databricks-api-token"}},
		{"shopify-token", one("", shop, "\n"), []string{"shopify-access-token"}},
		{"linear-key", one("", linear, "\n"), []string{"linear-api-key"}},
		{"age-secret-key", one("# ", age, "\n"), []string{"age-secret-key"}},
		{"docker-pat", one("DOCKER=", docker, "\n"), []string{"docker-pat"}},
		{"sourcegraph-token", one("SRC=", cat("sg", "p_", rnd(29, alphaHex, 40)), "\n"), []string{"sourcegraph-token"}},
		{"sourcegraph-commit-id-benign", plain("see sourcegraph at https://go.googlesource.com/go/+/" + rnd(29, alphaHex, 40) + " for the fix"), nil},
		{"groq-key", one("", groq, "\n"), []string{"groq-api-key"}},

		// Private keys.
		{"pem-rsa", func() (string, []string) { return "before\n" + pemRSA + "\nafter\n", []string{pemRSABody} }, []string{"private-key"}},
		{"pem-json-escaped", func() (string, []string) { return `{"key":"` + pemEsc + `","x":1}`, []string{rnd(100, alphaB64, 64)} }, []string{"private-key"}},
		{"pem-openssh-crlf", func() (string, []string) { return pemSSH + "\r\nok\r\n", []string{rnd(100, alphaB64, 64)} }, []string{"private-key"}},
		{"pem-truncated-output", func() (string, []string) {
			return "head\n" + pemTrunc + "[output truncated]", []string{rnd(40, alphaB64, 64), rnd(41, alphaB64, 64)}
		}, []string{"private-key"}},
		{"pem-rfc1421-headers", func() (string, []string) {
			body := rnd(110, alphaB64, 64)
			return cat("-----BEGIN ", "RSA PRIVATE KEY-----\nProc-Type: 4,ENCRYPTED\nDEK-Info: AES-128-CBC,", rnd(111, "0123456789ABCDEF", 32), "\n\n", body, "\n-----END RSA PRIVATE KEY-----\n"), []string{body}
		}, []string{"private-key"}},
		{"pem-prose-mention", plain("The file starts with -----BEGIN PRIVATE KEY----- and ends with -----END PRIVATE KEY-----."), nil},
		{"pem-ellipsis-stub", plain("-----BEGIN PRIVATE KEY-----\n...\n-----END PRIVATE KEY-----"), nil},
		{"pem-certificate-benign", plain(pemCert), nil},

		// Tier B: names, headers and protocol fields.
		{"json-api-key", one(`{"api_key": "`, secretB64, `"}`), []string{"secret-assignment"}},
		{"json-api-key-placeholder", plain(`{"api_key": "your_api_key_here"}`), nil},
		{"json-max-tokens-benign", plain(`{"max_tokens": 4096, "token_type": "Bearer", "tokens_used": "1234567890"}`), nil},
		{"yaml-password", one("db:\n  password: ", pw, "\n"), []string{"secret-assignment"}},
		{"yaml-password-type-benign", plain("password: string\nsecret: required\n"), nil},
		{"code-secret-getenv-benign", plain(`secret := os.Getenv("SECRET_VALUE")` + "\ntoken = getToken(ctx)\n"), nil},
		{"connection-string-password", one("Server=db.local;User Id=sa;Password=", pw, ";Encrypt=true"), []string{"secret-assignment"}},
		{"env-aws-secret", func() (string, []string) {
			return "HOME=/home/dev\nSHELL=/bin/zsh\nAWS_SECRET_ACCESS_KEY=" + awsSecret + "\nLANG=C\n", []string{awsSecret}
		}, []string{"env-secret"}},
		{"env-short-password", one("A=1\nB=2\nDB_PASSWORD=", "hunter22", "\n"), []string{"env-secret"}},
		{"env-export-quoted", one(`export API_TOKEN="`, longTok, `"`+"\n"), []string{"env-secret"}},
		{"env-nul-separated", one("HOME=/root\x00PATH=/bin\x00GH_TOKEN=", longTok, "\x00"), []string{"env-secret"}},
		{"env-benign-dump", plain("HOME=/home/dev\nPATH=/usr/bin:/bin\nSHELL=/bin/zsh\nSSH_AUTH_SOCK=/tmp/agent.1\nTOKEN_FILE=/run/secrets/t\nLS_COLORS=rs=0:di=01;34:ln=01;36\n"), nil},
		{"env-dump-random-value", one("HOME=/home/dev\nUSER=dev\nBUILD_BLOB=", b64(60, 36), "\nLANG=C\n"), []string{"env-dump-value"}},
		{"env-two-lines-no-block", plain("HOME=/home/dev\nBUILD_BLOB=" + b64(60, 36) + "\n"), nil},
		{"docker-inspect-env", one(`"Env": ["PATH=/usr/bin", "DB_PASSWORD=`, pw, `", "FOO=bar"],`), []string{"env-secret"}},
		{"docker-inspect-benign", plain(`"Env": ["PATH=/usr/bin", "LANG=C"], "Image": "alpine"`), nil},
		{"k8s-secret-yaml", func() (string, []string) {
			return "apiVersion: v1\nkind: Secret\nmetadata:\n  name: app\ndata:\n  user: " + k8sA + "\n  pass: " + k8sB + "\ntype: Opaque\n", []string{k8sA, k8sB}
		}, []string{"kubernetes-secret-data", "kubernetes-secret-data"}},
		{"k8s-secret-json", func() (string, []string) {
			return `{"apiVersion":"v1","data":{"token":"` + k8sA + `"},"kind":"Secret","metadata":{"name":"x"}}`, []string{k8sA}
		}, []string{"kubernetes-secret-data"}},
		{"k8s-secret-stringdata-block", func() (string, []string) {
			return "kind: Secret\nstringData:\n  config: |\n    first " + k8sA + "\n    second " + k8sB + "\nmetadata:\n  name: a\n", []string{k8sA, k8sB}
		}, []string{"kubernetes-secret-data", "kubernetes-secret-data"}},
		{"k8s-configmap-benign", plain("apiVersion: v1\nkind: ConfigMap\ndata:\n  level: " + b64(50, 24) + "\n"), nil},
		{"terraform-output-json", func() (string, []string) {
			return `{"db_pass": {"sensitive": true, "type": "string", "value": "` + tfVal + `"}}`, []string{tfVal}
		}, []string{"terraform-sensitive"}},
		{"terraform-output-not-sensitive-benign", plain(`{"region": {"sensitive": false, "type": "string", "value": "eu-west-1"}}`), nil},
		{"terraform-sensitive-values", func() (string, []string) {
			return `{"values":{"root":{"resources":[{"values":{"admin":"` + tfVal + `","name":"db"}}]}},"sensitive_values":{"admin":true}}`, []string{tfVal}
		}, []string{"terraform-sensitive"}},
		{"authorization-bearer", one("Authorization: Bearer ", longTok, "\r\n"), []string{"authorization-header"}},
		{"authorization-curl-quoted", one(`curl -H "Authorization: Bearer `, longTok, `" https://api.test/`), []string{"curl-auth-header"}},
		{"authorization-basic", one("Authorization: Basic ", basic, "\n"), []string{"authorization-header"}},
		{"authorization-scheme-only-benign", plain("Authorization: Bearer\nProxy-Authorization: Negotiate\n"), nil},
		{"authorization-redacted-benign", plain("Authorization: Bearer [REDACTED:authorization-header]\n"), nil},
		{"cookie-header", one("Set-Cookie: session=", cookie, "; Path=/; HttpOnly\n"), []string{"cookie-header"}},
		{"cookie-prose-benign", plain("Cookie: policy applies to all visitors.\nSet-Cookie: n/a"), nil},
		{"basic-auth-in-prose-benign", plain("we use basic authentication for the staging site"), nil},
		{"url-password", one("DATABASE=postgres://app:", urlPw, "@db.internal:5432/app\n"), []string{"url-credentials"}},
		{"url-placeholder-password-benign", plain("postgres://user:password@localhost/db and mysql://root:${DB_PASS}@db/x"), nil},
		{"url-no-credentials-benign", plain("https://example.test/a/b?c=d and ssh://git@github.com/org/repo.git and http://host:8080/x"), nil},
		{"url-token-userinfo", one("git clone https://", cat("tok", rnd(70, alphaAlnum, 36)), "@git.example.test/org/repo.git"), []string{"url-userinfo-token"}},
		{"npmrc-auth-token", one("//registry.example.test/:_authToken=", longTok, "\n"), []string{"npmrc-auth"}},
		{"npmrc-env-reference-benign", plain("//registry.example.test/:_authToken=${NPM_TOKEN}\n"), nil},
		{"netrc-password", one("machine ci.example.test login deploy password ", pw, "\n"), []string{"netrc-password"}},
		{"netrc-prose-benign", plain("this machine learning password policy is strict"), nil},
		{"flag-password", one("mysql --host db --password ", pw, " app\n"), []string{"secret-flag"}},
		{"flag-token-equals", one("tool --api-token=", longTok, "\n"), []string{"secret-assignment"}},
		{"flag-password-file-benign", plain("tool --password-file /run/secrets/pw --token-type bearer"), nil},
		{"azure-sas", one("https://acct.blob.core.windows.net/c?sv=2022-11-02&sig=", rnd(71, alphaB64, 44), "&se=2030"), []string{"azure-sas-signature"}},
		{"kubeconfig-client-key-data", one("users:\n- user:\n    client-key-data: ", b64(72, 60), "\n"), []string{"secret-assignment"}},
		{"kubeconfig-ca-data-benign", plain("clusters:\n- cluster:\n    certificate-authority-data: " + b64(73, 60) + "\n"), nil},
		{"docker-config-auth", one(`{"auths":{"r.test":{"auth":"`, b64(74, 32), `"}}}`), []string{"secret-assignment"}},
		{"aws-credentials-file", one("[default]\naws_access_key_id = x\naws_secret_access_key = ", awsSecret, "\nregion = eu-central-1\n"), []string{"secret-assignment"}},
		{"pod-env-pair", one("env:\n- name: DB_PASSWORD\n  value: ", pw, "\n- name: LOG_LEVEL\n  value: debug\n"), []string{"env-secret"}},
		{"pod-env-pair-benign", plain("env:\n- name: LOG_LEVEL\n  value: debug\n- name: TOKEN_FILE\n  value: /var/run/t\n"), nil},

		// Bare Telegram bot token and short Vault/OpenBao tokens. Values are built from parts so
		// the repository secret scan stays quiet.
		{"telegram-bare", one("bot id ", cat(digits(90, 10), ":", "A", rnd(91, alphaB64URL, 34)), " end"), []string{"telegram-bot-token-bare"}},
		{"telegram-bare-in-url", one("https://api.test/bot", cat(digits(92, 9), ":", "A", rnd(93, alphaB64URL, 34)), "/getMe"), []string{"telegram-bot-token-bare"}},
		{"telegram-with-keyword", one("TELEGRAM_BOT_TOKEN=", cat(digits(103, 10), ":", "A", rnd(104, alphaB64URL, 34)), "\n"), []string{"telegram-bot-api-token"}},
		{"telegram-clock-benign", plain("started 12:30:45 and 20231115:A short note, ratio 123456789:ABC"), nil},
		{"telegram-wrong-length-benign", plain(cat(digits(94, 10), ":", "A", rnd(95, alphaB64URL, 20))), nil},
		{"vault-hvs-short", one("token: ", cat("hv", "s.", rnd(97, alphaB64URL, 24)), "\n"), []string{"vault-token-short"}},
		{"vault-hvb-medium", one("VAULT=", cat("hv", "b.", rnd(98, alphaB64URL, 60)), " "), []string{"vault-token-short"}},
		{"vault-hvr", one("recovery ", cat("hv", "r.", rnd(99, alphaB64URL, 22)), "\n"), []string{"vault-token-short"}},
		{"vault-prefix-word-benign", plain("see hvs.configurationmanager and hvs.yaml, hvb.txt, hvr.12"), nil},
		{"vault-too-short-benign", plain(cat("hv", "s.", rnd(100, alphaB64URL, 12))), nil},

		// oauth2_refresh_token is named like a credential: the value is redacted.
		{"oauth2-refresh-token-json", func() (string, []string) {
			v := rnd(101, alphaB64URL, 40)
			return `{"oauth2_refresh_token": "` + v + `"}`, []string{v}
		}, []string{"secret-assignment"}},
		{"oauth2-refresh-token-yaml", one("oauth2_refresh_token: ", rnd(102, alphaB64URL, 40), "\n"), []string{"secret-assignment"}},
		{"oauth2-refresh-token-type-benign", plain("oauth2_refresh_token_type: Bearer\noauth2_refresh_token_expiry: 3600\n"), nil},

		// Benign text that must survive: hashes, UUIDs, lockfile digests, own placeholders.
		{"git-sha-and-uuid-benign", plain("commit " + rnd(80, alphaHex, 40) + " id 123e4567-e89b-12d3-a456-426614174000"), nil},
		{"lockfile-integrity-benign", plain(`"integrity": "sha512-` + b64(81, 86) + `=="`), nil},
		{"own-placeholder-benign", plain("API_TOKEN=[REDACTED:env-secret] and password: [REDACTED:secret-assignment]"), nil},
		{"empty-input", plain(""), nil},
		{"invalid-utf8-benign", plain("plain \xff\xfe bytes \x00 and tokens"), nil},

		// Context with multibyte text around a secret: offsets are bytes.
		{"unicode-around-secret", one("日本語 İİİ ", awsKey, " ñandú"), []string{"aws-access-token"}},
	}
	return slices.Concat(cases, decodeAttackCases())
}

func b64Encode(s string) string {
	const std = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789+/"
	var b strings.Builder
	for i := 0; i < len(s); i += 3 {
		var chunk [3]byte
		n := copy(chunk[:], s[i:])
		v := uint(chunk[0])<<16 | uint(chunk[1])<<8 | uint(chunk[2])
		for j := 0; j < 4; j++ {
			if j <= n {
				b.WriteByte(std[(v>>(18-6*uint(j)))&63])
			} else {
				b.WriteByte('=')
			}
		}
	}
	return b.String()
}

func ruleIDs(fs []Finding) []string {
	out := make([]string, len(fs))
	for i, f := range fs {
		out[i] = f.Rule
	}
	return out
}

func TestRedactGolden(t *testing.T) {
	cases := goldenCases()
	if len(cases) < 60 {
		t.Fatalf("golden table has %d cases, want at least 60", len(cases))
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			input, secrets := tc.build()
			out, findings := tr().Redact(input)
			if got := ruleIDs(findings); !slices.Equal(got, tc.want) {
				t.Fatalf("rules = %v, want %v", got, tc.want)
			}
			for i, s := range secrets {
				if strings.Contains(out, s) {
					t.Errorf("secret #%d (%d bytes) still present in the output", i, len(s))
				}
			}
			if len(secrets) == 0 && out != input {
				t.Errorf("benign input was modified")
			}
			if again, _ := tr().Redact(out); again != out {
				t.Errorf("not idempotent: second pass changed the output")
			}
			checkFindings(t, input, findings)
		})
	}
}

// checkFindings asserts the structural invariants every result must have.
func checkFindings(t *testing.T, input string, fs []Finding) {
	t.Helper()
	prev := 0
	for i, f := range fs {
		if f.Start < prev || f.End <= f.Start || f.End > len(input) {
			t.Fatalf("finding %d has invalid span [%d,%d) for input of %d bytes (previous end %d)", i, f.Start, f.End, len(input), prev)
		}
		if f.Rule == "" {
			t.Fatalf("finding %d has no rule id", i)
		}
		prev = f.End
	}
}
