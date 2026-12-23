package main

import (
	"regexp"
	"slices"
	"strings"
)

// Commands that run some tests instead of all of them, such as
// "go test ./src -run TestLogin" or "pytest tests/test_cart.py::test_total".
//
// The command is later embedded unchanged in a PowerShell script block, so
// every argument must be inert there: a plain word without operators, or a
// quoted string that cannot expand or end early. Each runner has its own list
// of options. An unknown option may change what the output is for, so it
// leaves the whole command alone.
var (
	// No comma (array), @ (splat), ~, & | < > ; ( ) { } $ or backtick.
	plainWord  = regexp.MustCompile(`^[A-Za-z0-9_.][A-Za-z0-9_./:\\\[\]-]*$`)
	optionWord = regexp.MustCompile(`^--?[A-Za-z][A-Za-z-]*$`)
	// PowerShell treats typographic quotes as quotes.
	singleQuoted = regexp.MustCompile(`^'[^'‘’‚‛“”„"\r\n]*'$`)
	doubleQuoted = regexp.MustCompile("^\"[^\"“”„'‘’‚‛$`\r\n]*\"$")
	// A quoted file name. Test names may hold more than this.
	quotedPath = regexp.MustCompile(`^(['"])[A-Za-z0-9_.][A-Za-z0-9_./ :\\\[\]-]*['"]$`)
	testScript = regexp.MustCompile(`^test(?::[A-Za-z0-9_-]+)*$`)
)

type testRunner struct {
	words  []string // how the command starts
	flags  string   // options without a value
	values string   // options followed by, or joined with =, a value
	// A package script takes only file names, after an optional "--".
	// npm's own PowerShell launcher may drop that separator, which changes
	// nothing for names but would hand options to npm instead of the test.
	script bool
	check  bool // a type checker rather than a test
}

const (
	jestFlags    = "-i --runInBand --coverage --verbose --silent --bail --no-coverage"
	jestValues   = "-t --testNamePattern --testPathPattern --testPathPatterns --maxWorkers"
	vitestFlags  = "--coverage --no-coverage --bail"
	vitestValues = "-t --testNamePattern --project"
	pytestFlags  = "-x -q -v -vv -s -ra -rA --lf --ff --last-failed --failed-first --no-header --exitfirst --quiet --verbose"
	pytestValues = "-k -m -n --maxfail --tb --durations"
	unitFlags    = "-v -q -f -b --verbose --quiet --failfast --buffer"
	mochaFlags   = "--bail -b --exit --parallel --recursive"
	playFlags    = "-x --workers --headed --quiet --pass-with-no-tests"
	pyrightFlags = "--warnings --verbose --stats"
)

var testRunners = []testRunner{
	{words: []string{"npm", "test"}, script: true},
	{words: []string{"npm", "run"}, script: true},
	{words: []string{"pnpm", "test"}, script: true},
	{words: []string{"pnpm", "run"}, script: true},
	{words: []string{"yarn", "test"}, script: true},
	{words: []string{"yarn", "run"}, script: true},
	{words: []string{"bun", "test"}, script: true},
	{words: []string{"bun", "run"}, script: true},
	{words: []string{"npx", "jest"}, flags: jestFlags, values: jestValues},
	{words: []string{"jest"}, flags: jestFlags, values: jestValues},
	{words: []string{"npx", "vitest", "run"}, flags: vitestFlags, values: vitestValues},
	{words: []string{"vitest", "run"}, flags: vitestFlags, values: vitestValues},
	{words: []string{"node", "--test"}, flags: "--test-only", values: "--test-name-pattern --test-skip-pattern"},
	{words: []string{"pytest"}, flags: pytestFlags, values: pytestValues},
	{words: []string{"python", "-m", "pytest"}, flags: pytestFlags, values: pytestValues},
	{words: []string{"python3", "-m", "pytest"}, flags: pytestFlags, values: pytestValues},
	{words: []string{"python", "-m", "unittest"}, flags: unitFlags, values: "-k -s -p -t"},
	{words: []string{"python3", "-m", "unittest"}, flags: unitFlags, values: "-k -s -p -t"},
	{words: []string{"npx", "mocha"}, flags: mochaFlags, values: "-g --grep --timeout"},
	{words: []string{"mocha"}, flags: mochaFlags, values: "-g --grep --timeout"},
	{words: []string{"npx", "playwright", "test"}, flags: playFlags, values: "-g --grep --project --workers --retries --timeout"},
	{words: []string{"ctest"}, flags: "--output-on-failure -V --stop-on-failure", values: "--test-dir -R -E -C -j --build-config --timeout"},
	{words: []string{"rspec"}, flags: "--fail-fast --only-failures", values: "-e --example --tag"},
	{words: []string{"bundle", "exec", "rspec"}, flags: "--fail-fast --only-failures", values: "-e --example --tag"},
	{words: []string{"phpunit"}, flags: "--testdox --stop-on-failure", values: "--filter --testsuite --group"},
	{words: []string{"vendor/bin/phpunit"}, flags: "--testdox --stop-on-failure", values: "--filter --testsuite --group"},
	{words: []string{"php", "vendor/bin/phpunit"}, flags: "--testdox --stop-on-failure", values: "--filter --testsuite --group"},
	{words: []string{"mypy"}, flags: "--strict --pretty --show-error-codes", values: "-p -m", check: true},
	{words: []string{"python", "-m", "mypy"}, flags: "--strict --pretty --show-error-codes", values: "-p -m", check: true},
	{words: []string{"python3", "-m", "mypy"}, flags: "--strict --pretty --show-error-codes", values: "-p -m", check: true},
	{words: []string{"pyright"}, flags: pyrightFlags, values: "-p --project --level", check: true},
	{words: []string{"npx", "pyright"}, flags: pyrightFlags, values: "-p --project --level", check: true},
	{words: []string{"go", "test"}, flags: "-v -race -short -failfast -cover", values: "-run -skip -count -timeout -tags -parallel"},
	{words: []string{"cargo", "test"}, flags: "--lib --bins --tests --doc --release --workspace --all-features --locked --offline --quiet -q --no-fail-fast",
		values: "-p --package --test --bin --features"},
	{words: []string{"dotnet", "test"}, flags: "--no-build --no-restore --nologo", values: "--filter -c --configuration -f --framework"},
	{words: []string{"gradle", "test"}, values: "--tests"},
	{words: []string{"gradlew", "test"}, values: "--tests"},
}

// Split on single spaces outside quotes. Anything unusual fails.
func splitWords(command string) ([]string, bool) {
	var words []string
	for len(command) > 0 {
		end := strings.IndexByte(command, ' ')
		if quoteMark := command[0]; quoteMark == '\'' || quoteMark == '"' {
			end = strings.IndexByte(command[1:], quoteMark) + 2
			if end == 1 || end < len(command) && command[end] != ' ' {
				return nil, false
			}
		}
		if end < 0 || end >= len(command) {
			return append(words, command), true
		}
		if end == 0 || end == len(command)-1 {
			return nil, false
		}
		words, command = append(words, command[:end]), command[end+1:]
	}
	return words, len(words) > 0
}

func inertPath(word string) bool {
	return plainWord.MatchString(word) || quotedPath.MatchString(word)
}

func inertValue(word string) bool {
	return plainWord.MatchString(word) || singleQuoted.MatchString(word) || doubleQuoted.MatchString(word)
}

// targetedTest accepts single tests and test files; targetedCommand also
// accepts the type checkers in the table.
func targetedTest(command string) bool {
	covered, check := targetedCommand(command)
	return covered && !check
}

func targetedCommand(command string) (covered, check bool) {
	for _, runner := range testRunners {
		if runner.accepts(command) {
			return true, runner.check
		}
	}
	return false, false
}

func (runner testRunner) accepts(command string) bool {
	words, ok := splitWords(command)
	// PowerShell stops parsing at --%, even when it is quoted.
	if !ok || strings.Contains(command, "--%") {
		return false
	}
	if len(words) < len(runner.words) || strings.Join(words[:len(runner.words)], " ") != strings.Join(runner.words, " ") {
		return false
	}
	rest := words[len(runner.words):]
	if runner.script {
		if runner.words[1] == "run" {
			if len(rest) == 0 || !testScript.MatchString(rest[0]) {
				return false
			}
			rest = rest[1:]
		}
		if len(rest) > 1 && rest[0] == "--" {
			rest = rest[1:]
		}
		for _, word := range rest {
			if !inertPath(word) {
				return false
			}
		}
		return true
	}
	flags, values := strings.Fields(runner.flags), strings.Fields(runner.values)
	for i := 0; i < len(rest); i++ {
		word := rest[i]
		if !strings.HasPrefix(word, "-") {
			if !inertPath(word) {
				return false
			}
			continue
		}
		name, value, joined := strings.Cut(word, "=")
		switch {
		case !optionWord.MatchString(name):
			return false
		case joined:
			// PowerShell splits -name=a.b in two, so allow no dot there.
			if !slices.Contains(values, name) || !plainWord.MatchString(value) || name[1] != '-' && strings.ContainsAny(value, ".:") {
				return false
			}
		case slices.Contains(values, name):
			if i++; i >= len(rest) || !inertValue(rest[i]) {
				return false
			}
		case !slices.Contains(flags, name):
			return false
		}
	}
	return true
}
