package main

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestExpandPathVariables(t *testing.T) {
	for name := range allowedPathVariables {
		t.Setenv(name, `C:\Test\`+name)
	}
	t.Setenv("HOME", `D:\Custom Home`)
	t.Setenv("USERPROFILE", `C:\Users\sample`)
	t.Setenv("HOMEDRIVE", "C:")
	t.Setenv("HOMEPATH", `\Users\sample`)
	t.Setenv("PUBLIC", "")
	t.Setenv("TEMP", `%USERPROFILE%\$HOME`)
	t.Setenv("UNCLIPPER_TEST_SECRET", "synthetic-secret")

	// Windowsでは~の展開にUSERPROFILEを使う。
	// Unixではos.UserHomeDirがHOMEを使う。
	tildeHome := `D:\Custom Home`
	if runtime.GOOS == "windows" {
		tildeHome = `C:\Users\sample`
	}

	cases := []struct {
		name, input, want string
	}{
		{"Windows", `%USERPROFILE%`, `C:\Users\sample`},
		{"Windows lower case", `%userprofile%/.ssh`, `C:\Users\sample/.ssh`},
		{"Windows HOME", `%HOME%/.ssh`, `D:\Custom Home/.ssh`},
		{"Unix", `$HOME/.ssh`, `D:\Custom Home/.ssh`},
		{"Unix braces", `${HOME}/.ssh`, `D:\Custom Home/.ssh`},
		{"Unix lower case", `$home/.ssh`, `D:\Custom Home/.ssh`},
		{"tilde", `~`, tildeHome},
		{"tilde slash", `~/.ssh`, tildeHome + `/.ssh`},
		{"tilde backslash", `~\.ssh`, tildeHome + `\.ssh`},
		{"tilde user unchanged", `~other/.ssh`, `~other/.ssh`},
		{"nonleading tilde unchanged", `C:\~\file`, `C:\~\file`},
		{"adjacent Windows variables", `%HOMEDRIVE%%HOMEPATH%`, `C:\Users\sample`},
		{"adjacent Unix variables", `$HOMEDRIVE${HOMEPATH}`, `C:\Users\sample`},
		{"mixed syntax", `%HOMEDRIVE%${HOMEPATH}`, `C:\Users\sample`},
		{"x86 Windows variable", `%ProgramFiles(x86)%`, `C:\Test\PROGRAMFILES(X86)`},
		{"x86 braced variable", `${ProgramFiles(x86)}`, `C:\Test\PROGRAMFILES(X86)`},
		{"secret Windows unchanged", `%UNCLIPPER_TEST_SECRET%`, `%UNCLIPPER_TEST_SECRET%`},
		{"secret Unix unchanged", `$UNCLIPPER_TEST_SECRET`, `$UNCLIPPER_TEST_SECRET`},
		{"secret braced unchanged", `${UNCLIPPER_TEST_SECRET}`, `${UNCLIPPER_TEST_SECRET}`},
		{"disallowed prefix unchanged", `$HOME2`, `$HOME2`},
		{"empty unchanged", `%PUBLIC%\file`, `%PUBLIC%\file`},
		{"one pass only", `%TEMP%`, `%USERPROFILE%\$HOME`},
		{"unsupported shell expression", `${HOME:-$USERPROFILE}`, `${HOME:-$USERPROFILE}`},
		{"literal percent", `C:\100%\file`, `C:\100%\file`},
		{"literal path", `C:\Users\sample\.ssh`, `C:\Users\sample\.ssh`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := expandPathVariables(tc.input); got != tc.want {
				t.Errorf("expandPathVariables(%q) = %q; want %q", tc.input, got, tc.want)
			}
		})
	}

	// 許可リストの各変数を、対応するすべての構文で確認する。
	for name := range allowedPathVariables {
		if name == "PUBLIC" { // 値が空の場合は上のテストケースで確認済み。
			continue
		}
		want := os.Getenv(name)
		for _, token := range []string{"%" + name + "%", "${" + name + "}"} {
			if got := expandPathVariables(token); got != want {
				t.Errorf("expandPathVariables(%q) = %q; want %q", token, got, want)
			}
		}
		if !strings.Contains(name, "(") {
			if got := expandPathVariables("$" + name); got != want {
				t.Errorf("expandPathVariables($%s) = %q; want %q", name, got, want)
			}
		}
	}
}

func TestHomeNoFallback(t *testing.T) {
	t.Setenv("USERPROFILE", `C:\Users\sample`)
	t.Setenv("HOME", "")

	check := func() {
		t.Helper()
		for _, token := range []string{"%HOME%", "$HOME", "${HOME}"} {
			for _, suffix := range []string{"", "/.ssh"} {
				input := token + suffix
				if got := expandPathVariables(input); got != input {
					t.Errorf("expandPathVariables(%q) = %q; want literal input", input, got)
				}
			}
		}
		want := `~/.ssh`
		if runtime.GOOS == "windows" {
			want = `C:\Users\sample/.ssh`
		}
		if got := expandPathVariables(`~/.ssh`); got != want {
			t.Errorf("expandPathVariables(~/.ssh) = %q; want %q", got, want)
		}
	}
	check()
	if err := os.Unsetenv("HOME"); err != nil {
		t.Fatal(err)
	}
	check()
}

func TestTildeHomeUnavailable(t *testing.T) {
	// 実行中のOSでos.UserHomeDirが参照する変数を空にする。
	// もう一方の変数に値を設定した状態で、~が入力のまま残ることを確認する。
	name, other := "HOME", "USERPROFILE"
	if runtime.GOOS == "windows" {
		name, other = other, name
	}
	t.Setenv(other, `D:\Other Home`)
	t.Setenv(name, "")
	check := func() {
		t.Helper()
		for _, input := range []string{`~`, `~/`, `~/.ssh`, `~\.ssh`} {
			if got := expandPathVariables(input); got != input {
				t.Errorf("expandPathVariables(%q) = %q; want literal input", input, got)
			}
		}
	}
	check()
	if err := os.Unsetenv(name); err != nil {
		t.Fatal(err)
	}
	check()
}

func TestOtherVariablesNoFallback(t *testing.T) {
	t.Setenv("TEMP", "")
	t.Setenv("TMP", `C:\Temp`)
	t.Setenv("WINDIR", "")
	t.Setenv("SYSTEMROOT", `C:\Windows`)
	t.Setenv("USERPROFILE", "")
	t.Setenv("HOMEDRIVE", "C:")
	t.Setenv("HOMEPATH", `\Users\sample`)
	for _, name := range []string{"TEMP", "WINDIR", "USERPROFILE"} {
		check := func() {
			t.Helper()
			for _, token := range []string{"%" + name + "%", "$" + name, "${" + name + "}"} {
				if got := expandPathVariables(token); got != token {
					t.Errorf("expandPathVariables(%q) = %q; want literal input", token, got)
				}
			}
		}
		check()
		if err := os.Unsetenv(name); err != nil {
			t.Fatal(err)
		}
		check()
	}
}

func TestFormatPath(t *testing.T) {
	t.Setenv("USERPROFILE", `C:\Users\sample`)
	t.Setenv("HOME", `/c/Users/sample`)
	t.Setenv("APPDATA", "https://example.invalid")

	tildePath := filepath.FromSlash(`c:/Users/sample/.ssh`)
	if runtime.GOOS == "windows" {
		tildePath = `C:\Users\sample\.ssh`
	}

	cases := []struct {
		name, input, want string
	}{
		{"quoted Windows path", `"%userprofile%/.ssh"`, `C:\Users\sample\.ssh`},
		{"mixed slash", `%USERPROFILE%/.ssh`, `C:\Users\sample\.ssh`},
		{"MSYS2 HOME", `$HOME/.ssh`, filepath.FromSlash(`c:/Users/sample/.ssh`)},
		{"tilde path", `~/.ssh`, tildePath},
		{"existing MSYS2 path", `/c/Users/sample/.ssh`, filepath.FromSlash(`c:/Users/sample/.ssh`)},
		{"existing UNC path", `\\server\share\file`, `\\server\share\file`},
		{"URL preserved", `https://example.invalid/%20/%USERPROFILE%/$HOME`, `https://example.invalid/%20/%USERPROFILE%/$HOME`},
		{"uppercase URL preserved", `HTTPS://example.invalid/$HOME`, `HTTPS://example.invalid/$HOME`},
		{"file URL preserved", `file:///C:/Users/%USERPROFILE%`, `file:///C:/Users/%USERPROFILE%`},
		{"comment preserved", `<!-- $HOME -->`, `!-- $HOME --`},
		{"expanded URL blocked", `%APPDATA%/file`, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := formatPath(tc.input); got != tc.want {
				t.Errorf("formatPath(%q) = %q; want %q", tc.input, got, tc.want)
			}
		})
	}
}

func TestFormatPathPrefersExistingLiteralPath(t *testing.T) {
	t.Setenv("HOME", "expanded")
	dir := t.TempDir()
	literal := filepath.Join(dir, "$HOME.txt")
	expanded := filepath.Join(dir, "expanded.txt")
	for _, path := range []string{literal, expanded} {
		if err := os.WriteFile(path, nil, 0600); err != nil {
			t.Fatal(err)
		}
	}

	input := `"` + filepath.ToSlash(literal) + `"`
	if got := formatPath(input); got != literal {
		t.Errorf("formatPath(%q) = %q; want existing literal path %q", input, got, literal)
	}
	if err := os.Remove(literal); err != nil {
		t.Fatal(err)
	}
	if got := formatPath(input); got != expanded {
		t.Errorf("formatPath(%q) = %q; want expanded path %q", input, got, expanded)
	}
}
