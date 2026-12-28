package main

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
)

// Focus is explicit human inspection of completed stdout. Multiple selectors
// are ORed; never infer intent from a command, silently apply to a pipeline,
// or replace a machine record. The original retained output is still authoritative.
type focusQuery struct {
	selectors []func([]byte) bool
	context   int
	private   bool
	compact   bool
}

func parseFocus(args []string) (*focusQuery, []string, error) {
	usage := errors.New("usage: lodecut run --focus --find TEXT [--find TEXT | --grep REGEX ...] [--context 0-20] -- EXECUTABLE [ARGS...]")
	q := &focusQuery{}
	contextSet := false
	for i := 0; i < len(args); i += 2 {
		if args[i] == "--" {
			if i+1 == len(args) || len(q.selectors) == 0 {
				return nil, nil, usage
			}
			return q, args[i+1:], nil
		}
		if i+1 >= len(args) {
			return nil, nil, usage
		}
		value := args[i+1]
		if value == "" || len(value) > 256 {
			return nil, nil, usage
		}
		switch args[i] {
		case "--find":
			needle := []byte(value)
			q.selectors = append(q.selectors, func(line []byte) bool { return bytes.Contains(line, needle) })
		case "--grep":
			pattern, err := regexp.Compile(value)
			if err != nil {
				return nil, nil, fmt.Errorf("invalid focus regex: %w", err)
			}
			q.selectors = append(q.selectors, pattern.Match)
		case "--context":
			n, err := strconv.Atoi(value)
			if contextSet || err != nil || n < 0 || n > 20 {
				return nil, nil, usage
			}
			q.context, contextSet = n, true
		default:
			return nil, nil, usage
		}
		if hasSecret([]byte(value)) {
			q.private = true
		}
	}
	return nil, nil, usage
}

// Pick keeps Focus's literal/regex semantics, while avoiding repeated flags
// and verbose prose. The separator is mandatory; dash-prefixed literal values
// must use --find so a typo never turns into an unintended producer argument.
func parsePick(args []string) (*focusQuery, []string, error) {
	usage := errors.New("usage: lodecut run --pick TEXT [TEXT | --find TEXT | --grep REGEX ...] [--context 0-20] -- EXECUTABLE [ARGS...]")
	var normalized []string
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--":
			q, producer, err := parseFocus(append(normalized, args[i:]...))
			if err != nil {
				if len(normalized) == 0 || i+1 == len(args) {
					return nil, nil, usage
				}
				return nil, nil, err
			}
			q.compact = true
			return q, producer, nil
		case "--find", "--grep", "--context":
			if i+1 >= len(args) {
				return nil, nil, usage
			}
			normalized = append(normalized, args[i], args[i+1])
			i++
		default:
			if strings.HasPrefix(args[i], "-") {
				return nil, nil, usage
			}
			normalized = append(normalized, "--find", args[i])
		}
	}
	return nil, nil, usage
}

// The order of hits is the requested selector order; intersecting selectors
// each count the same matched line. matchCount is the distinct union.
func (q *focusQuery) compactHeader(out *bytes.Buffer, matched, total, prior, omitted int, counts []int) {
	fmt.Fprintf(out, "\n[Pick %d/%d matched; omitted=%d", matched, total, omitted)
	if prior > 0 {
		fmt.Fprintf(out, "; prior=%d", prior)
	}
	if q.context > 0 {
		fmt.Fprintf(out, "; ctx=%d", q.context)
	}
	if len(counts) > 1 {
		out.WriteString("; hits=")
		for i, n := range counts {
			if i > 0 {
				out.WriteByte(',')
			}
			fmt.Fprint(out, n)
		}
		out.WriteString(" (order, overlap)")
	}
	out.WriteString("]\n")
}

// Use a short invocation only if PATH resolves to this very executable.
// Distinct paths (even hardlinks) can imply a different profile store, so
// side-by-side builds or CLI drift must retain the exact executable hint.
// This is a point-in-time check; the caller must retain the same state scope.
func pickRecoveryHint(id string) string {
	self, err := os.Executable()
	if err != nil {
		return recoveryHint(id)
	}
	program := posixQuote(self)
	if runtime.GOOS == "windows" {
		program = "& " + quote(self)
	}
	fallback := "[full output: " + program + " recall " + id + " --full]"
	alias, err := exec.LookPath("lodecut")
	if err != nil || !filepath.IsAbs(alias) {
		return fallback
	}
	same := func(a, b string) bool {
		left, err := os.Stat(a)
		if err != nil {
			return false
		}
		right, err := os.Stat(b)
		return err == nil && os.SameFile(left, right)
	}
	// The runtime's exact physical parent also owns its default store.
	// Comparing spelling alone rejects equivalent Windows paths; comparing
	// only the executable would accept a hardlink in a different store.
	if !same(self, alias) || !same(filepath.Dir(self), filepath.Dir(alias)) {
		return fallback
	}
	return "[full output: lodecut recall " + id + " --full]"
}

// Display all matching lines and their requested neighbors, once in original
// order, if that is profitable. Never silently cap the match set: when the
// result is too broad, unsafe, or not recoverable, show ordinary raw stdout.
func (q *focusQuery) view(raw []byte, previewed int) []byte {
	if len(raw) < 512 || previewed < 0 || previewed > len(raw) || previewed > 0 && raw[previewed-1] != '\n' ||
		!eligibleNative(raw) || structuredOutput(raw) || hasFoldMarkers(raw) || bytes.Count(raw, []byte("\n")) > 65536 {
		return raw
	}
	lines := bytes.SplitAfter(raw, []byte("\n"))
	if len(lines) > 0 && len(lines[len(lines)-1]) == 0 {
		lines = lines[:len(lines)-1]
	}
	prefixLines := bytes.Count(raw[:previewed], []byte("\n"))
	matchCount := 0
	selectorCounts := make([]int, len(q.selectors))
	selected := make([]bool, len(lines))
	for i, line := range lines {
		matched := false
		for j, match := range q.selectors {
			if match(line) {
				selectorCounts[j]++
				matched = true
			}
		}
		if matched {
			matchCount++
			for j := max(0, i-q.context); j <= min(len(lines)-1, i+q.context); j++ {
				selected[j] = true
			}
		}
	}
	trailing := 0
	for i, show := range selected {
		if show && i >= prefixLines {
			trailing++
		}
	}
	omitted := len(lines) - prefixLines - trailing
	if omitted <= 0 {
		return raw
	}
	id := nativeID(raw)
	var out bytes.Buffer
	out.Write(raw[:previewed])
	if q.compact {
		q.compactHeader(&out, matchCount, len(lines), prefixLines, omitted, selectorCounts)
	} else {
		fmt.Fprintf(&out, "\n[Focused stdout: %d matching lines of %d, context %d, %d prior lines already shown, %d selected lines below; %d unselected lines omitted. Complete original retained.]\n", matchCount, len(lines), q.context, prefixLines, trailing, omitted)
		// Give each requested selector an exact result, including absent selectors.
		// Ordinals avoid repeating user patterns and make overlap explicit.
		if len(selectorCounts) > 1 {
			out.WriteString("[Matches per selector (request order, overlaps counted):")
			for i, n := range selectorCounts {
				fmt.Fprintf(&out, " %d=%d", i+1, n)
			}
			out.WriteString("]\n")
		}
		if matchCount == 0 {
			out.WriteString("[No lines matched any requested selector.]\n")
		}
	}
	if q.compact {
		out.WriteString(pickRecoveryHint(id) + "\n")
	} else {
		out.WriteString(recoveryHint(id) + "\n")
	}
	for i, show := range selected {
		if !show || i < prefixLines {
			continue
		}
		if out.Len()+len(lines[i])+32 >= len(raw) {
			return raw
		}
		fmt.Fprintf(&out, "%d: ", i+1)
		out.Write(lines[i])
		if !bytes.HasSuffix(lines[i], []byte("\n")) {
			out.WriteByte('\n')
		}
	}
	before, after := estimatedTokens(raw), estimatedTokens(out.Bytes())
	if out.Len() >= len(raw) || before-after < 24 || after*100 > before*85 {
		return raw
	}
	if err := publishNative(raw, id); err != nil {
		return raw
	}
	return out.Bytes()
}
