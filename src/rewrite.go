package main

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// Only accept a subset of literal PowerShell syntax. The source string is
// preserved when wrapped. No evaluation, substitution, or token reconstruction.
func quote(s string) string {
	return "'" + strings.NewReplacer("'", "''", "‘", "‘‘", "’", "’’", "‚", "‚‚", "‛", "‛‛").Replace(s) + "'"
}
func matches(pattern, s string) bool { return regexp.MustCompile("^(" + pattern + ")$").MatchString(s) }
func job(c string) bool {
	const arg = "(?: (?:[a-zA-Z0-9_.][a-zA-Z0-9_./-]*|'[a-zA-Z0-9_.][a-zA-Z0-9_./ -]*'|\"[a-zA-Z0-9_.][a-zA-Z0-9_./ -]*\"|-(?:q|v|vv)|--(?:quiet|verbose|noEmit|runInBand|workspace|all-targets|release|locked|offline|no-build|no-restore)))*"
	if matches("(?:npm|pnpm|yarn|bun) (?:run )?(?:test|build|lint|typecheck|check)|(?:mvn|gradle|gradlew) (?:test|build)|ninja(?: -j [1-9][0-9]{0,2})?|make(?: (?:all|test|build|check))?", c) {
		return true
	}
	return matches("(?:(?:node --test|(?:python3? -m )?(?:pytest|unittest)|python3? -B -m unittest|cargo (?:test|build|check|clippy)|go (?:test|build|vet)|dotnet (?:test|build)|(?:npx )?(?:tsc|eslint|vitest run|jest)|ruff check|cmake --build|msbuild)"+arg+")", c)
}

// Commands whose job is to run tests. A repeat in the same session shows only
// what differs from earlier runs.
func testCommand(c string) bool {
	return matches("(?:npm|pnpm|yarn|bun) (?:run )?test|(?:mvn|gradle|gradlew) test|make (?:test|check)|(?:node --test|(?:python3? -m )?(?:pytest|unittest)|python3? -B -m unittest|(?:cargo|go|dotnet) test|(?:npx )?(?:vitest run|jest))(?: .*)?", c) || targetedTest(c)
}

// Commands that may handle secrets, produce machine data or never finish.
var privateCommand = regexp.MustCompile("(?i)secret|passwd|password|token|credential|auth|api[-_]?key|\\.env|json|xml|junit|sarif|watch|reporter|interactive|\\.pem")

func rewrite(input, session string) string {
	if len(input) > 2048 {
		return ""
	}
	input = strings.TrimRight(input, " ")
	explicitMode := ""
	for _, choice := range []struct{ marker, mode string }{
		{" # lodecut-evidence", "View"},
		{" # lodecut-stderr", "Stderr"},
		{" # lodecut-pages", "Pages"},
		{" # lodecut-repeat", "Repeat"},
	} {
		rest, chosen := strings.CutSuffix(input, choice.marker)
		if !chosen { // the marker as it was before 1.4.0
			rest, chosen = strings.CutSuffix(input, strings.Replace(choice.marker, "lodecut", "rtk", 1))
		}
		if chosen {
			input = rest
			explicitMode = choice.mode
			break
		}
	}
	if explicitMode == "Repeat" && !validSnapshotSession(session) {
		return ""
	}
	search := explicitMode == "" && searchCommand(input)
	targeted, _ := targetedCommand(strings.TrimSuffix(input, " 2>&1"))
	targeted = targeted && !search
	if !search && !targeted && strings.ContainsAny(input, "\r\n\t$%#;{}()=*!"+string(rune(96))) {
		return ""
	}
	// Both streams already share one pipe, so a final 2>&1 changes nothing. It
	// stays in the wrapped text for commands that the wrapper runs itself.
	c, merge := strings.CutSuffix(strings.Trim(input, " "), " 2>&1")
	if merge && (explicitMode != "" || search || strings.ContainsAny(c, "|&<>") && !targeted) {
		c, merge = c+" 2>&1", false
	}
	if c == "" {
		return ""
	}
	dir := appDir()
	if dir == "" || strings.ContainsAny(dir, "\r\n‘’‚‛“”„‟") {
		return ""
	}
	git := strings.HasPrefix(c, "git ") && matches("git (?:status|log(?: (?:-[0-9]{1,4}|-n [0-9]{1,4}))?)", c)
	// Explicit comparisons may use the same read-only status command on each
	// poll. Keep the ordinary status grammar unchanged.
	if explicitMode == "Repeat" && matches("git status(?: --short| -s| --porcelain)?", c) {
		git = true
	}
	if !git && !search {
		first, _, _ := strings.Cut(c, " ")
		if targeted {
			first = "npm"
		}
		switch first {
		case "npm", "pnpm", "yarn", "bun", "mvn", "gradle", "gradlew", "ninja", "make", "node", "python", "python3", "pytest", "unittest", "cargo", "go", "dotnet", "npx", "tsc", "eslint", "vitest", "jest", "ruff", "cmake", "msbuild":
		default:
			return ""
		}
		if privateCommand.MatchString(c) {
			return ""
		}
		// A terminal summary may follow one known, non-short-circuiting consumer.
		// Tee sees the original stream. Never rewrite an upstream element in isolation.
		producer, sink, piped := strings.Cut(c, " | ")
		if targeted { // any " | " is inside quotes
			producer, sink, piped = c, "", false
		}
		if piped && !matches("Select-Object -Last [1-9][0-9]{0,5}|Tee-Object -FilePath (?:[a-zA-Z0-9_./-]+|'[a-zA-Z0-9_.][a-zA-Z0-9_./ -]*')", sink) {
			return ""
		}
		stages := strings.Split(producer, " && ")
		if len(stages) > 2 || (piped && len(stages) > 1) {
			return ""
		}
		if targeted {
			stages = nil
		}
		for _, s := range stages {
			// An explicit human evidence request can run a bare literal local
			// script once. Do not extend the automatic command allowlist.
			literalScript := explicitMode != "" && explicitMode != "View" && matches("(?:node|python3?) [a-zA-Z0-9_.][a-zA-Z0-9_./-]*\\.(?:js|cjs|mjs|py)", s)
			if !job(strings.TrimSuffix(s, " 2>&1")) && !literalScript {
				return ""
			}
		}
	}
	required := []string{"auto.ps1", "lodecut.exe"}
	for _, name := range required {
		if st, err := os.Stat(filepath.Join(dir, name)); err != nil || !st.Mode().IsRegular() {
			return ""
		}
	}
	bare := search || (!git || explicitMode == "Repeat") && (targeted || !strings.ContainsAny(c, "|&<>"))
	if explicitMode != "" && !bare {
		return ""
	}
	if git && explicitMode != "Repeat" {
		return "& " + quote(filepath.Join(dir, "auto.ps1")) + " -Structured Git -Command { " + c + "; $lodecutResult.Code = if (!$? -and !$LASTEXITCODE) { 1 } else { $LASTEXITCODE } }; exit $LASTEXITCODE"
	}
	mode := ""
	if bare {
		mode = " -Structured Store"
		if explicitMode != "" {
			mode = " -Structured " + explicitMode
		} else if search {
			mode = " -Structured Search"
		} else if !search && validSnapshotSession(session) && os.Getenv("LODECUT_RERUN_DISABLE") != "1" {
			mode = " -Structured Rerun"
		} else if verboseUnittest(c) {
			mode = " -Structured Stderr"
		}
		if strings.HasSuffix(mode, " Rerun") && !testCommand(c) {
			session = rerunCheck + session
		}
		if strings.HasSuffix(mode, " Repeat") || strings.HasSuffix(mode, " Rerun") {
			mode += " -SnapshotSession " + quote(session)
		}
	}
	if merge {
		c += " 2>&1"
	}
	return "& " + quote(filepath.Join(dir, "auto.ps1")) + mode + " -Command { " + c + "; $lodecutResult.Code = if (!$? -and !$LASTEXITCODE) { 1 } else { $LASTEXITCODE } }; exit $LASTEXITCODE"
}

func verboseUnittest(c string) bool {
	if !strings.HasPrefix(c, "python -m unittest ") && !strings.HasPrefix(c, "python3 -m unittest ") &&
		!strings.HasPrefix(c, "python -B -m unittest ") && !strings.HasPrefix(c, "python3 -B -m unittest ") {
		return false
	}
	for _, arg := range strings.Fields(c) {
		if arg == "-v" || arg == "--verbose" {
			return true
		}
	}
	return false
}
