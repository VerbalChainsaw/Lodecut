package main

import (
	"regexp"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

var searchBare = regexp.MustCompile(`^[A-Za-z0-9_./:\\-]+$`)
var searchSensitive = regexp.MustCompile(`(?i)secret|passwd|password|token|credential|auth|api[-_]?key|\.env|\.pem`)

// Parse only complete literal PowerShell arguments. Quoted regex/glob
// metacharacters are data; shell operators outside quotes, interpolation,
// quote concatenation and control characters fail closed to the original
// command. The native resolver still obtains argv from the PowerShell AST.
func literalSearchArgs(input string) ([]string, bool) {
	if !utf8.ValidString(input) || strings.ContainsAny(input, "\u2018\u2019\u201c\u201d") {
		return nil, false
	}
	args := make([]string, 0, 12)
	for len(input) > 0 {
		input = strings.TrimLeft(input, " ")
		if input == "" {
			break
		}
		if input[0] == '\'' || input[0] == '"' {
			q := input[0]
			i := strings.IndexByte(input[1:], q)
			if i < 0 {
				return nil, false
			}
			i++
			value := input[1:i]
			if value == "" || strings.ContainsRune(value, '`') || q == '"' && strings.ContainsRune(value, '$') {
				return nil, false
			}
			for _, r := range value {
				if unicode.IsControl(r) {
					return nil, false
				}
			}
			if i+1 < len(input) && input[i+1] != ' ' {
				return nil, false
			}
			args = append(args, value)
			input = input[i+1:]
			continue
		}
		token, tail, _ := strings.Cut(input, " ")
		if !searchBare.MatchString(token) && token != "--color=never" {
			return nil, false
		}
		args = append(args, token)
		input = tail
	}
	return args, len(args) >= 3
}

// Narrow human terminal rg grammar. Do not change flags or paths, and
// exclude native heading, machine formats, context/replacement and counts.
// The actual output parser decides whether any path grouping is profitable.
func searchCommand(input string) bool {
	args, ok := literalSearchArgs(input)
	if !ok || args[0] != "rg" && args[0] != "rg.exe" || searchSensitive.MatchString(input) {
		return false
	}
	lineNumber, positional, explicitPattern, endOptions := false, false, false, false
	for i := 1; i < len(args); i++ {
		arg := args[i]
		if endOptions || !strings.HasPrefix(arg, "-") {
			positional = true
			continue
		}
		switch arg {
		case "--":
			endOptions = true
		case "-n", "--line-number", "-nH", "-Hn":
			lineNumber = true
		case "-H", "--with-filename", "--no-heading", "--color=never",
			"-F", "--fixed-strings", "-i", "--ignore-case", "-S", "--smart-case",
			"--hidden", "--no-ignore":
		case "--color":
			i++
			if i == len(args) || args[i] != "never" {
				return false
			}
		case "--sort":
			i++
			if i == len(args) || args[i] != "path" {
				return false
			}
		case "-g", "--glob", "-t", "--type", "-e", "--regexp":
			i++
			if i == len(args) || args[i] == "" {
				return false
			}
			if arg == "-e" || arg == "--regexp" {
				explicitPattern = true
			}
		case "-m", "--max-count", "--max-depth":
			i++
			if i == len(args) {
				return false
			}
			n, err := strconv.Atoi(args[i])
			if err != nil || n < 0 {
				return false
			}
		default:
			return false
		}
	}
	return lineNumber && (positional || explicitPattern)
}
