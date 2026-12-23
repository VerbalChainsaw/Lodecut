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
	{"hf_", always}, {"eyj", always}, {"ya29.", always}, {"sg.", always}, {"whsec_", always}, {"dop_v1_", always}, {"shp", always},
	{"pypi-", always}, {"atatt3", always}, {"age-secret-key-", always},
	{"credential", assigned}, {"passphrase", assigned}, {"key", namedKey}, {"auth", namedKey},
	{"hooks.slack.com/services/", like}, {"/api/webhooks/", like}, {"sig=", like}, {":aa", like}, {"putty-user-key-file", like}, {"identified by", like},
	{"-u", like}, {"-user", like}, {"mysql", like}, {"mariadb", like}, {"sshpass", like}, {"docker login", like}, {"redis-cli", like}, {"sqlcmd", like}, {"plink", like},
}

// The same for what is a secret by its surroundings, in lower case: addresses
// that need no other password, and passwords in a command.
var secretLike = regexp.MustCompile(`hooks\.slack\.com/services/t\w+/\w+/\w{12}|/api/webhooks/\d{10,}/[\w-]{20}|[?&]sig=[\w%+/-]{20}|\b\d{8,10}:aa[\w-]{32}|putty-user-key-file-\d|identified by\s+(?:password\s+)?['"]` +
	`|\bcurl(?:\.exe)?\s(?:[^\n]*\s)?(?:-u|--user|--proxy-user)[ =]?["']?[^\s:"'$/]+:(?:\d*[^\s"'\d$)]\S*)` +
	`|\b(?:mysql\w*|mariadb\S*|sshpass|docker login|plink|sqlcmd)(?:\.exe)?\s(?:[^\n|;&]*\s)?-p\s?["']?(?:[^\s"'$]*[^\s"'$\d:-][^\s"']*|\d{4,}(?:\s|$))` +
	`|\bredis-cli\s(?:[^\n|;&]*\s)?-a\s?["']?[^\s$-]`)

func like(text []byte, at, _ int) bool {
	return secretLike.Match(around(text, at, 400, 320))
}

// Formats that services give their keys, and key files.
var secretPattern = regexp.MustCompile("(?i)" +
	"-----BEGIN [\\w ]*PRIVATE KEY(?: BLOCK)?-----" +
	"|(?:\\bgh[pousr]_|github_pat_|\\bsk-|Bearer )[a-zA-Z0-9_-]{16,}" +
	"|\\b(?:npm_[a-z0-9]{30}|glpat-[\\w-]{16}|xox[a-z]-[\\w-]{10}|AIza[\\w-]{30}|A[KS]IA[A-Z0-9]{16}\\b|[rs]k_(?:live|test)_\\w{16}|hf_[a-z0-9]{30}|eyJ[\\w-]{8,}\\.eyJ[\\w-]{8,}\\." +
	"|ya29\\.[\\w-]{20}|SG\\.[\\w-]{16,}\\.[\\w-]{16}|whsec_\\w{20}|dop_v1_\\w{40}|shp(?:at|ss|ca|pa)_\\w{30}|pypi-[\\w-]{50}|ATATT3[\\w-]{20}|AGE-SECRET-KEY-1\\w{20})")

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
	"hf_": 33, "eyj": 11, "k_live_": 23, "k_test_": 23, "github_pat_": 27, "gh": 20,
	"whsec_": 26, "dop_v1_": 47, "shp": 36, "pypi-": 55, "atatt3": 26, "age-secret-key-": 36}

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
// token::next. An optional quote ends the name in JSON. A cell of a table and
// an XML element are other ways to give a name a value.
func assignment(text []byte, end int) bool {
	at := skipSpace(text, end)
	if at+1 < len(text) && (text[at] == '>' && at == end && text[at+1] > ' ' && text[at+1] != '<' && text[at+1] != '{' || at > end && text[at-1] == '\t' && text[at] > ' ') {
		return true
	}
	if at < len(text) && text[at] == '|' && at > end {
		if at = skipSpace(text, at+1); at < len(text) && text[at] > ' ' && text[at] != '|' {
			return true
		}
	}
	if at < len(text) && (text[at] == '"' || text[at] == '\'') {
		at = skipSpace(text, at+1)
	}
	return at < len(text) && (text[at] == '=' || text[at] == ':' && (at+1 == len(text) || text[at+1] != ':'))
}

func assigned(text []byte, at, end int) bool {
	end += len(nameRest.Find(text[end:min(len(text), end+40)])) // SECRET_KEY, secretKeyBase
	if assignment(text, end) {
		return !parserMessage.Match(around(text, at, 16, 16))
	}
	// The head of a table's last column.
	if rest := around(text, end, 0, 80); len(bytes.TrimRight(rest, " \t\r|")) == 0 {
		if before := bytes.TrimRight(around(text, at, 80, 0), " \t"); bytes.HasSuffix(before, []byte("|")) {
			return true
		}
	}
	// mysql --password hunter2
	return at >= 2 && string(text[at-2:at]) == "--" && end+1 < len(text) && text[end] == ' ' && text[end+1] > ' '
}

var (
	nameRest = regexp.MustCompile(`^(?:[_-]?(?:access|key|value|base|text|data|phrase|\d{1,3}\b))+`)
	// The part before "key" that makes its value a secret, and values that
	// look like keys.
	keyName    = regexp.MustCompile(`(?:encrypt(?:ion)?|signing|master|private|session|deploy|licen[cs]e|jwt|app|auth|client|shared|webhook|hmac|aes|rsa|ssh|storage|service|server|subscription|admin)[_-]?key(?:[_-]data)?$|[_-]auth$|^\s*tls\.key$`)
	anyKeyName = regexp.MustCompile(`[_-]key$`)
	manyDigits = regexp.MustCompile(`\d(?:.*\d){3}`)
	randomKey  = regexp.MustCompile(`^[a-z0-9+/=]{20,}$`)
	keyValue   = regexp.MustCompile(`^["']?\s*(?:=|:|\t|\|)\s*["']?([\w+/=.~-]{16,})`)
)

// ENCRYPTION_KEY=..., client-key-data: ..., X-Auth: ...
func namedKey(text []byte, at, end int) bool {
	if bytes.HasPrefix(text[end:], []byte("-data")) {
		end += 5
	}
	if !assignment(text, end) {
		return false
	}
	value := keyValue.FindSubmatch(text[end:min(len(text), end+120)])
	if value != nil && !keyName.Match(around(text, at, 24, end-at)) {
		// Any other name, such as CACHE_KEY: only if the value looks random.
		return anyKeyName.Match(around(text, at, 2, end-at)) && randomKey.Match(value[1]) && manyDigits.Match(value[1])
	}
	return value != nil && bytes.ContainsAny(value[1], "0123456789") && bytes.ContainsAny(value[1], "abcdefghijklmnopqrstuvwxyz") &&
		!bytes.ContainsAny(value[1][:1], "./")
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
	colon, start := false, 0
	for at := end; at < len(text) && at < end+300; at++ {
		switch c := text[at]; {
		case c == '@':
			return colon && text[at-1] != ':' || !colon && at-end >= 20 // https://TOKEN@host
		case c == ':':
			if !colon {
				start = at + 1
			}
			colon = true
		case c == '/' && colon && len(bytes.Trim(text[start:at], "0123456789")) > 0:
			// Part of the password. After a port it starts the path.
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
	passPattern = regexp.MustCompile(`(?i)(?:[a-z0-9]_(?:pass|pwd)["']?\s*[:=]|\b(?:pass|pwd)=|["'](?:pass|pwd)["']\s*:)\s*["']?([^\s"',;]*)`)
	yamlPass    = regexp.MustCompile(`(?m)^[ \t>+|-]*(?:pass|pwd|Pwd)[ \t]*:[ \t]+["']?([^\s"']{4,})["']?[ \t]*\r?$` + // not "PASS: test.sh"
		`|\s(?:pass|pwd|Pwd)[ \t]*:[ \t]+["']?([^\s"']*(?:[a-zA-Z][^\s"']*\d|\d[^\s"']*[a-zA-Z])[^\s"']*)["']?[ \t]*\r?$`)
	harmlessPass  = regexp.MustCompile(`(?i)^(?:\d*|true|false|ok|yes|no|none|null|/.*|[a-z]:[\\/].*)$`)
	parserMessage = regexp.MustCompile(`\b(?:unexpected|invalid|missing|expected) token`)
)

func hasSecret(raw []byte) bool {
	if bytes.IndexByte(raw, 0x1b) >= 0 {
		raw = ansiCode.ReplaceAll(raw, nil) // "PASSWORD<color>=" is a password too
	}
	if bytes.Contains(raw, []byte("pass:")) || bytes.Contains(raw, []byte("wd:")) || bytes.Contains(raw, []byte("pass :")) {
		for _, match := range yamlPass.FindAllSubmatch(raw, -1) {
			if value := bytes.Join(match[1:], nil); !harmlessPass.Match(value) {
				return true
			}
		}
	}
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
