package main

import (
	"bytes"
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

// Presentations for output that is seen for the first time. Both keep every
// failure, message and test name; the exact original is always recallable.

const (
	echoMinimumLines  = 4
	echoMinimumTokens = 40
	echoCandidates    = 8
	passGroupMinimum  = 4
)

// echoWriter replaces a block of lines that already appeared above, word for
// word, with a reference to it. A broken import, for example, makes some
// runners print the same page of help once per test file.
type echoWriter struct {
	emit   func([]byte)
	lines  [][]byte // visible lines, in order
	first  map[string][]int
	short  map[string]int // how often a line is visible, as quoted
	prior  []byte         // what was visible before, outside lines
	held   [][]byte
	starts []int // where in lines the held block may have appeared before
}

func (w *echoWriter) line(line []byte) {
	if len(w.held) > 0 {
		var still []int
		for _, start := range w.starts {
			if at := start + len(w.held); at < len(w.lines) && bytes.Equal(w.lines[at], line) {
				still = append(still, start)
			}
		}
		if len(still) > 0 {
			w.held, w.starts = append(w.held, line), still
			return
		}
		w.release()
	}
	if places := w.first[string(line)]; len(places) > 0 && len(bytes.TrimSpace(line)) > 0 {
		w.held, w.starts = append(w.held, line), places
		return
	}
	w.show(line)
}

func (w *echoWriter) show(line []byte) {
	if w.first == nil {
		w.first, w.short = map[string][]int{}, map[string]int{}
		for _, line := range bytes.Split(w.prior, []byte("\n")) {
			w.short[shortened(line)]++
		}
	}
	w.short[shortened(line)]++
	if places := w.first[string(line)]; len(places) < echoCandidates {
		w.first[string(line)] = append(places, len(w.lines))
	}
	w.lines = append(w.lines, line)
	w.emit(line)
}

// release writes the held lines, as a reference if that is worthwhile.
func (w *echoWriter) release() {
	held, tokens := w.held, 0
	w.held, w.starts = nil, nil
	for _, line := range held {
		tokens += estimatedTokens(line)
	}
	if len(held) < echoMinimumLines || tokens < echoMinimumTokens {
		for _, line := range held {
			w.show(line)
		}
		return
	}
	// Quote a line that is visible only once, so the block can be found.
	word, quoted := "from", -1
	for i, line := range held {
		if w.short[shortened(line)] == 1 && len(bytes.TrimSpace(line)) > 3 {
			quoted = i
			break
		}
	}
	if quoted < 0 {
		for _, line := range held {
			w.show(line)
		}
		return
	}
	if quoted > 0 {
		word = "with"
	}
	w.mark([]byte(fmt.Sprintf("[same %d lines as above, %s: %s]\n", len(held), word, shortened(held[quoted]))))
}

// shortened is how a reference quotes a line. It must fit one visible line only.
func shortened(line []byte) string {
	text := []rune(strings.TrimSpace(string(ansiCode.ReplaceAll(line, nil))))
	if len(text) > 60 {
		text = append(text[:60:60], '…')
	}
	return string(text)
}

// mark writes a line that later blocks must not be compared with.
func (w *echoWriter) mark(line []byte) {
	w.release()
	w.lines = append(w.lines, nil)
	w.emit(line)
}

var (
	// Everything up to the last separator, the test's own name, and the verdict.
	passParts = regexp.MustCompile(`^(\s*(?:.*(?:::| > | › )|(?:\[INFO\] )?Tests run: .* in (?:[\w$]+\.)*|--- PASS: |\S+ )?)(\S(?:.*?\S)?)(\s+(?:\.\.\. (?:ok|ignored)|PASSED))?$`)
	// test_total (test_cart.CartTest.test_total) ... ok
	unitPass  = regexp.MustCompile(`^(\w+) \(([\w.]+)\.(\w+)\) \.\.\. ok$`)
	mvnStart  = regexp.MustCompile(`^(?:\[INFO\] )?Running (\S+)$`)
	mvnDone   = regexp.MustCompile(` in (\S+)$`)
	specPlace = regexp.MustCompile(`^(\s*✓) +\d+ (.*):\d+:\d+ › `)
	tapPass   = regexp.MustCompile(`^(\s*ok )\d+( - )(.*)$`)
	tapStart  = regexp.MustCompile(`^(\s*)# Subtest: (.*)$`)
	startLine = regexp.MustCompile(`^\s*(?:=== |# Subtest: |(?:\[INFO\] )?Running |Start +\d+: )`)
	pyFile    = regexp.MustCompile(`^\S+\.py [.sx]+(?:\s|$)`)
	tapSlow   = regexp.MustCompile(`duration_ms:? (\d{4,})`)
	goStart   = regexp.MustCompile(`^=== (?:RUN|PAUSE|CONT|NAME)\s+(\S+)$`)
	goDone    = regexp.MustCompile(`^\s*--- PASS: (\S+) `)
	slowPass  = regexp.MustCompile(`[(\[]\s*(?:[1-9]\d*(?:\.\d+)?\s*s|\d+(?:\.\d+)?\s*(?:m|min)|\d{4,}(?:\.\d+)?\s*ms)\b[^()\[\]]*[)\]]\s*$| Passed +[1-9]\d*\.\d+ sec$|Time elapsed: [1-9]\d*(?:\.\d+)? s|[(\[\s:](?:\d+(?:\.\d+)?\s*(?:m|min)|[1-9]\d*(?:\.\d+)?\s*s|\d{4,}(?:\.\d+)?\s*ms)\s*[)\]]?\s*$`)
)

var (
	anyNumber = regexp.MustCompile(`\d+`)
	hasRange  = regexp.MustCompile(`\{\d+\.\.\d+\}`)
	// The last lines of node --test.
	nodeTotal = regexp.MustCompile(`^(ℹ|#) ((?:tests|suites|pass|fail|cancelled|skipped|todo|duration_ms) [\d.]+)\r?\n?$`)
)

// numbered writes three or more names in a row that differ only in one number
// counting up by one as a single name: case {0..39} of the shop.
func numbered(names []string) []string {
	var out []string
	for i := 0; i < len(names); {
		n, short := countUp(names[i:])
		if n < 3 {
			out = append(out, names[i])
			i++
			continue
		}
		out = append(out, short)
		i += n
	}
	return out
}

func countUp(names []string) (int, string) {
	first := names[0]
	if len(names) < 3 || hasRange.MatchString(first) {
		return 1, first
	}
	best, short := 1, first
	for _, at := range anyNumber.FindAllStringIndex(first, 16) {
		from, err := strconv.Atoi(first[at[0]:at[1]])
		if err != nil || strconv.Itoa(from) != first[at[0]:at[1]] || from > 1<<30 {
			continue // 007 would come back as 7
		}
		n := 1
		for n < len(names) && names[n] == first[:at[0]]+strconv.Itoa(from+n)+first[at[1]:] {
			n++
		}
		if n > best {
			best, short = n, fmt.Sprintf("%s{%d..%d}%s", first[:at[0]], from, from+n-1, first[at[1]:])
		}
	}
	return best, short
}

// factorTotals puts the eight totals of node --test on one line.
func factorTotals(lines [][]byte, start int) ([]byte, int) {
	var parts []string
	mark, end := "", start
	for ; end < len(lines); end++ {
		match := nodeTotal.FindSubmatch(lines[end])
		if match == nil || mark != "" && mark != string(match[1]) {
			break
		}
		mark = string(match[1])
		parts = append(parts, string(match[2]))
	}
	if len(parts) < 4 {
		return nil, start
	}
	return []byte(mark + " " + strings.Join(parts, ", ") + "\n"), end
}

const suiteNote = "[under each ✔ suite: its passing tests, marks and times left out]\n"

var (
	suiteStart = regexp.MustCompile(`^(\s*)▶ (\S.*)$`)
	suitePass  = regexp.MustCompile(`^(\s*)✔ (\S.*) \([\d.]+ms\)$`)
)

// factorSuites shortens the suites of node --test in which everything passed.
// The suite's result moves up to where its start was announced.
func factorSuites(lines [][]byte, start int) ([]byte, int) {
	type open struct{ indent, name string }
	var suites []open
	var places []int // the line of each open suite in shown
	var shown, tests []string
	var out bytes.Buffer
	group := func() {
		shown, tests = append(shown, numbered(tests)...), nil
	}
	end := start
	for i := start; i < len(lines); i++ {
		text := strings.TrimRight(string(lines[i]), "\r\n")
		if match := suiteStart.FindStringSubmatch(text); match != nil {
			if len(suites) == 16 {
				break // each start is tried in turn, so keep a scan short
			}
			group()
			suites, places = append(suites, open{match[1], match[2]}), append(places, len(shown))
			shown = append(shown, "")
			continue
		}
		match := suitePass.FindStringSubmatch(text)
		if match == nil || len(suites) == 0 {
			break
		}
		if !slowPass.MatchString(text) {
			text = match[1] + match[2]
		} else {
			group() // keeps its mark and time
		}
		last := len(suites) - 1
		if suites[last] != (open{match[1], match[2]}) {
			if len(match[1]) <= len(suites[last].indent) || strings.HasPrefix(match[2], "✔") {
				break
			}
			tests = append(tests, text)
			continue
		}
		group()
		if !strings.HasPrefix(text, match[1]+"✔ ") {
			text = match[1] + "✔ " + match[2]
		}
		shown[places[last]] = text
		suites, places = suites[:last], places[:last]
		if last == 0 {
			out.WriteString(strings.Join(shown, "\n") + "\n")
			shown, end = nil, i+1
		}
	}
	if end == start || estimatedTokens(bytes.Join(lines[start:end], nil))-estimatedTokens(out.Bytes()) < 24 {
		return nil, start
	}
	// Indented text right after the last suite is not one of its tests.
	if end < len(lines) && len(bytes.TrimSpace(lines[end])) > 0 && strings.TrimLeft(string(lines[end][:1]), " \t") == "" {
		out.WriteString("[end of the passing suite]\n")
	}
	return out.Bytes(), end
}

// factorPasses shortens a run of passing-test lines. Lines that only announce
// a test, or give details of a passing one, are left out. Names that share
// everything else are listed under one heading. A test that took a second or
// more keeps its own line with the time.
func factorPasses(lines [][]byte, start int) ([]byte, int) {
	end, after := start, false
	for end < len(lines) {
		kind, _ := classifyRerun(lines[end], after)
		if kind != rerunPass {
			// Gradle puts an empty line between tests.
			if end > start && end+1 < len(lines) && len(bytes.TrimSpace(lines[end])) == 0 {
				if next, _ := classifyRerun(lines[end+1], false); next == rerunPass {
					end++
					continue
				}
			}
			break
		}
		if end+2 < len(lines) && bytes.Equal(lines[end], lines[end+1]) && bytes.Equal(lines[end], lines[end+2]) {
			break // foldLog counts exact repeats
		}
		after = true
		end++
	}
	if end-start < passGroupMinimum {
		return nil, end
	}
	done := map[string]int{} // where a test reports its pass
	for i, line := range lines[start:end] {
		text := strings.TrimRight(string(line), "\r\n")
		if match := tapPass.FindStringSubmatch(text); match != nil {
			indent, _, _ := strings.Cut(match[1], "ok")
			done[indent+"\x00"+match[3]] = i + 1
		} else if match := goDone.FindStringSubmatch(text); match != nil {
			done[match[1]] = i + 1
		} else if match := mvnDone.FindStringSubmatch(text); match != nil {
			done[match[1]] = i + 1
		}
	}
	var out bytes.Buffer
	// Tests that ran at the same time report in any order, so collect each
	// heading's names from the whole run of passing lines.
	var headings []string
	names := map[string][]string{}
	last := "" // heading of the newest name
	flush := func() {
		// What a test prints can follow its verdict, so the newest verdict must
		// stay the last line.
		tail := ""
		if len(headings) > 1 {
			group := names[last]
			tail = strings.ReplaceAll(last, "NAME", group[len(group)-1]) + "\n"
			names[last] = group[:len(group)-1]
		}
		defer func() { out.WriteString(tail) }()
		for _, heading := range headings {
			if group := names[heading]; len(group) >= passGroupMinimum {
				shown := numbered(group)
				// Keep the newest completed test identity explicit. A numeric range
				// is reversible, but its final endpoint is otherwise not a literal
				// name for a following message or investigation to refer to.
				if shown[len(shown)-1] != group[len(group)-1] {
					shown = append(numbered(group[:len(group)-1]), group[len(group)-1])
				}
				fmt.Fprintf(&out, "[%d passing, each as: %s]\n%s\n", len(group), heading, strings.Join(shown, "\n"))
			} else {
				for _, name := range group {
					out.WriteString(strings.ReplaceAll(heading, "NAME", name) + "\n")
				}
			}
		}
		headings, names = nil, map[string][]string{}
	}
	for i, line := range lines[start:end] {
		text := strings.TrimRight(string(line), "\r\n")
		if trimmed := strings.TrimSpace(text); trimmed == "" || tapDetail.MatchString(trimmed) {
			continue
		}
		if match := tapStart.FindStringSubmatch(text); match != nil && done[match[1]+"\x00"+match[2]] > i {
			continue
		}
		if match := goStart.FindStringSubmatch(text); match != nil && done[match[1]] > i {
			continue
		}
		if match := mvnStart.FindStringSubmatch(text); match != nil && done[match[1]] > i {
			continue
		}
		// The start of a test that did not report here may be one that fails.
		// Rows of dots and file lines stand for several tests.
		if startLine.MatchString(text) || dotsOnly.MatchString(passText(strings.TrimSpace(text))) || pyFile.MatchString(text) {
			flush()
			out.WriteString(text + "\n")
			continue
		}
		slow := slowPass.MatchString(text)
		if tapPass.MatchString(text) {
			// TAP gives the time on one of the next lines.
			for _, detail := range lines[start+i+1 : min(start+i+4, end)] {
				if tapPass.Match(bytes.TrimRight(detail, "\r\n")) {
					break
				}
				if match := tapSlow.FindSubmatch(detail); match != nil {
					slow = true
					text += " # " + string(match[1]) + " ms"
				}
			}
		}
		as, name := "", ""
		if match := tapPass.FindStringSubmatch(text); match != nil {
			as, name = match[1]+"N"+match[2]+"NAME", match[3]
		} else if match := unitPass.FindStringSubmatch(text); match != nil && match[1] == match[3] {
			as, name = "NAME ("+match[2]+".NAME) ... ok", match[1]
		} else if match := passParts.FindStringSubmatch(specPlace.ReplaceAllString(passText(text), "$1 $2 › ")); match != nil {
			as, name = match[1]+"NAME"+match[3], match[2]
		}
		if slow || name == "" || strings.Contains(text, "NAME") {
			flush()
			out.WriteString(text + "\n")
			continue
		}
		if names[as] == nil {
			headings = append(headings, as)
		}
		names[as] = append(names[as], name)
		last = as
	}
	flush()
	if before := estimatedTokens(bytes.Join(lines[start:end], nil)); before-estimatedTokens(out.Bytes()) < 24 {
		return nil, end
	}
	return out.Bytes(), end
}
