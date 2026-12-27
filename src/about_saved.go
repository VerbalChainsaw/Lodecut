package main

import (
	"bytes"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// Search the existing retained-output store, not a second persistent index.
// Rank literal/stemmed word coverage across eligible files; a narrow exact
// --find/--grep remains preferable when the fact is known.
func aboutSaved(files []savedFile, words string, now time.Time) []byte {
	wanted := map[string]bool{}
	for _, word := range aboutTerms(words) {
		if len(wanted) < aboutWords {
			wanted[word] = true
		}
	}
	type hit struct {
		id    string
		line  int
		text  string
		score float64
	}
	best := make([]hit, 0, aboutShown)
	seen := map[string]bool{}
	attempted, completed, partial, failed := 0, 0, 0, 0
	for _, file := range files {
		if time.Since(now) > savedSearchTime {
			break
		}
		attempted++
		var raw []byte
		if err := withRecallLock(file.dir, func() (err error) { raw, err = readNative(filepath.Join(file.dir, file.id+".gz"), file.id); return err }); err != nil {
			failed++
			continue
		}
		finished := true
		for n, line := range bytes.Split(bytes.TrimRight(raw, "\r\n"), []byte("\n")) {
			if n%128 == 0 && time.Since(now) > savedSearchTime {
				finished = false
				break
			}
			cleaned := string(ansiCode.ReplaceAll(line, nil))
			terms := map[string]bool{}
			for _, term := range aboutTerms(cleaned) {
				if wanted[term] {
					terms[term] = true
				}
			}
			if len(terms) == 0 || seen[cleaned] {
				continue
			}
			// More distinct matched query terms dominate sheer phrase length.
			value := float64(len(terms))*10 + float64(len(terms))/(1+float64(len(cleaned))/2000)
			if len(best) == aboutShown && value <= best[len(best)-1].score {
				continue
			}
			seen[cleaned] = true
			at, length := aboutMatchSpan([]byte(cleaned), wanted)
			best = append(best, hit{file.id, n + 1, string(clipEvidenceLine([]byte(cleaned), savedLineMax, at, length)), value})
			slices.SortStableFunc(best, func(a, b hit) int {
				if a.score > b.score {
					return -1
				}
				if a.score < b.score {
					return 1
				}
				return 0
			})
			if len(best) > aboutShown {
				best = best[:aboutShown]
			}
		}
		if finished {
			completed++
		} else {
			partial++
		}
	}
	var out strings.Builder
	fmt.Fprintf(&out, "[%d ranked matching lines from %d fully searched stored outputs; lexical word matches, not semantic inference]\n", len(best), completed)
	for _, h := range best {
		fmt.Fprintf(&out, "recall %s --from %d --lines 1: %s\n", h.id[:12], h.line, h.text)
	}
	if failed > 0 {
		fmt.Fprintf(&out, "[%d entries were unavailable]\n", failed)
	}
	if partial > 0 {
		fmt.Fprintf(&out, "[%d partially searched outputs; results incomplete within the time bound]\n", partial)
	}
	if attempted < len(files) {
		fmt.Fprintf(&out, "[%d older outputs not searched within the time bound]\n", len(files)-attempted)
	}
	if len(best) > 0 {
		out.WriteString("[Use the recall ID and line number for exact context.]\n")
	}
	return []byte(out.String())
}
