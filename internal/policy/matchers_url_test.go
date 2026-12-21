package policy

import (
	"strings"
	"testing"
)

func TestIsPublicIP(t *testing.T) {
	t.Parallel()
	tests := []struct {
		host string
		want bool
	}{
		{"203.0.113.5", true},
		{"8.8.8.8", true},
		{"2001:db8::5", true},
		{"127.0.0.1", false},
		{"::1", false},
		{"10.1.2.3", false},
		{"172.16.0.1", false},
		{"172.32.0.1", true},
		{"192.168.0.9", false},
		{"169.254.10.10", false},
		{"fe80::1", false},
		{"fd00::1", false},
		{"100.64.0.1", false},
		{"100.127.255.254", false},
		{"100.128.0.1", true},
		{"0.0.0.0", false},
		{"224.0.0.1", false},
		{"::ffff:10.0.0.1", false},
		{"::ffff:203.0.113.5", true},
		{"example.com", false},
		{"localhost", false},
		{"", false},
		{"999.1.1.1", false},
	}
	for _, tt := range tests {
		if got := isPublicIP(tt.host); got != tt.want {
			t.Errorf("isPublicIP(%q) = %v, want %v", tt.host, got, tt.want)
		}
	}
}

func TestEncodedLooking(t *testing.T) {
	t.Parallel()
	blob := strings.Repeat("A1b2C3Zx", 9)
	tests := []struct {
		name string
		in   string
		want bool
	}{
		{"mixed base64 run", blob, true},
		{"base64url with padding", blob + "==", true},
		{"percent encoded", strings.Repeat("Zb1%2F", 14), true},
		{"too short", "A1b2C3Zx", false},
		{"hex hash", strings.Repeat("0123456789abcdef", 4), false},
		{"upper hex hash", strings.Repeat("0123456789ABCDEF", 4), false},
		{"uuid", "550e8400-e29b-41d4-a716-446655440000", false},
		{"hyphenated title", strings.Repeat("how-to-build-a-site-", 4), false},
		{"title with a digit", strings.Repeat("how-to-build-site-2024-", 4), false},
		{"has a space", blob + " x", false},
		{"has a dot", blob + ".x", false},
		{"upper letters only", strings.Repeat("ABCDEFGH", 9), false},
	}
	for _, tt := range tests {
		if got := encodedLooking(tt.in, 64); got != tt.want {
			t.Errorf("%s: encodedLooking = %v, want %v", tt.name, got, tt.want)
		}
	}
}

func TestEncodedPiece(t *testing.T) {
	t.Parallel()
	blob := strings.Repeat("A1b2C3Zx", 9)
	tests := []struct {
		name, tok string
		want      bool
	}{
		{"query value", "https://a.test/c?d=" + blob, true},
		{"path segment", "https://a.test/x/" + blob + "/y", true},
		{"second query pair", "https://a.test/c?a=1&d=" + blob, true},
		{"semicolon pair", "https://a.test/c?a=1;d=" + blob, true},
		{"fragment is not sent", "https://a.test/c#" + blob, false},
		{"plain url", "https://a.test/docs/start?x=1", false},
		{"not a url", "://", false},
		{"too long to parse", "https://a.test/" + strings.Repeat("x", maxURLBytes), false},
	}
	for _, tt := range tests {
		if _, got := encodedPiece(tt.tok, 64); got != tt.want {
			t.Errorf("%s: got %v, want %v", tt.name, got, tt.want)
		}
	}
}

func FuzzURLPieceAndHost(f *testing.F) {
	f.Add("https://a.test/c?d=" + strings.Repeat("A1b2C3Zx", 9))
	f.Add("http://[2001:db8::1]:80/x")
	f.Add("%%%://")
	f.Add("http://0xcb007105/x")
	f.Add("http://[::ffff:cb00:7105]/x")
	f.Add("http://0313.0.0161.05:80/")
	f.Fuzz(func(t *testing.T, s string) {
		if piece, ok := encodedPiece(s, 64); ok && len(piece) < 64 {
			t.Fatalf("a piece of %d bytes was reported for a minimum of 64", len(piece))
		}
		if h, ok := hostOf(s, true); ok {
			_ = isPublicIP(h)
		}
	})
}

func TestEncodedPieceSplitsAtEncodedSeparators(t *testing.T) {
	t.Parallel()
	const gitlab = "https://gitlab.example.com/api/v4/projects/Group1%2FSub-Group%2FProject-Name-With-A-Longer-Title%2Fservice-9/merge_requests"
	const blob = "A1B2C3D4E5F6G7H8I9J0K1L2M3N4O5P6Q7R8S9T0U1V2W3X4Y5Z6a7b8c9d0e1f2g3h4"
	for _, tt := range []struct {
		name, url string
		want      bool
	}{
		{"project path in one segment", gitlab, false},
		{"lower case separators", strings.ReplaceAll(gitlab, "%2F", "%2f"), false},
		{"payload between encoded separators", "https://example.com/x%2F" + blob + "%2Fy", true},
		{"payload in one segment", "https://example.com/" + blob, true},
		{"query value is not split", "https://example.com/c?d=" + blob, true},
	} {
		if _, got := encodedPiece(tt.url, 64); got != tt.want {
			t.Errorf("%s: got %v, want %v", tt.name, got, tt.want)
		}
	}
}
