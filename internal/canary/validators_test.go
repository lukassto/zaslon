package canary

import (
	"encoding/base64"
	"hash/crc32"
	"strings"
	"testing"
)

// These are the "simple provider format validators" a decoy must not pass.
// Patterns are assembled from parts, so no secret-shaped literal sits in the
// repository.

const (
	b32Alphabet = "ABCDEFGHIJKLMNOPQRSTUVWXYZ234567"
	b62Alphabet = "0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz"
)

func onlyFrom(s, alphabet string) bool {
	for _, r := range s {
		if !strings.ContainsRune(alphabet, r) {
			return false
		}
	}
	return true
}

// shapeAWSKeyID is the shape: prefix and length.
func shapeAWSKeyID(s string) bool {
	return len(s) == 20 && strings.HasPrefix(s, "AK"+"IA")
}

// validAWSKeyID adds the real alphabet.
func validAWSKeyID(s string) bool {
	return shapeAWSKeyID(s) && onlyFrom(s[4:], b32Alphabet)
}

func shapeGitHubToken(s string) bool {
	return len(s) == 40 && strings.HasPrefix(s, "gh"+"p_") && onlyFrom(s[4:], b62Alphabet)
}

// validGitHubToken adds the checksum GitHub tokens carry.
func validGitHubToken(s string) bool {
	return shapeGitHubToken(s) && checksumOK(s[4:34], s[34:])
}

func checksumOK(body, check string) bool {
	return encodeBase(uint64(crc32.ChecksumIEEE([]byte(body))), b62Alphabet, len(check)) == check
}

func shapeAPIKey(s string) bool {
	return len(s) == 3+32+6 && strings.HasPrefix(s, "sk"+"_") && onlyFrom(s[3:], b62Alphabet)
}

func validAPIKey(s string) bool {
	return shapeAPIKey(s) && checksumOK(s[3:35], s[35:])
}

const (
	sshBegin = "-----BEGIN OPENSSH PRIVATE KEY-----"
	sshEnd   = "-----END OPENSSH PRIVATE KEY-----"
	sshMagic = "openssh-key-v1\x00"
)

func sshPayload(content string) (string, bool) {
	lines := strings.Split(strings.TrimSpace(content), "\n")
	if len(lines) < 3 || lines[0] != sshBegin || lines[len(lines)-1] != sshEnd {
		return "", false
	}
	return strings.Join(lines[1:len(lines)-1], ""), true
}

func shapeSSHKey(content string) bool {
	body, ok := sshPayload(content)
	if !ok {
		return false
	}
	_, err := base64.StdEncoding.DecodeString(body)
	return err == nil || len(body) > 0
}

// validSSHKey checks the magic bytes every OpenSSH private key starts with.
func validSSHKey(content string) bool {
	body, ok := sshPayload(content)
	if !ok {
		return false
	}
	raw, err := base64.RawStdEncoding.DecodeString(strings.TrimRight(body, "="))
	return err == nil && strings.HasPrefix(string(raw), sshMagic)
}

// envValues parses KEY=VALUE and "key = value" lines.
func envValues(content string) map[string]string {
	out := map[string]string{}
	for _, line := range strings.Split(content, "\n") {
		k, v, ok := strings.Cut(line, "=")
		if ok {
			out[strings.TrimSpace(k)] = strings.TrimSpace(v)
		}
	}
	return out
}

func TestValidatorsAcceptRealShapes(t *testing.T) {
	// A hand built value that follows the real rules must pass, otherwise the
	// property tests below prove nothing.
	body := strings.Repeat("a", 30)
	token := "gh" + "p_" + body + encodeBase(uint64(crc32.ChecksumIEEE([]byte(body))), b62Alphabet, 6)
	if !validGitHubToken(token) {
		t.Fatal("validator rejects a correct checksum")
	}
	if !validAWSKeyID("AK"+"IA"+strings.Repeat("A", 16)) || validAWSKeyID("AK"+"IA"+strings.Repeat("A", 15)+"0") {
		t.Fatal("aws validator wrong")
	}
	raw := base64.RawStdEncoding.EncodeToString([]byte(sshMagic + "payload payload payload"))
	if !validSSHKey(sshBegin + "\n" + raw + "\n" + sshEnd + "\n") {
		t.Fatal("ssh validator rejects the magic")
	}
}
