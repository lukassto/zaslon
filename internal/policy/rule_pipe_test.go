package policy

import "testing"

func TestCodeHasToken(t *testing.T) {
	t.Parallel()
	tests := []struct {
		code, tok string
		want      bool
	}{
		{"print(pack('H*', x))", "pack", true},
		{"package build", "pack", false},
		{"repack(x)", "pack", false},
		{"unpack('H*', x)", "pack", false},
		{"unpack('H*', x)", "unpack", true},
		{"pack", "pack", true},
		{"x.pack(\"H*\")", "pack", true},
		{"print(chr(65))", "chr(", true},
		{"print(unchr(65))", "chr(", false},
		{"Buffer.from(x)", "Buffer.from", true},
		{"MyBuffer.from(x)", "Buffer.from", false},
		{"base64.b64decode(x)", "base64", true},
		{"base64_decode(x)", "base64", false},
		{"base64_decode(x)", "base64_decode", true},
		{"", "pack", false},
		{"pack", "", false},
	}
	for _, tt := range tests {
		if got := codeHasToken(tt.code, tt.tok); got != tt.want {
			t.Errorf("codeHasToken(%q, %q) = %v, want %v", tt.code, tt.tok, got, tt.want)
		}
	}
}
