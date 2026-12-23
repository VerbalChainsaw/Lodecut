package main

import (
	"bytes"
	"regexp"
)

// Output that may hold a secret is never stored. This runs on up to 8 MiB
// while a command is still printing, so each cheap literal hint is followed by
// an equally cheap look at its surroundings. Patterns run only after that.
var secretHints = []struct {
	hint  string
	check func(text []byte, at, end int) bool // lower case; hint is text[at:end]
}{
	{"authorization", assigned}, {"cookie", assigned}, {"password", assigned}, {"passwd", assigned}, {"secret", assigned},
	{"access", keyAssigned}, {"api", keyAssigned}, {"account", keyAssigned}, {"token", assigned},
	{"pass", passAssigned}, {"pwd", passAssigned},
	{"://", addressPassword},
	{"private key", always}, {"gh", githubToken}, {"github_pat_", always}, {"sk-", always}, {"k_live_", always}, {"k_test_", always},
	{"bearer ", always}, {"npm_", always}, {"glpat-", always}, {"xox", always}, {"aiza", always}, {"akia", always}, {"asia", always},
	{"hf_", always}, {"eyj", always},
}

// Formats that services give their keys, and key files.
var secretPattern = regexp.MustCompile("(?i)" +
	"-----BEGIN [\\w ]*PRIVATE KEY(?: BLOCK)?-----" +
	"|(?:\\bgh[pousr]_|github_pat_|\\bsk-|Bearer )[a-zA-Z0-9_-]{16,}" +
	"|\\b(?:npm_[a-z0-9]{30}|glpat-[\\w-]{16}|xox[a-z]-[\\w-]{10}|AIza[\\w-]{30}|A[KS]IA[A-Z0-9]{16}\\b|[rs]k_(?:live|test)_\\w{16}|hf_[a-z0-9]{30}|eyJ[\\w-]{8,}\\.eyJ[\\w-]{8,}\\.)")

// around returns the part of the line near a hint.
func around(text []byte, at, before, after int) []byte {
	start, end := max(0, at-before), min(len(text), at+after)
	if line := bytes.LastIndexByte(text[start:at], '\n'); line >= 0 {
		start += line + 1
	}
	if line := bytes.IndexByte(text[at:end], '\n'); line >= 0 {
		end = at + line
	}
	return text[start:end]
}

// The shortest run of key characters, hint included, that a pattern accepts.
// Most hints are parts of ordinary words, and a pattern costs far more than
// counting.
var secretLength = map[string]int{"sk-": 19, "npm_": 34, "glpat-": 22, "xox": 15, "aiza": 34, "akia": 20, "asia": 20,
	"hf_": 33, "eyj": 11, "k_live_": 23, "k_test_": 23, "github_pat_": 27, "gh": 20}

func always(text []byte, at, end int) bool {
	if least := secretLength[string(text[at:end])]; least > 0 {
		run := at
		for run < len(text) && run < at+least && (text[run] >= 'a' && text[run] <= 'z' || text[run] >= '0' && text[run] <= '9' || text[run] == '_' || text[run] == '-') {
			run++
		}
		if run < at+least {
			return false
		}
	}
	return secretPattern.Match(around(text, at, 64, 320))
}

func skipSpace(text []byte, at int) int {
	for at < len(text) && (text[at] == ' ' || text[at] == '\t') {
		at++
	}
	return at
}

// A name followed by = or : and not by ::, which is a path such as
// token::next. An optional quote ends the name in JSON.
func assignment(text []byte, end int) bool {
	at := skipSpace(text, end)
	if at < len(text) && (text[at] == '"' || text[at] == '\'') {
		at = skipSpace(text, at+1)
	}
	return at < len(text) && (text[at] == '=' || text[at] == ':' && (at+1 == len(text) || text[at+1] != ':'))
}

func assigned(text []byte, at, end int) bool {
	if assignment(text, end) {
		return !parserMessage.Match(around(text, at, 16, 16))
	}
	// mysql --password hunter2
	return at >= 2 && string(text[at-2:at]) == "--" && end+1 < len(text) && text[end] == ' ' && text[end+1] > ' '
}

// access_key, api-key, AccountKey
func keyAssigned(text []byte, _, end int) bool {
	if end < len(text) && (text[end] == '_' || text[end] == '-') {
		end++
	}
	return bytes.HasPrefix(text[end:], []byte("key")) && assignment(text, end+3)
}

func passAssigned(text []byte, at, end int) bool {
	if !assignment(text, end) {
		return false
	}
	for _, match := range passPattern.FindAllSubmatch(around(text, at, 8, 160), -1) {
		if !harmlessPass.Match(match[1]) {
			return true
		}
	}
	return false
}

// scheme://user:password@host
func addressPassword(text []byte, _, end int) bool {
	colon := false
	for at := end; at < len(text) && at < end+300; at++ {
		switch c := text[at]; {
		case c == '@':
			return colon && text[at-1] != ':'
		case c == ':':
			colon = true
		case c <= ' ' || c == '/' || c == '"' || c == '\'':
			return false
		}
	}
	return false
}

func githubToken(text []byte, at, end int) bool {
	return end+1 < len(text) && text[end+1] == '_' && always(text, at, end)
}

// Names such as DB_PASS or MYSQL_PWD. Test runners also print counts and
// flags under such names, and shells print the working folder as PWD.
var (
	passPattern   = regexp.MustCompile(`(?i)(?:[a-z0-9]_(?:pass|pwd)["']?\s*[:=]|\b(?:pass|pwd)=)\s*["']?([^\s"',;]*)`)
	harmlessPass  = regexp.MustCompile(`(?i)^(?:\d*|true|false|ok|yes|no|none|null|/.*|[a-z]:[\\/].*)$`)
	parserMessage = regexp.MustCompile(`\b(?:unexpected|invalid|missing|expected) token`)
)

func hasSecret(raw []byte) bool {
	lower := raw
	if bytes.IndexFunc(raw, func(r rune) bool { return r >= 'A' && r <= 'Z' }) >= 0 {
		lower = make([]byte, len(raw)) // ASCII only, so that offsets stay equal
		for i, c := range raw {
			if c >= 'A' && c <= 'Z' {
				c += 'a' - 'A'
			}
			lower[i] = c
		}
	}
	for _, each := range secretHints {
		hint := []byte(each.hint)
		for from := 0; ; {
			at := bytes.Index(lower[from:], hint)
			if at < 0 {
				break
			}
			at, from = at+from, at+from+len(hint)
			if each.check(lower, at, from) {
				return true
			}
		}
	}
	return false
}
