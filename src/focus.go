package main

import (
	"bytes"
	"errors"
	"fmt"
	"regexp"
	"strconv"
)

// Focus is explicit human inspection of completed stdout. Multiple selectors
// are ORed; never infer intent from a command, silently apply to a pipeline,
// or replace a machine record. The original retained output is still authoritative.
type focusQuery struct {
	selectors []func([]byte) bool
	context   int
	private   bool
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
	out.WriteString(recoveryHint(id) + "\n")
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
