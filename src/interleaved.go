package main

import (
	"bytes"
	"fmt"
	"regexp"
)

// Compact exact, interleaved long repeated lines, not their names, values or
// order. Each first occurrence is shown verbatim with an explicit reference;
// a later reference stands for precisely one occurrence of that same line.
// Unlike a semantic summary, every unique line remains visible.
var lineReference = regexp.MustCompile("(?m)^@L[0-9]+(?:[ :]|\\r?$)")

func factorInterleaved(raw []byte) []byte {
	if len(raw) < 2048 || bytes.Count(raw, []byte("\n")) > 65536 ||
		lineReference.Match(raw) || hasFoldMarkers(raw) {
		return nil
	}
	lines := bytes.SplitAfter(raw, []byte("\n"))
	type repeated struct{ count, id int }
	seen := make(map[string]repeated)
	for _, line := range lines {
		// A tiny token count cannot repay the legend/reference overhead.
		if len(line) < 120 {
			continue
		}
		key := string(line)
		item := seen[key]
		item.count++
		seen[key] = item
	}
	many := false
	for line, item := range seen {
		if item.count >= 3 && estimatedTokens([]byte(line)) >= 40 {
			many = true
		} else {
			delete(seen, line)
		}
	}
	if !many {
		return nil
	}
	var out bytes.Buffer
	out.WriteString("[Lodecut exact repeated lines: @L<number>: defines one original line; a bare @L<number> repeats that full line once at its original position. Every unique line is shown.]\n")
	next := 0
	for _, line := range lines {
		item, found := seen[string(line)]
		if !found {
			out.Write(line)
			continue
		}
		if item.id == 0 {
			next++
			item.id = next
			seen[string(line)] = item
			fmt.Fprintf(&out, "@L%d: ", item.id)
			out.Write(line)
		} else {
			fmt.Fprintf(&out, "@L%d\n", item.id)
		}
		if out.Len() >= len(raw) {
			return nil
		}
	}
	return out.Bytes()
}
