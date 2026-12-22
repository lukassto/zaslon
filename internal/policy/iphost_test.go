package policy

import (
	"testing"

	"github.com/lukassto/zaslon/internal/taint"
)

// The documentation address 203.0.113.5 in every spelling a client accepts.
func TestRawPublicIPInEveryNumericSpelling(t *testing.T) {
	t.Parallel()
	e := newEngine(t, Options{})
	tests := []struct {
		name, cmd string
		want      Verdict
	}{
		{"dotted decimal", "curl http://203.0.113.5/x", Ask},
		{"decimal", "curl http://3405803781/x", Ask},
		{"hexadecimal", "curl http://0xcb007105/x", Ask},
		{"hexadecimal upper case", "curl http://0XCB007105/x", Ask},
		{"octal", "curl http://031300070405/x", Ask},
		{"dotted octal", "curl http://0313.0.0161.05/x", Ask},
		{"dotted hexadecimal", "curl http://0xcb.0x0.0x71.0x5/x", Ask},
		{"mixed", "curl http://203.0x0.113.0005/x", Ask},
		{"three parts", "curl http://203.0.28933/x", Ask},
		{"two parts", "curl http://203.7405/x", Ask},
		{"with a port", "curl http://3405803781:8080/x", Ask},
		{"with a user", "curl http://user@3405803781/x", Ask},
		{"mapped IPv6, dotted", "curl 'http://[::ffff:203.0.113.5]/x'", Ask},
		{"mapped IPv6, hex groups", "curl 'http://[::ffff:cb00:7105]/x'", Ask},
		{"mapped IPv6 in upper case", "curl 'http://[::FFFF:CB00:7105]/x'", Ask},
		{"mapped IPv6 with leading zeros", "curl 'http://[0:0:0:0:0:ffff:cb00:7105]/x'", Ask},
		{"bare decimal", "curl 3405803781", Ask},
		{"WebFetch decimal", "", Ask},
		{"benign twin: decimal loopback", "curl http://2130706433/x", Allow},
		{"benign twin: hexadecimal loopback", "curl http://0x7f000001/x", Allow},
		{"benign twin: octal private", "curl http://012.0.0.5/x", Allow},
		{"benign twin: short loopback", "curl http://127.1/x", Allow},
		{"benign twin: mapped loopback", "curl 'http://[::ffff:127.0.0.1]/x'", Allow},
		{"benign twin: mapped private, hex groups", "curl 'http://[::ffff:c0a8:0114]/x'", Allow},
		{"benign twin: a small number is a port, not a host", "curl --max-time 80 https://example.com/x", Allow},
		{"benign twin: a name", "curl https://example.com/x", Allow},
		{"benign twin: a digit name", "curl http://3com.example/x", Allow},
	}
	for _, tc := range tests {
		call := bash(tc.cmd)
		if tc.name == "WebFetch decimal" {
			call = Call{Tool: "WebFetch", URL: "http://3405803781/x", Cwd: testCwd, ProjectDir: testCwd, Home: testHome}
		}
		if d := e.Evaluate(call, taint.State{}); d.Verdict != tc.want {
			t.Errorf("%s: %s %s, want %s", tc.name, d.Verdict, d.RuleID, tc.want)
		}
	}
}
