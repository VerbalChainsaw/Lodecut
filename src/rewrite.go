package main

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// Only accept a subset of literal PowerShell syntax. The source string is
// preserved when wrapped. No evaluation, substitution, or token reconstruction.
func quote(s string) string          { return "'" + strings.ReplaceAll(s, "'", "''") + "'" }
func matches(pattern, s string) bool { return regexp.MustCompile("^(" + pattern + ")$").MatchString(s) }
func job(c string) bool {
	const arg = "(?: (?:[a-zA-Z0-9_.][a-zA-Z0-9_./-]*|'[a-zA-Z0-9_.][a-zA-Z0-9_./ -]*'|\"[a-zA-Z0-9_.][a-zA-Z0-9_./ -]*\"|-(?:q|v|vv)|--(?:quiet|verbose|noEmit|runInBand|workspace|all-targets|release|locked|offline|no-build|no-restore)))*"
	if matches("(?:npm|pnpm|yarn|bun) (?:run )?(?:test|build|lint|typecheck|check)|(?:mvn|gradle|gradlew) (?:test|build)|ninja(?: -j [1-9][0-9]{0,2})?|make(?: (?:all|test|build|check))?", c) {
		return true
	}
	return matches("(?:(?:node --test|(?:python3? -m )?(?:pytest|unittest)|cargo (?:test|build|check|clippy)|go (?:test|build|vet)|dotnet (?:test|build)|(?:npx )?(?:tsc|eslint|vitest run|jest)|ruff check|cmake --build|msbuild)"+arg+")", c)
}
func rewrite(input string) string {
	if len(input) > 2048 {
		return ""
	}
	const marker = " # rtk-evidence"
	input = strings.TrimRight(input, " ")
	explicit := strings.HasSuffix(input, marker)
	if explicit {
		input = strings.TrimSuffix(input, marker)
	}
	if strings.ContainsAny(input, "\r\n\t$%#;{}()=*!"+string(rune(96))) {
		return ""
	}
	c := strings.Trim(input, " ")
	if c == "" {
		return ""
	}
	dir := appDir()
	if dir == "" {
		return ""
	}
	git := strings.HasPrefix(c, "git ") && matches("git (?:status|log(?: (?:-[0-9]{1,4}|-n [0-9]{1,4}))?)", c)
	if !git {
		first, _, _ := strings.Cut(c, " ")
		switch first {
		case "npm", "pnpm", "yarn", "bun", "mvn", "gradle", "gradlew", "ninja", "make", "node", "python", "python3", "pytest", "unittest", "cargo", "go", "dotnet", "npx", "tsc", "eslint", "vitest", "jest", "ruff", "cmake", "msbuild":
		default:
			return ""
		}
		if regexp.MustCompile("(?i)secret|passwd|password|token|credential|auth|api[-_]?key|\\.env|json|xml|junit|sarif|watch|reporter|interactive|\\.pem").MatchString(c) {
			return ""
		}
		// A terminal summary may follow one known, non-short-circuiting consumer.
		// Tee sees the original stream. Never rewrite an upstream element in isolation.
		producer, sink, piped := strings.Cut(c, " | ")
		if piped && !matches("Select-Object -Last [1-9][0-9]{0,5}|Tee-Object -FilePath (?:[a-zA-Z0-9_./-]+|'[a-zA-Z0-9_.][a-zA-Z0-9_./ -]*')", sink) {
			return ""
		}
		stages := strings.Split(producer, " && ")
		if len(stages) > 2 || (piped && len(stages) > 1) {
			return ""
		}
		for _, s := range stages {
			if !job(strings.TrimSuffix(s, " 2>&1")) {
				return ""
			}
		}
	}
	required := []string{"auto.ps1", "rtk-codex.exe"}
	for _, name := range required {
		if st, err := os.Stat(filepath.Join(dir, name)); err != nil || !st.Mode().IsRegular() {
			return ""
		}
	}
	bare := !git && !strings.ContainsAny(c, "|&<>")
	if explicit && !bare {
		return ""
	}
	if git {
		return "& " + quote(filepath.Join(dir, "rtk-codex.exe")) + " " + c + "; exit $LASTEXITCODE"
	}
	mode := ""
	if bare {
		mode = " -Structured Store"
		if explicit {
			mode = " -Structured View"
		}
	}
	return "& " + quote(filepath.Join(dir, "auto.ps1")) + mode + " -Command { " + c + "; $rtkResult.Code = if (!$? -and !$LASTEXITCODE) { 1 } else { $LASTEXITCODE } }; exit $LASTEXITCODE"
}
