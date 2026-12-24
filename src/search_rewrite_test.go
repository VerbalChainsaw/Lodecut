package main

import (
	"strings"
	"testing"
)

func TestSearchCommandGrammar(t *testing.T) {
	for _, command := range []string{
		"rg -n target .",
		"rg --line-number --with-filename --color=never 'a|b' src",
		"rg -nH -g '*.go' 'test_(foo|bar)' 'path with spaces'",
		"rg -n --sort path target .",
		"rg -n --color never -e 'line$' 'C:\\source'",
		"rg -n -F -- '-literal' .",
	} {
		if !searchCommand(command) {
			t.Errorf("expected safe search: %s", command)
		}
	}
	for _, command := range []string{
		"rg target .",
		"rg -n --json target .",
		"rg -n --heading target .",
		"rg -n -C 2 target .",
		"rg -n -o target .",
		"rg -n --files",
		"rg -n --color always target .",
		"rg -n target . > result",
		"rg -n target . | Select-Object -First 1",
		"rg -n 'target'; whoami",
		"rg -n \"$variable\" .",
		"rg -n 'one''two' .",
		"rg -n 'one‚two' .",
		"rg -n \"one„two\" .",
		"rg -n 'target' # raw",
		"rg -n password .",
		"rg -n 'unterminated",
		"rg -n 'target'junk .",
		"rg -n -g",
		"rg -n",
		"rg -n -m not-number target",
	} {
		if searchCommand(command) {
			t.Errorf("unsafe or unsupported search was accepted: %s", command)
		}
	}
}

func TestPosixSearchLiteralColorParity(t *testing.T) {
	const literal = "rg -n -H --color=never needle ."
	rewritten := rewritePOSIX(literal, "test-session")
	if !strings.HasSuffix(rewritten, " terminal Search -- "+literal) {
		t.Fatalf("literal flag did not reach the original native command: %q", rewritten)
	}
	for _, command := range []string{
		"FOO=x rg -n --color=never needle .",
		"rg -n --color=always needle .",
		"rg -n --color=never needle . > out",
		"rg -n --color=never 'pattern|one' .",
	} {
		if actual := rewritePOSIX(command, "test-session"); actual != "" {
			t.Fatalf("wrapped unsupported shell input %q as %q", command, actual)
		}
	}
}
