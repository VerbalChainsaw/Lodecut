package main

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"
)

// When a session runs the same test command again, most lines repeat an
// earlier run. Hide those lines and keep everything else, live and in order.
//
// The view must stand on its own, because the earlier run may have been
// compacted out of the model's context:
//   - A passing-test line may be hidden if the last run, or the last passing
//     run, printed it too. Durations are ignored.
//   - Any other line may be hidden if the last PASSING run printed it.
//   - When a failure repeats, details that the last run printed too may be
//     hidden if they are source lines or stack frames in a dependency.
//   - Failure lines, totals and new lines always show.
//
// The command always executes, and the complete new output is stored first.
const (
	rerunStreamMinimum = 200 // tokens; a smaller output cannot repay the footer
	rerunBlockTokens   = 16  // below this a marker costs as much as the lines
	rerunContext       = 3
	rerunQuiet         = 2 * time.Second
	rerunFirstProgress = 10 * time.Second
	rerunLastProgress  = time.Minute
	rerunAbsentMax     = 8
)

type rerunKind int

const (
	rerunOther rerunKind = iota
	rerunPass
	rerunTotal
	rerunFailure
)

var (
	ansiCode   = regexp.MustCompile(`\x1b\[[0-9;?]*[A-Za-z]`)
	clockValue = regexp.MustCompile(`(?:\d{4}-\d\d-\d\d[T ])?\d\d:\d\d:\d\d(?:[.,]\d+)?(?:Z|[+-]\d\d:?\d\d)?`)
	tapTime    = regexp.MustCompile(`duration_ms:? [0-9.]+`)

	// Durations and progress, removed from passing lines only and only where a
	// runner prints them. A test may be named "waits 10 ms" or "wait[5ms]".
	passPercent = regexp.MustCompile(`\s*\[\s*\d+%\]$`)
	passParens  = regexp.MustCompile(`\s*\((?:<?\s*\d+(?:\.\d+)?\s*(?:ms|min|s|m|h)\s*)+(?:, [^()]*)?\)$`)
	passVitest  = regexp.MustCompile(`\)\s+\d+(?:\.\d+)?m?s$`)
	passGo      = regexp.MustCompile(`^(ok\s+\S+)\s+(?:\(cached\)|[0-9.]+s)`)
	passDotnet  = regexp.MustCompile(`^(\s*(?:Passed|\(pass\)) .*\S)\s*\[[^\]]*\d m?s\]$|^(\s*\(pass\) .*\S)\s*\[[0-9.]+m?s\]$`)
	passInline  = regexp.MustCompile(` ?# time=[0-9.]+ms|[ .]*Passed +[0-9.]+ sec$|^\d+/\d+ |,? Time elapsed: [0-9.]+ s`)

	tapNumber = regexp.MustCompile(`^(ok|✓) +\d+ `)

	passLine = regexp.MustCompile(`^(?:PASS(?:\s|$)|[✓✔√] |ok \d+\b|ok\s+\S+\s+(?:\(cached\)|[0-9.]+s)|--- PASS: |=== (?:RUN|PAUSE|CONT|NAME)\s|# Subtest: |Passed .*\[[^\]]*\d m?s\]$|\(pass\) |(?:\[INFO\] )?Running [\w.$]+$|Start +\d+: |\d+/\d+ Test +#\d+: .* Passed +[0-9.]+ sec$|(?:\[INFO\] )?Tests run: \d+, Failures: 0, Errors: 0,.* in \S)` +
		`|\.\.\. (?:ok|ignored)$| PASSED(?:\s+\[\s*\d+%\])?$|^\S+\.py [.sx]+(?:\s+\[\s*\d+%\])?$|^[.sx]+\s+\[\s*\d+%\]$`)
	tapDetail = regexp.MustCompile(`^(?:---|\.\.\.|duration_ms:? [0-9.]+|type: '(?:test|suite)')$`)

	totalLine = regexp.MustCompile(`^(?:test result: |TOTAL\s+\d|All files\s*\||✖ \d+ problems?|Found \d+ |\d+ errors?, |\d+% tests passed|Total Test time|(?:Passed|Failed|Skipped|Total)\s*:\s+\d|Tests?(?: Files| Suites| suites)?:? +\S.*\b(?:passed|failed|skipped|total|todo)\b|Snapshots?:? +\d|Time: |[#ℹ] (?:tests|suites|pass|fail|cancelled|skipped|todo) \d|\d+ (?:passing|failing|pending)\b|=+ .* in [0-9.]+s\b.*=+$|\d+ (?:passed|failed|skipped|error|xfailed|xpassed|deselected|warning)\S*.* in [0-9.]+s|Ran \d+ tests? in |OK(?: \(|$)|Passed! |Failed! |Total tests: |BUILD |(?:\[\w+\] )?Tests run: )`)

	// These start a failure section. Its details stay visible until the next
	// unchanged passing line.
	failLine = regexp.MustCompile(`^(?:FAIL|FAILED|FATAL|ERROR|not ok|\(fail\) |--- FAIL|panic:|fatal error:|Traceback|E  |● |\[ERROR\]|failures:$|Failed \S|\d+\) |=+ (?:FAILURES|ERRORS) =+)|[✕✗✘✖❯]|\*\*\*[A-Z]|FAILED:$|\.\.\. (?:FAIL|FAILED|ERROR)$| (?:FAILED|ERROR)(?:\s+\[\s*\d+%\])?$|panicked at `)

	// From here to the end, or to the next test file or test binary, a runner
	// prints only failure details. Text captured from a test may look like a
	// passing line there.
	detailStart = regexp.MustCompile(`^(?:● |=+ (?:FAILURES|ERRORS) =+|failures:$|\d+ failing\b|Summary of all failing tests)|failing tests:$| Failed (?:Tests|Suites) \d`)
	detailEnd   = regexp.MustCompile(`^(?:PASS |test \S.* \.\.\. (?:ok|ignored)$)`)

	// "go test -v" names the test a message belongs to on an earlier line.
	goHeader = regexp.MustCompile(`^=== (?:RUN|CONT|NAME)\s`)

	// "pnpm -r test" starts every line with the package.
	workspacePrefix = regexp.MustCompile(`^[\w@./-]+ test(?::[\w:-]+)?: ?`)

	// The part of a passing line that names a file, without its test count.
	fileCount = regexp.MustCompile(`^(\S+\.py) [.sx]+$|^(?:\[INFO\] )?Tests run: .* in (\S+)$|^(ok \S+) coverage: .*$|^(.*\S) \(\d+ tests?\b[^)]*\)$`)
	dotsOnly  = regexp.MustCompile(`^[.sx]+$`)

	// The only parts of a repeated failure that may be hidden: numbered source
	// lines, markers under them, rulers, and stack frames in a runtime or a
	// dependency. A list of what matters would never be complete, because a
	// message can be any text.
	noiseLine = regexp.MustCompile(`^>?\s*\d+\s*[|│]|^[|│]?\s*[\^~]*$|^[-=~*]{3,}$` +
		`|(?:node_modules|site-packages|dist-packages|/gems/|/vendor/|\.cargo/registry|/rustc/)[/\\]?.*:\d+` +
		`|\(node:|<frozen |^at (?:java\.base/|java\.|jdk\.|sun\.|org\.junit\.|org\.gradle\.|org\.apache\.maven\.|System\.|Microsoft\.|Xunit\.|NUnit\.)` +
		`|^File "(?:/usr/lib|/usr/local/lib|[A-Za-z]:\\[^"]*\\Lib\\)`)

	// ESLint and similar tools print a file name on its own line and indent
	// what they found in it.
	pathHeading = regexp.MustCompile(`^(?:[A-Za-z]:)?[^\s:][^:]*[/\\][^:/\\]*\.\w+$|^[\w.-]+\.(?:[cm]?[jt]sx?|py|vue|svelte|css|scss|go|rs|java|cs|rb|php)$`)

	errorLine   = regexp.MustCompile(`(?i)\berrors?\b|\bfail`)
	warningLine = regexp.MustCompile(`(?i)\bwarn(?:ing)?s?\b|deprecat`)

	// Producer lines that read like this adapter's own markers.
	rerunSpoof = regexp.MustCompile(`^\[(?:\d+ unchanged lines|x\d+)\]|^\[RTK|^\[same \d+ lines`)
)

// A passing line without its duration and progress.
func passText(text string) string {
	text = tapTime.ReplaceAllString(text, "")
	text = passInline.ReplaceAllString(text, "")
	text = passPercent.ReplaceAllString(text, "")
	text = passVitest.ReplaceAllString(text, ")")
	text = passGo.ReplaceAllString(text, "$1")
	text = passDotnet.ReplaceAllString(text, "$1$2")
	return passParens.ReplaceAllString(text, "")
}

// Return what a line is and the text used to compare it with earlier runs.
func classifyRerun(line []byte, afterPass bool) (rerunKind, string) {
	kind, text, _ := classifyUnder("", line, afterPass)
	return kind, text
}

// classifyUnder also keeps track of the file that indented lines belong to, so
// that a warning that moved to another file is not taken for the same one.
func classifyUnder(heading string, line []byte, afterPass bool) (rerunKind, string, string) {
	kind, text := classifyLine(line, afterPass)
	if kind != rerunOther || text == "" {
		return kind, text, heading
	}
	if text[0] != ' ' && text[0] != '\t' {
		if pathHeading.MatchString(text) {
			heading = text
		} else {
			heading = ""
		}
	} else if heading != "" {
		text = heading + "\x00" + text
	}
	return kind, text, heading
}

func classifyLine(line []byte, afterPass bool) (rerunKind, string) {
	text := bytes.TrimRight(ansiCode.ReplaceAll(line, nil), " \t\r\n")
	core := bytes.TrimSpace(text)
	prefix := ""
	if at := workspacePrefix.FindIndex(core); at != nil {
		prefix, core = string(core[:at[1]]), bytes.TrimSpace(core[at[1]:])
	}
	switch {
	case len(core) == 0:
		return rerunOther, ""
	case len(core) > 4096:
		return rerunOther, string(core)
	case bytes.HasPrefix(core, []byte("✖ ")) && totalLine.Match(core): // ESLint's count
		return rerunTotal, string(core)
	case failLine.Match(core) && !bytes.Equal(core, []byte("● Console")):
		return rerunFailure, string(core)
	case passLine.Match(core) || afterPass && tapDetail.Match(core):
		return rerunPass, prefix + strings.Join(strings.Fields(passText(string(tapNumber.ReplaceAll(core, []byte("$1 "))))), " ")
	case totalLine.Match(core):
		return rerunTotal, string(core)
	}
	text = clockValue.ReplaceAll(text, []byte("<time>"))
	return rerunOther, string(tapTime.ReplaceAll(text, nil))
}

// How often an earlier run printed each line.
type rerunLines struct {
	pass, other map[string]int
	failures    map[string]bool
	passOrder   []string
}

func indexRerun(raw []byte) rerunLines {
	index := rerunLines{pass: map[string]int{}, other: map[string]int{}, failures: map[string]bool{}}
	afterPass, heading := false, ""
	for len(raw) > 0 {
		line, rest, _ := bytes.Cut(raw, []byte("\n"))
		raw = rest
		var kind rerunKind
		var text string
		kind, text, heading = classifyUnder(heading, line, afterPass)
		afterPass = kind == rerunPass
		switch kind {
		case rerunPass:
			if index.pass[text] == 0 {
				index.passOrder = append(index.passOrder, text)
			}
			index.pass[text]++
		case rerunOther:
			index.other[text]++
		case rerunFailure:
			index.failures[text] = true
		}
	}
	return index
}

type rerunLine struct {
	data   []byte
	pass   bool
	tokens int
}

// rerunStream is the writer behind one of the child's streams. New output is
// written as soon as its line is complete, so stopping a hung command loses
// only lines that an earlier run already contained.
type rerunStream struct {
	mu          sync.Mutex
	out         io.Writer
	raw         []byte
	last, green rerunLines
	compare     bool
	diagnostics bool // a build or linter, whose warnings are its result
	err         error

	partial   []byte
	midline   bool // the start of the current line is already visible
	afterPass bool
	seenPass  map[string]int
	hidOther  map[string]int
	failing   bool
	detail    bool   // failing, in a section that holds only details
	header    []byte // hidden line that a later line may need: a Go test or a file
	heading   string // file that indented lines belong to
	failed    map[string]bool
	after     int
	changed   bool   // something was shown that the last run did not print
	reported  []byte // failures and new lines shown so far
	warnings  int    // hidden lines that mention a warning
	echo      *echoWriter
	block     []rerunLine
	shown     []byte
	repeats   int
	hidden    [][]byte
	markers   bool
	tokens    int
	gaveBack  bool

	lastInput    time.Time
	nextProgress time.Time
	wait         time.Duration
}

func newRerunStream(out io.Writer, last, green []byte) *rerunStream {
	now := time.Now()
	s := &rerunStream{out: out, failed: map[string]bool{}, seenPass: map[string]int{}, hidOther: map[string]int{},
		lastInput: now, nextProgress: now, wait: rerunFirstProgress}
	s.last, s.green = indexRerun(last), indexRerun(green)
	// Leave complete machine-readable documents alone. "go test" output is also
	// well-formed TSV, so recognized passing lines settle it.
	document := func(raw []byte, index rerunLines) bool {
		return len(index.pass) == 0 && evidenceFormat(raw) != ""
	}
	s.echo = &echoWriter{emit: s.emit}
	s.compare = max(estimatedTokens(last), estimatedTokens(green)) >= rerunStreamMinimum && !document(last, s.last) && !document(green, s.green)
	return s
}

func (s *rerunStream) emit(data []byte) {
	if s.err != nil || len(data) == 0 {
		return
	}
	n, err := s.out.Write(data)
	if err == nil && n != len(data) {
		err = io.ErrShortWrite
	}
	s.err = err
}

func (s *rerunStream) Write(data []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.lastInput = time.Now()
	if s.gaveBack {
		s.emit(data)
		return len(data), s.err
	}
	if len(s.raw)+len(data) > filterLimit {
		s.giveBack()
		s.emit(data)
		return len(data), s.err
	}
	s.raw = append(s.raw, data...)
	if !s.compare {
		s.emit(data)
		return len(data), s.err
	}
	for rest := data; len(rest) > 0; {
		end := bytes.IndexByte(rest, '\n') + 1
		if end == 0 {
			if s.midline {
				s.emit(rest)
			}
			s.partial = append(s.partial, rest...)
			break
		}
		if s.midline {
			s.emit(rest[:end])
		}
		s.partial = append(s.partial, rest[:end]...)
		rest = rest[end:]
		s.line()
		if s.gaveBack {
			s.emit(rest)
			break
		}
	}
	return len(data), s.err
}

// Decide on the completed line in s.partial.
func (s *rerunStream) line() {
	line, visible := s.partial, s.midline
	s.partial, s.midline = nil, false
	if rerunSpoof.Match(line) {
		if !visible {
			s.partial = line
		}
		s.giveBack()
		return
	}
	var kind rerunKind
	var text string
	kind, text, s.heading = classifyUnder(s.heading, line, s.afterPass)
	s.afterPass = kind == rerunPass
	hide, known := false, false
	core := bytes.TrimSpace(ansiCode.ReplaceAll(line, nil))
	if detailStart.Match(core) && (kind != rerunOther || !bytes.Equal(core, []byte("● Console")) && s.green.other[text] == 0) {
		s.failing, s.detail = true, true
	}
	switch kind {
	case rerunPass:
		s.seenPass[text]++
		hide = s.seenPass[text] <= max(s.last.pass[text], s.green.pass[text]) && (!s.detail || detailEnd.Match(core))
		if hide {
			s.failing, s.detail, s.after = false, false, 0
		}
		s.header = nil
		if hide && goHeader.Match(core) {
			s.header = line
		}
	case rerunOther:
		// Count only hidden lines, so a failure section that repeats common
		// lines does not use up the allowance of later, unchanged output.
		repeated := s.hidOther[text] < s.last.other[text]
		known = repeated || s.hidOther[text] < s.green.other[text]
		switch {
		case s.diagnostics && errorLine.Match(core):
		case s.hidOther[text] < s.green.other[text] && !s.failing && s.after == 0:
			hide = true
		case repeated && noiseLine.Match(core):
			hide = true
		}
		if pathHeading.Match(core) && len(line) > 0 && line[0] != ' ' {
			s.header = nil
			if hide {
				s.header = line
			}
		}
		switch {
		case hide:
			s.hidOther[text]++
		case !known && text != "":
			s.after = rerunContext
		case s.after > 0:
			s.after--
		}
	case rerunFailure:
		known = s.last.failures[text]
		s.failing, s.failed[text] = true, true
	case rerunTotal:
		known = true
	}
	if !hide && !known && len(core) > 0 {
		s.changed = true
	}
	if !hide && kind != rerunPass && (kind == rerunFailure || !known) && len(s.reported) < 256*1024 {
		s.reported = append(append(s.reported, core...), '\n')
	}
	if visible {
		return
	}
	if hide {
		s.block = append(s.block, rerunLine{line, kind == rerunPass, estimatedTokens(line)})
		return
	}
	keep := 0
	if s.header != nil && !goHeader.Match(bytes.TrimSpace(s.header)) {
		// A file name is needed only by the indented lines below it.
		if line[0] != ' ' && line[0] != '\t' {
			waiting := s.header
			s.header = nil
			defer func() { s.header = waiting }()
		}
	} else if kind != rerunOther {
		s.header = nil
	}
	if !known && (kind == rerunOther || kind == rerunFailure) {
		for keep < rerunContext && keep < len(s.block) && !s.block[len(s.block)-1-keep].pass {
			keep++
		}
	}
	s.flushBlock(keep)
	s.show(line)
}

// Replace the pending unchanged lines with a count, except the last few.
func (s *rerunStream) flushBlock(keep int) {
	block, header := s.block, s.header
	s.block, s.header = nil, nil
	count := func(lines []rerunLine) (tokens int) {
		for _, line := range lines {
			tokens += line.tokens
		}
		return tokens
	}
	cut := len(block) - keep
	tokens := count(block[:cut])
	// The first marker also brings the footer, so it must hide more.
	if tokens < rerunBlockTokens || !s.markers && tokens < 3*rerunBlockTokens {
		cut = 0
	}
	if header != nil {
		drop := func(data []byte) bool { return &data[0] == &header[0] }
		at := slices.IndexFunc(block, func(line rerunLine) bool { return drop(line.data) })
		if at >= cut {
			header = nil // it is about to be shown in its own place
		} else if at >= 0 {
			block, cut = slices.Delete(block, at, at+1), cut-1
			tokens = count(block[:cut])
		} else {
			s.hidden = slices.DeleteFunc(s.hidden, drop)
		}
	}
	if cut > 0 {
		s.flushRepeats()
		s.echo.mark([]byte(fmt.Sprintf("[%d unchanged lines]\n", cut)))
		s.markers = true
		s.tokens += tokens
		for _, line := range block[:cut] {
			s.hidden = append(s.hidden, line.data)
			if warningLine.Match(line.data) {
				s.warnings++
			}
		}
	}
	if header != nil {
		s.show(header)
	}
	for _, line := range block[cut:] {
		s.show(line.data)
	}
}

func (s *rerunStream) show(line []byte) {
	if len(line) > 1 && bytes.Equal(line, s.shown) {
		s.repeats++
		return
	}
	s.flushRepeats()
	s.echo.line(ansiCode.ReplaceAll(line, nil))
	s.shown = line
}

// The same notation as foldLog.
func (s *rerunStream) flushRepeats() {
	if s.repeats == 1 {
		s.echo.line(ansiCode.ReplaceAll(s.shown, nil))
	} else if s.repeats > 1 {
		s.echo.mark([]byte(fmt.Sprintf("[x%d]\n", s.repeats+1)))
	}
	s.shown, s.repeats = nil, 0
}

// Stop comparing and print everything that was held or hidden.
func (s *rerunStream) giveBack() {
	if s.gaveBack {
		return
	}
	s.gaveBack = true
	s.flushRepeats()
	s.echo.release()
	for _, line := range s.block {
		s.emit(line.data)
	}
	if len(s.hidden) > 0 {
		s.emit([]byte("[RTK rerun: comparison stopped. The lines hidden above follow.]\n"))
		for _, line := range s.hidden {
			s.emit(line)
		}
		s.emit([]byte("[RTK rerun: end of hidden lines]\n"))
	}
	if !s.midline {
		s.emit(s.partial)
	}
	s.raw, s.block, s.hidden, s.partial = nil, nil, nil, nil
}

// A quiet command may be stuck. Show where it is, at growing intervals so a
// slow but healthy suite does not turn into a stream of progress lines.
func (s *rerunStream) progress(now time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.gaveBack || !s.compare || now.Sub(s.lastInput) < rerunQuiet || now.Before(s.nextProgress) ||
		len(s.block) == 0 && s.repeats == 0 && len(s.echo.held) == 0 && (s.midline || len(s.partial) == 0) {
		return
	}
	s.flushBlock(min(1, len(s.block)))
	s.flushRepeats()
	s.echo.release()
	if !s.midline && len(s.partial) > 0 {
		s.emit(s.partial)
		s.midline = true
	}
	s.nextProgress = now.Add(s.wait)
	s.wait = min(2*s.wait, rerunLastProgress)
}

// Finish the view once the command has ended. The footer is written only
// after the complete output has been stored and read back.
func (s *rerunStream) finish(code int, base rerunBaseline) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.gaveBack || !s.compare {
		return
	}
	if len(s.partial) > 0 {
		s.line()
		if s.gaveBack {
			return
		}
	}
	if s.header != nil && !goHeader.Match(bytes.TrimSpace(s.header)) {
		s.header = nil // no indented line needs it any more
	}
	pending := 0
	for _, line := range s.block {
		pending += line.tokens
	}
	footerTokens := estimatedTokens([]byte(shortHint(nativeID(nil)))) + 60
	if !s.markers && pending < footerTokens || s.markers && pending < rerunBlockTokens {
		s.flushBlock(len(s.block))
		pending = 0
	}
	if !s.markers && pending == 0 {
		s.flushRepeats()
		s.echo.release()
		return
	}
	id := nativeID(s.raw)
	if !rerunStorable(s.raw) || publishNative(s.raw, id) != nil {
		s.giveBack()
		return
	}
	s.flushBlock(0)
	s.flushRepeats()
	s.echo.release()
	var footer bytes.Buffer
	if !bytes.HasSuffix(s.raw, []byte("\n")) {
		footer.WriteByte('\n')
	}
	absent, gone := s.absent(), 0
	for text := range s.last.failures {
		if !s.failed[text] {
			gone++
		}
	}
	outcome := fmt.Sprintf("was %d", base.exit)
	if !base.recorded {
		outcome = "compared with the last passing run"
	} else if code == base.exit && !s.changed && len(absent) == 0 && gone == 0 {
		outcome = "same as before"
	}
	fmt.Fprintf(&footer, "[RTK rerun: exit %d, %s; %d unchanged lines hidden", code, outcome, len(s.hidden))
	if s.warnings > 0 {
		fmt.Fprintf(&footer, ", %d mention warnings", s.warnings)
	}
	if gone > 0 && code != 0 {
		fmt.Fprintf(&footer, ", %d failure lines of the last run are gone", gone)
	}
	footer.WriteString("; times ignored]\n")
	footer.Write(absent)
	footer.WriteString(shortHint(id))
	footer.WriteByte('\n')
	s.emit(footer.Bytes())
}

// Tests that passed last time and did not report a pass now. A crash or a
// deleted file can drop tests without printing a failure for them.
func (s *rerunStream) absent() []byte {
	// A file whose number of tests changed still passed.
	subject := func(text string) string { return fileCount.ReplaceAllString(text, "$1$2$3$4") }
	seen, expected := map[string]int{}, map[string]int{}
	for text, n := range s.seenPass {
		seen[subject(text)] += n
	}
	for text, n := range s.last.pass {
		expected[subject(text)] += n
	}
	var names []string
	for _, text := range s.last.passOrder {
		name := subject(text)
		if seen[name] < expected[name] && name != "" && !dotsOnly.MatchString(name) && !tapDetail.MatchString(name) &&
			!strings.HasPrefix(name, "=== ") && !strings.HasPrefix(name, "# Subtest: ") && !mvnStart.MatchString(name) {
			// No need to repeat a name that a visible failure already gives.
			if fields := strings.Fields(name); !bytes.Contains(s.reported, []byte(fields[len(fields)-1])) {
				names = append(names, name)
			}
			seen[name] = expected[name]
		}
	}
	if len(names) == 0 {
		return nil
	}
	var out bytes.Buffer
	// After a compile error nothing passes, and a list would only distract.
	if len(names) > rerunAbsentMax && len(names)*2 > len(s.last.passOrder) {
		fmt.Fprintf(&out, "[RTK rerun: %d of the %d passing lines of the last run did not appear]\n", len(names), len(s.last.passOrder))
		return out.Bytes()
	}
	fmt.Fprintf(&out, "[RTK rerun: no pass line this time (%d):", len(names))
	for i, name := range names {
		if i == rerunAbsentMax {
			fmt.Fprintf(&out, " and %d more", len(names)-i)
			break
		}
		if i > 0 {
			out.WriteByte(';')
		}
		out.WriteByte(' ')
		if r := []rune(name); len(r) > 160 {
			name = string(r[:160]) + "..."
		}
		out.WriteString(name)
	}
	out.WriteString("]\n")
	return out.Bytes()
}

func rerunStorable(raw []byte) bool { return eligibleNative(raw) && !hasFoldMarkers(raw) }

// Earlier output of this command in this session and folder.
type rerunBaseline struct {
	found      bool
	recorded   bool // the last run itself is known, not only the last passing one
	exit       int
	last, pass []byte
}

func rerunLoad(key, passKey string) rerunBaseline {
	var base rerunBaseline
	root := filepath.Join(recallDir(), "entries")
	if info, err := os.Lstat(filepath.Join(root, snapshotIndexName)); err != nil || !info.Mode().IsRegular() {
		return base
	}
	dir, err := entriesDir()
	if err != nil {
		return base
	}
	_ = withRecallLock(dir, func() error {
		index, err := snapshotReadIndex(dir)
		if err != nil {
			return err
		}
		snapshotTrim(index, time.Now(), key)
		entry, found := index[key]
		green, passed := index[passKey]
		base.found, base.recorded, base.exit = found || passed, found, entry.Exit
		read := func(id string) []byte {
			path := filepath.Join(dir, id+".gz")
			info, err := os.Lstat(path)
			if id == "" || err != nil || !info.Mode().IsRegular() {
				return nil
			}
			// An evicted or damaged entry only means less is hidden.
			raw, err := readNative(path, id)
			if err != nil {
				return nil
			}
			now := time.Now()
			_ = os.Chtimes(path, now, now)
			return raw
		}
		base.last = read(entry.Stdout)
		if passed && green.Exit == 0 {
			base.pass = read(green.Stdout)
		}
		return nil
	})
	return base
}

// Record this run for the next comparison and return its recall ID. Output
// that cannot be kept also removes the previous record, so a later run is
// never compared with something older than the last recorded run.
func rerunRemember(key, passKey string, known bool, raw []byte, code int, complete bool) string {
	storable := complete && rerunStorable(raw)
	enough := estimatedTokens(raw) >= rerunStreamMinimum
	if !known && (!storable || !enough) {
		return ""
	}
	entry := snapshotEntry{Exit: code, Time: time.Now().UnixNano()}
	if storable && enough {
		entry.Stdout = nativeID(raw)
		storable = publishNative(raw, entry.Stdout) == nil
	}
	dir, err := entriesDir()
	if err != nil {
		return ""
	}
	_ = withRecallLock(dir, func() error {
		index, err := snapshotReadIndex(dir)
		if err != nil {
			return err
		}
		if storable {
			index[key] = entry
			if code == 0 {
				index[passKey] = entry
			}
		} else {
			delete(index, key)
		}
		snapshotTrim(index, time.Now(), key)
		return snapshotWriteIndex(dir, index)
	})
	if !storable {
		return ""
	}
	return entry.Stdout
}

// A comparison names its stored original by 12 of the 32 digits, which recall
// accepts and which saves tokens on every run.
func shortHint(id string) string { return recoveryHint(id[:12]) }

// Say so whenever output is kept and the view does not already say it. The
// complete output is right above, so a recall command would only cost tokens.
func rerunNotice(raw []byte, id string) []byte {
	if id == "" {
		return nil
	}
	notice := "[RTK rerun: output kept for comparison]\n"
	if !bytes.HasSuffix(raw, []byte("\n")) {
		notice = "\n" + notice
	}
	return []byte(notice)
}

// Keep a bounded copy of a first run while it is presented as usual.
type rerunTap struct {
	mu     sync.Mutex
	raw    []byte
	over   bool
	exited bool
}

func (t *rerunTap) Write(data []byte) (int, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.over || len(t.raw)+len(data) > filterLimit {
		t.raw, t.over = nil, true
	} else {
		t.raw = append(t.raw, data...)
	}
	return len(data), nil
}

// Notices whether a view already carries a recall command.
type hintWatch struct {
	io.Writer
	mu  sync.Mutex
	ids map[string]bool
}

var shownRecall = regexp.MustCompile(`\[full output: [^\n]* recall ([0-9a-f]{12,32}) --full\]`)

func (h *hintWatch) Write(data []byte) (int, error) {
	h.mu.Lock()
	for _, match := range shownRecall.FindAllSubmatch(data, -1) {
		h.ids[string(match[1][:12])] = true
	}
	h.mu.Unlock()
	return h.Writer.Write(data)
}

// notice tells about a stored copy unless a view already named that copy.
func (h *hintWatch) notice(raw []byte, id string) {
	h.mu.Lock()
	shown := id == "" || h.ids[id[:12]]
	h.mu.Unlock()
	if !shown {
		_, _ = h.Writer.Write(rerunNotice(raw, id))
	}
}

func isConsole(w io.Writer) bool {
	file, ok := w.(*os.File)
	if !ok {
		return false
	}
	info, err := file.Stat()
	if err != nil || info.Mode()&os.ModeCharDevice == 0 {
		return false
	}
	// The null device also counts as a character device.
	null, err := os.Stat(os.DevNull)
	return err != nil || !os.SameFile(info, null)
}

// Commands that run no tests pass a scope starting with this. Their warnings
// and errors are the result, so those always show.
const rerunCheck = "check:"

func runRerun(scope, receipt string, argv []string, stdin io.Reader, stdout, stderr io.Writer) int {
	const mode = "Store"
	cmd := exec.Command(argv[0], argv[1:]...)
	key, err := snapshotKey("rerun:"+scope, cmd)
	passKey, passErr := snapshotKey("rerun-pass:"+scope, cmd)
	if err != nil || passErr != nil || recallDisabled() || isConsole(stderr) {
		return runTerminalTapped(mode, "Rerun", receipt, argv, stdin, stdout, stderr, nil)
	}
	base := rerunLoad(key, passKey)
	// Nothing recorded, or too little to be worth comparing.
	if !newRerunStream(io.Discard, base.last, base.pass).compare {
		watch := &hintWatch{Writer: stdout, ids: map[string]bool{}}
		tap := &rerunTap{}
		code := runTerminalTapped(mode, "Rerun", receipt, argv, stdin, watch, stderr, tap)
		watch.notice(tap.raw, rerunRemember(key, passKey, base.found, tap.raw, code, tap.exited && !tap.over))
		return code
	}
	measure := receipt != "" && !hookObservationDisabled()
	view, viewOut := countObserved(stdout, measure)
	watch := &hintWatch{Writer: view, ids: map[string]bool{}}
	out := newRerunStream(watch, base.last, base.pass)
	out.diagnostics = strings.HasPrefix(scope, rerunCheck)
	feed := newPump(out)
	child, rawOut := countObserved(feed, measure)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = stdin, child, child
	cmd.WaitDelay = childWait
	done, stopped := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(stopped)
		ticker := time.NewTicker(rerunQuiet / 4)
		defer ticker.Stop()
		for {
			select {
			case now := <-ticker.C:
				out.progress(now)
			case <-done:
				return
			}
		}
	}()
	producerErr := cmd.Run()
	_ = feed.Close()
	close(done)
	<-stopped
	leftRunning := errors.Is(producerErr, exec.ErrWaitDelay)
	if leftRunning {
		producerErr = nil
	}
	code := status(producerErr)
	var exit *exec.ExitError
	exited := producerErr == nil || errors.As(producerErr, &exit)
	out.finish(code, base)
	if leftRunning {
		_, _ = io.WriteString(watch, childWaitNotice)
	}
	complete := exited && out.err == nil
	watch.notice(out.raw, rerunRemember(key, passKey, true, out.raw, code, exited && !out.gaveBack))
	observeCompletion(receipt, "Rerun", code, rawOut.bytes(), 0, viewOut.bytes(), 0, complete && completeCounts(rawOut, viewOut))
	if producerErr == nil && !complete {
		return 1
	}
	return code
}
