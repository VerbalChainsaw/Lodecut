package main

import (
	"bytes"
	"fmt"
	"math"
	"slices"
	"strings"
	"unicode"
)

// recall ID --about "WORDS": the lines that are closest to a few words, for
// when the exact text is not known. Rare words count more than common ones,
// and a line counts together with its neighbors.

const (
	aboutShown   = 12
	aboutContext = 1
	aboutLineMax = 400
	aboutWords   = 16
)

var aboutCommon = map[string]bool{}

func init() {
	for _, word := range strings.Fields("a an and are as at be by can did do does for from had has have how i if in is it its my no not of on or our so than that the their them then there these this to was we what when where which who why will with you your") {
		aboutCommon[word] = true
	}
}

// Words of a text in lower case. Names such as checkoutError and order_id are
// also split, and simple endings are dropped.
func aboutTerms(text string) []string {
	var terms []string
	add := func(word string) {
		if word = strings.ToLower(word); aboutCommon[word] {
			return
		}
		for _, end := range []string{"ing", "ies", "ed", "es", "s"} {
			if len(word) > len(end)+3 && strings.HasSuffix(word, end) {
				word = word[:len(word)-len(end)]
				break
			}
		}
		if word = strings.TrimSuffix(word, "e"); word != "" {
			terms = append(terms, word)
		}
	}
	for _, word := range strings.FieldsFunc(text, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) }) {
		add(word)
		start, runes := 0, []rune(word)
		for i := 1; i <= len(runes); i++ {
			if i == len(runes) && start > 0 || i < len(runes) && unicode.IsUpper(runes[i]) && !unicode.IsUpper(runes[i-1]) {
				add(string(runes[start:i]))
				start = i
			}
		}
	}
	return terms
}

func aboutLines(raw []byte, words string) []byte {
	wanted := map[string]bool{}
	for _, term := range aboutTerms(words) {
		if len(wanted) < aboutWords {
			wanted[term] = true
		}
	}
	lines := bytes.Split(bytes.TrimRight(raw, "\r\n"), []byte("\n"))
	found := make([]map[string]bool, len(lines))
	in := map[string]int{}
	for n, line := range lines {
		for _, term := range aboutTerms(string(ansiCode.ReplaceAll(line, nil))) {
			if wanted[term] && !found[n][term] {
				if found[n] == nil {
					found[n] = map[string]bool{}
				}
				found[n][term] = true
				in[term]++
			}
		}
	}
	if len(in) == 0 {
		return []byte("(no line has any of these words)\n")
	}
	weight := func(term string) float64 { return math.Log(1 + float64(len(lines))/float64(in[term])) }
	score := make([]float64, len(lines))
	var order []int
	for n := range lines {
		if found[n] == nil {
			continue
		}
		near := map[string]bool{}
		for term := range found[n] {
			score[n] += weight(term)
			near[term] = true
		}
		for at := max(0, n-2); at <= min(len(lines)-1, n+2); at++ {
			for term := range found[at] {
				if !near[term] {
					near[term] = true
					score[n] += weight(term) / 3
				}
			}
		}
		// A long line holds many words by chance.
		score[n] /= 1 + float64(len(lines[n]))/2000
		order = append(order, n)
	}
	slices.SortStableFunc(order, func(a, b int) int {
		switch {
		case score[a] > score[b]:
			return -1
		case score[a] < score[b]:
			return 1
		}
		return 0
	})
	best := order[:min(len(order), aboutShown)]
	for i, n := range best {
		if score[n] < score[best[0]]/2 {
			best = best[:i]
			break
		}
	}
	show := map[int]bool{}
	for _, n := range best {
		for at := max(0, n-aboutContext); at <= min(len(lines)-1, n+aboutContext); at++ {
			show[at] = true
		}
	}
	var out strings.Builder
	fmt.Fprintf(&out, "[%d closest of %d lines with these words]\n", len(best), len(order))
	last := -1
	for n, line := range lines {
		if !show[n] {
			continue
		}
		if last >= 0 && n > last+1 {
			out.WriteString("--\n")
		}
		last = n
		text := string(bytes.TrimRight(line, "\r"))
		if len(text) > aboutLineMax {
			text = strings.ToValidUTF8(text[:aboutLineMax], "") + "..."
		}
		fmt.Fprintf(&out, "%d: %s\n", n+1, text)
	}
	return []byte(out.String())
}
