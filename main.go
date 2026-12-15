package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/atotto/clipboard"
)

const (
	excelPath = `C:\Program Files\Microsoft Office\root\Office16\EXCEL.EXE`
	wordPath  = `C:\Program Files\Microsoft Office\root\Office16\WINWORD.EXE`
)

var (
	invalidPathChars  = regexp.MustCompile(`"|^ *-|^\t*-|<|>`)
	networkPathRegex  = regexp.MustCompile(`^\\+`)
	msys2PathRegex    = regexp.MustCompile(`^/([a-zA-Z])(/|$)`)
	pathVariableRegex = regexp.MustCompile(`^~([\\/]|$)|%[A-Za-z_][A-Za-z0-9_()]*%|\$\{[^}]*\}|\$[A-Za-z_][A-Za-z0-9_]*`)

	// パスの展開に使える環境変数の一覧。
	allowedPathVariables = map[string]struct{}{
		"USERPROFILE":       {},
		"HOME":              {},
		"HOMEDRIVE":         {},
		"HOMEPATH":          {},
		"APPDATA":           {},
		"LOCALAPPDATA":      {},
		"TEMP":              {},
		"TMP":               {},
		"PROGRAMDATA":       {},
		"PROGRAMFILES":      {},
		"PROGRAMFILES(X86)": {},
		"SYSTEMROOT":        {},
		"WINDIR":            {},
		"PUBLIC":            {},
	}
)

func isURL(s string) bool {
	s = strings.ToLower(s)
	return strings.HasPrefix(s, "http://") || strings.HasPrefix(s, "https://") || strings.HasPrefix(s, "file://")
}

// lookupPathVariableは、許可リストにある指定名の環境変数だけを参照する。
// 変数名はWindowsと同様に大文字・小文字を区別しない。
func lookupPathVariable(name string) (string, bool) {
	name = strings.ToUpper(name)
	if _, ok := allowedPathVariables[name]; !ok {
		return "", false
	}

	value, ok := os.LookupEnv(name)
	return value, ok && value != ""
}

// expandPathVariablesは%VAR%、$VAR、${VAR}、先頭の~を展開する。
// 先頭の~はos.UserHomeDirで解決する。
// 未設定、許可リスト外、または値が空の変数は入力のまま残す。
// ReplaceAllStringFuncで入力を一度だけ走査し、置換した値はそのまま使う。
// シェルの評価を伴わないパス文字列の置換を行う。
func expandPathVariables(p string) string {
	return pathVariableRegex.ReplaceAllStringFunc(p, func(token string) string {
		var name string
		switch token[0] {
		case '~':
			home, err := os.UserHomeDir()
			if err == nil && home != "" {
				return home + token[1:]
			}
			return token
		case '%':
			name = token[1 : len(token)-1]
		case '$':
			if strings.HasPrefix(token, "${") {
				name = token[2 : len(token)-1]
			} else {
				name = token[1:]
			}
		}

		if value, ok := lookupPathVariable(name); ok {
			return value
		}
		return token
	})
}

func formatPath(p string) string {
	p = invalidPathChars.ReplaceAllString(p, "")
	p = strings.TrimSpace(p)
	if isURL(p) {
		return p
	}

	literalPath := normalizeFilePath(p)
	if strings.HasPrefix(p, "!--") {
		return literalPath
	}
	expanded := expandPathVariables(p)
	if expanded == p {
		return literalPath
	}
	// ファイル名やフォルダー名に展開の構文が含まれていても、実在するパスを優先する。
	if _, err := os.Stat(literalPath); err == nil {
		return literalPath
	}
	if isURL(expanded) {
		return ""
	}
	return normalizeFilePath(expanded)
}

func normalizeFilePath(p string) string {
	if strings.Contains(p, ":") && strings.Contains(p, "/") {
		return strings.ReplaceAll(p, "/", "\\")
	}
	if strings.HasPrefix(p, "/") {
		drivePath := msys2PathRegex.ReplaceAllString(p, "$1:/")
		return filepath.FromSlash(drivePath)
	}
	if strings.HasPrefix(p, "\\") {
		return "\\\\" + networkPathRegex.ReplaceAllString(p, "")
	}
	return p
}

func openPath(pathFormatted string) {
	if pathFormatted == "" || strings.HasPrefix(pathFormatted, "!--") {
		return
	}

	pathSuffix := filepath.Ext(pathFormatted)
	var cmd *exec.Cmd
	if !isURL(pathFormatted) {
		if _, err := os.Stat(pathFormatted); err != nil {
			return
		}
		if strings.HasPrefix(pathSuffix, ".xl") {
			if _, err := os.Stat(excelPath); err == nil {
				cmd = exec.Command(excelPath, "/x", pathFormatted)
			}
		} else if strings.HasPrefix(pathSuffix, ".do") {
			if _, err := os.Stat(wordPath); err == nil {
				cmd = exec.Command(wordPath, "/w", pathFormatted)
			}
		}
	}
	if cmd == nil {
		exec.Command("rundll32", "url.dll,FileProtocolHandler", pathFormatted).Start()
	} else {
		cmd.Start()
	}
}

func main() {
	cb, err := clipboard.ReadAll()
	if err != nil {
		return
	}

	lines := strings.SplitSeq(cb, "\n")
	for line := range lines {
		if strings.TrimSpace(line) == "" {
			continue
		}
		openPath(formatPath(line))
	}
}
