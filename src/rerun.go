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
//     hidden if they are stack frames of a runtime or an installed package.
//   - Failure lines, totals and new lines always show.
//
// The command always executes, and the complete new output is stored first.
const (
	rerunStreamMinimum = 200 // tokens; a smaller output cannot repay the footer
	rerunBlockTokens   = 16  // below this a marker costs as much as the lines
	rerunFirstTokens   = 130 // the first marker also brings the footer
	rerunContext       = 3
	rerunQuiet         = 2 * time.Second
	rerunSteady        = 10 * time.Second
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
	clockValue = regexp.MustCompile(`^(\s*\[?)(?:\d{4}-\d\d-\d\d[T ])?\d\d:\d\d:\d\d(?:[.,]\d+)?(?:Z|[+-]\d\d:?\d\d)?(\]?\s+\S)`)
	tapTime    = regexp.MustCompile(`duration_ms:? [0-9.]+`)
	tapOnly    = regexp.MustCompile(`^\s*duration_ms:? [0-9.]+$`)

	// Durations and progress, removed from passing lines only and only where a
	// runner prints them. A test may be named "waits 10 ms" or "wait[5ms]".
	passPercent = regexp.MustCompile(`\s*\[\s*\d+%\]$`)
	passParens  = regexp.MustCompile(`\s*\((?:<?\s*\d+(?:\.\d+)?\s*(?:ms|min|s|m|h)\s*)+(?:, [^()]*)?\)$`)
	passVitest  = regexp.MustCompile(`\)\s+\d+(?:\.\d+)?m?s$`)
	passGo      = regexp.MustCompile(`^(ok\s+\S+)\s+(?:\(cached\)|[0-9.]+s)`)
	passDotnet  = regexp.MustCompile(`^(\s*(?:Passed|\(pass\)) .*\S)\s*\[[^\]]*\d m?s\]$|^(\s*\(pass\) .*\S)\s*\[[0-9.]+m?s\]$`)
	passInline  = regexp.MustCompile(` ?# time=[0-9.]+ms|[ .]*Passed +[0-9.]+ sec$|^\d+/\d+ |,? Time elapsed: [0-9.]+ s`)

	// TAP and Playwright number their tests. "ok 200 responses" is a message.
	tapNumber = regexp.MustCompile(`^(ok) +\d+ (- )|^(✓) +\d+ (.* › )`)

	passLine = regexp.MustCompile(`^(?:PASS(?:\s|$)|[✓✔√] |ok \d+(?:\s|$)|ok\s+\S+\s+(?:\(cached\)|[0-9.]+s)|--- PASS: |=== (?:RUN|PAUSE|CONT|NAME)\s|# Subtest: |Passed .*\[[^\]]*\d m?s\]$|\(pass\) |\[INFO\] Running \S+$|Running (?:[\w$]+\.)+[A-Z][\w$]*$|Start +\d+: |\d+/\d+ Test +#\d+: .* Passed +[0-9.]+ sec$|(?:\[INFO\] )?Tests run: \d+, Failures: 0, Errors: 0,.* in \S)` +
		`|^test \S.* \.\.\. ok$|^\w+ \([\w.]+\)(?: .*)? \.\.\. ok$|^\S+\.py::.* PASSED(?:\s+\[\s*\d+%\])?$|^[\w$.]+ > .* PASSED$|^\S+\.py [.sx]+(?:\s+\[\s*\d+%\])?$|^[.sx]+\s+\[\s*\d+%\]$`)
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

	// The only parts of a repeated failure that may be hidden: empty lines,
	// rulers, and stack frames in a runtime or an installed package. A list of
	// what matters would never be complete, because a message can be any text.
	// A path alone proves nothing either: people have folders called vendor,
	// gems and Lib. Numbered lines look like source code, but can be a diff or
	// a table of results; hiding them saved less than one percent.
	noiseLine  = regexp.MustCompile(`^[|│]?$|^[-=~*]{3,}$`)
	noiseFrame = regexp.MustCompile(`^at .*[(\s/\\]node_modules[/\\]|^(?:at .*)?\(?node:[a-z][\w/]*:\d+` +
		`|^at (?:java\.base/|java\.|jdk\.|sun\.|org\.junit\.|org\.gradle\.|org\.apache\.maven\.|System\.|Microsoft\.|Xunit\.|NUnit\.)` +
		`|^File "[^"]*[/\\](?:site-packages|dist-packages|lib[/\\]python3[\d.]*|Python3\d+[/\\]Lib)[/\\]|^\S*[/\\](?:site-packages|dist-packages)[/\\]\S*:\d+: in |^<frozen ` +
		`|^# \S*/gems/[\w.-]+-\d[\w.]*/|^at \S*(?:/rustc/|\.cargo/registry/)`)
	stackFrame = regexp.MustCompile(`^(?:at |File "|# \S+:\d+|<frozen |\S+:\d+: in |\(?node:)`)

	// ESLint and similar tools print a file name on its own line and indent
	// what they found in it.
	pathHeading = regexp.MustCompile(`^(?:[A-Za-z]:)?[./\\][^:]*[/\\][^:/\\]*\.\w+$|^[^\s:]+[/\\][^\s:/\\]*\.\w+$|^[\w.-]+\.(?:[cm]?[jt]sx?|py|vue|svelte|css|scss|go|rs|java|cs|rb|php)$`)

	errorLine   = regexp.MustCompile(`(?i)\berrors?\b|\bfail`)
	warningLine = regexp.MustCompile(`(?i)\bwarn(?:ing)?s?\b|deprecat`)

	// Producer lines that read like this adapter's own markers.
	rerunSpoof = regexp.MustCompile(`^\[(?:\d+ unchanged lines|x\d+)\]|^\[(?:Lodecut|RTK)|^\[same \d+ lines`)
)

// A passing line without its duration and progress.
func passText(text string) string {
	text = tapTime.ReplaceAllString(text, "")
	// The checks say what each expression needs. They matter for long runs.
	if text != "" && text[0] >= '0' && text[0] <= '9' || strings.Contains(text, "time=") || strings.Contains(text, "Passed") || strings.Contains(text, "Time elapsed") {
		text = passInline.ReplaceAllString(text, "")
	}
	if strings.HasSuffix(text, "%]") {
		text = passPercent.ReplaceAllString(text, "")
	}
	if strings.HasSuffix(text, "s") && strings.Contains(text, ")") {
		text = passVitest.ReplaceAllString(text, ")")
	}
	if strings.HasPrefix(text, "ok") {
		text = passGo.ReplaceAllString(text, "$1")
	}
	if strings.HasSuffix(text, "]") {
		text = passDotnet.ReplaceAllString(text, "$1$2")
	}
	if strings.HasSuffix(text, ")") {
		text = passParens.ReplaceAllString(text, "")
	}
	return text
}

var (
	skipLine   = regexp.MustCompile(`(?i)\b(?:skip|skipped|todo|xfail|ignored)\b|^[○↓﹣] `)
	tapSkipped = regexp.MustCompile(`(?i)^ok \d+\b.* # (?:skip|todo)\b`)
	failTimes  = regexp.MustCompile(`\s+\(\d+(?:\.\d+)?\s*(?:ms|s|m)\)|\s+\[(?:<\s*)?\d+(?:\.\d+)?\s*m?s\]|\s+\d+\.\d+ ?s(?:ec)?$`)
	threadID   = regexp.MustCompile(`^(thread '[^']*') \(\d+\) `)
)

// A failure line without its duration, so that the same failure is recognized
// when it takes a little longer.
func failureText(text string) string {
	return failTimes.ReplaceAllString(threadID.ReplaceAllString(text, "$1 "), "")
}

var totalTimes = regexp.MustCompile(`,? estimated .*$|\d+(?:\.\d+)?\s*(?:ms|sec|s|m|min)\b|\d\d:\d\d(?::\d\d)?(?:\.\d+)?|duration_ms:? [0-9.]+`)

// A total without its times.
func totalText(text string) string { return totalTimes.ReplaceAllString(text, "") }

// Return what a line is and the text used to compare it with earlier runs.
func classifyRerun(line []byte, afterPass bool) (rerunKind, string) {
	kind, text, _ := classifyUnder("", line, afterPass)
	return kind, text
}

// rerunPlace is where in the output a line stands: the last test that was
// named, or the last section heading, and the line before. The same text
// somewhere else can mean something else: "total = 107" under another test.
type rerunPlace struct{ anchor, before string }

var sectionLine = regexp.MustCompile(`^={3,} .* ={3,}$`)

func (p *rerunPlace) key(text string) string { return p.anchor + "\x01" + p.before + "\x01" + text }

// textOf is the opposite of key.
func textOf(key string) string {
	if at := strings.LastIndexByte(key, 1); at >= 0 {
		key = key[at+1:]
	}
	return key[strings.IndexByte(key, 0)+1:] // without the file it is under
}

func (p *rerunPlace) next(kind rerunKind, text string) {
	switch {
	case text == "" || kind == rerunTotal:
	case kind == rerunOther && !sectionLine.MatchString(text):
		p.before = text
	case !tapDetail.MatchString(text):
		p.anchor, p.before = passSubject(text), ""
	}
}

// A file whose number of tests changed is still the same file.
func passSubject(text string) string {
	if strings.HasSuffix(text, ")") || strings.Contains(text, ".py ") || strings.Contains(text, "Tests run: ") || strings.Contains(text, " coverage: ") {
		return fileCount.ReplaceAllString(text, "$1$2$3$4")
	}
	return text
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

// Most lines of a repeated run are exactly those of the run before.
var classified = struct {
	sync.Mutex
	lines map[string]lineClass
}{lines: map[string]lineClass{}}

type lineClass struct {
	kind rerunKind
	text string
}

const classifiedMax = 200_000

func classifyLine(line []byte, afterPass bool) (rerunKind, string) {
	classified.Lock()
	defer classified.Unlock()
	key := string(line)
	if key = strings.TrimSuffix(key, "\n"); afterPass {
		key += "\n"
	}
	class, found := classified.lines[key]
	if !found {
		class.kind, class.text = classifyNewLine(line, afterPass)
		if len(line) <= 512 && len(classified.lines) < classifiedMax {
			classified.lines[key] = class
		}
	}
	return class.kind, class.text
}

func classifyNewLine(line []byte, afterPass bool) (rerunKind, string) {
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
		return rerunFailure, failureText(string(core))
	case tapSkipped.Match(core):
		return rerunOther, string(text) // neither passed nor failed
	case bytes.HasSuffix(core, []byte("PASSED")) && text[0] <= ' ':
		// Gradle and pytest start at the margin. Indented, it is a message.
	case passLine.Match(core) || afterPass && tapDetail.Match(core):
		return rerunPass, prefix + strings.Join(strings.Fields(passText(string(tapNumber.ReplaceAll(core, []byte("$1$3 $2$4"))))), " ")
	case totalLine.Match(core):
		return rerunTotal, string(core)
	}
	text = clockValue.ReplaceAll(text, []byte("$1<time>$2"))
	return rerunOther, string(tapOnly.ReplaceAll(text, nil))
}

// How often an earlier run printed each line.
type rerunLines struct {
	pass, other map[string]int
	failures    map[string]int
	totals      map[string]bool
	anchors     map[string]bool // places at which other lines were printed
	passOrder   []string
}

func indexRerun(raw []byte) rerunLines {
	index := rerunLines{pass: map[string]int{}, other: map[string]int{}, failures: map[string]int{}, totals: map[string]bool{}, anchors: map[string]bool{}}
	afterPass, heading := false, ""
	var place rerunPlace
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
			index.other[place.key(text)]++
			index.anchors[place.anchor] = true
		case rerunFailure:
			index.failures[text]++
		case rerunTotal:
			index.totals[totalText(text)] = true
		}
		place.next(kind, text)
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
	place     rerunPlace
	restored  int // hidden lines that the last run lacked, but the last passing one had
	failed    map[string]int
	seenOther map[string]int
	inStack   bool // the previous line belonged to a stack trace
	after     int
	changed   bool   // something was shown that the last run did not print
	reported  []byte // failures shown so far
	skipped   []byte // tests reported as skipped
	warnings  int    // hidden lines that mention a warning
	echo      *echoWriter
	block     []rerunLine
	shown     []byte
	repeats   int
	hidden    [][]byte
	markers   bool
	tokens    int
	gaveBack  bool
	whole     bool // gave back only at the end, so raw is complete

	lastInput    time.Time
	lastShown    time.Time
	nextProgress time.Time
	wait         time.Duration
}

func newRerunStream(out io.Writer, last, green []byte) *rerunStream {
	now := time.Now()
	s := &rerunStream{out: out, failed: map[string]int{}, seenOther: map[string]int{}, seenPass: map[string]int{}, hidOther: map[string]int{},
		lastInput: now, lastShown: now, nextProgress: now, wait: rerunFirstProgress}
	s.last = indexRerun(last)
	if s.green = s.last; !bytes.Equal(last, green) {
		s.green = indexRerun(green)
	}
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
	s.lastShown = time.Now()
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
	if kind == rerunOther {
		defer s.place.next(kind, text)
		text = s.place.key(text)
	} else {
		s.place.next(kind, text)
	}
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
		case !repeated && s.last.anchors[s.place.anchor] && len(core) > 0:
			// The last run got here and printed something else.
			known = false
		case s.hidOther[text] < s.green.other[text] && !s.failing && s.after == 0:
			hide = true
			if !repeated && len(core) > 0 {
				s.restored++
			}
		case repeated && (noiseLine.Match(core) || noiseFrame.Match(core) && s.inStack):
			hide = true // the first frame of a stack always shows
		}
		s.seenOther[text]++
		if pathHeading.Match(core) && len(line) > 0 && line[0] != ' ' {
			s.header = nil
			if hide {
				s.header = line
			}
		}
		switch {
		case hide:
			s.hidOther[text]++
		case !known && len(core) > 0:
			s.after = rerunContext
		case s.after > 0:
			s.after--
		}
	case rerunFailure:
		s.failed[text]++
		known, s.failing = s.failed[text] <= s.last.failures[text], true
	case rerunTotal:
		known = true
		s.changed = s.changed || !s.last.totals[totalText(text)]
	}
	if !hide && !known && len(core) > 0 {
		s.changed = true
	}
	if kind == rerunOther && skipLine.Match(core) && len(s.skipped) < 256*1024 {
		s.skipped = append(append(s.skipped, core...), '\n')
	}
	if kind == rerunFailure && len(s.reported) < 256*1024 {
		s.reported = append(append(s.reported, core...), '\n')
	}
	s.inStack = kind == rerunOther && (stackFrame.Match(core) || s.inStack && (len(core) == 0 || line[0] == ' ' || line[0] == '\t'))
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
			defer func() {
				// Unless it was shown just now as a line before this one.
				for i := len(s.hidden) - 1; i >= 0 && s.header == nil; i-- {
					if &s.hidden[i][0] == &waiting[0] {
						s.header = waiting
					}
				}
			}()
		}
	} else if s.header != nil && kind != rerunOther {
		// A failure line may not say which test was running.
		name := goHeader.ReplaceAllString(strings.TrimSpace(string(s.header)), "")
		if kind != rerunFailure || mentions(core, name) {
			s.header = nil
		}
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
	if tokens < rerunBlockTokens || !s.markers && tokens < rerunFirstTokens {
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
		s.emit([]byte("[Lodecut rerun: comparison stopped. The lines hidden above follow.]\n"))
		for _, line := range s.hidden {
			s.emit(line)
		}
		s.emit([]byte("[Lodecut rerun: end of hidden lines]\n"))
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
	// Output that only repeats known lines would show nothing for as long as
	// it lasts, and a hard stop would then leave no trace of where it was.
	if s.gaveBack || !s.compare || now.Sub(s.lastInput) < rerunQuiet && now.Sub(s.lastShown) < rerunSteady || now.Before(s.nextProgress) ||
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
	s.lastShown = now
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
	if !rerunStorable(s.raw) {
		s.giveBack()
		return
	}
	if publishNative(s.raw, id) != nil {
		raw := s.raw
		s.giveBack()
		s.raw, s.whole = raw, true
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
	if code == exitStopped {
		absent = nil // the rest did not run
	}
	for text, n := range s.last.failures {
		gone += max(0, n-s.failed[text])
	}
	// Compilers and assertions report on lines of their own, so any line that
	// is missing now means that the result is not the same.
	missing := gone > 0
	for text, n := range s.last.other {
		if core := []byte(strings.TrimSpace(textOf(text))); s.seenOther[text] < n && !noiseLine.Match(core) && !noiseFrame.Match(core) {
			missing = true
		}
	}
	gone += goneErrors(s.last.other, s.green.other, s.seenOther)
	same := !base.open && !s.changed && len(absent) == 0 && !missing && s.restored == 0
	outcome := fmt.Sprintf("exit %d, was %d", code, base.exit)
	if base.exit < 0 {
		outcome = fmt.Sprintf("exit %d, result of the last run unknown", code)
	}
	if code < 0 {
		// Claude Code prints the status itself. Only name the last result.
		result := "result unknown"
		if base.exit >= 0 {
			result = fmt.Sprintf("exit %d", base.exit)
		}
		outcome = "last run: " + result
		if same && base.recorded {
			outcome = "same output as the last run (" + result + ")"
		}
	}
	if !base.recorded {
		outcome = "compared with the last passing run"
		if code >= 0 {
			outcome = fmt.Sprintf("exit %d, ", code) + outcome
		}
	} else if code == base.exit && code >= 0 && same {
		outcome = fmt.Sprintf("exit %d, same as before", code)
	}
	if base.open {
		outcome = "the last run did not finish or was not recorded, compared with the one before"
		if code >= 0 {
			outcome = fmt.Sprintf("exit %d, ", code) + outcome
		}
	}
	if code == exitStopped {
		outcome = "stopped before the command ended"
	}
	fmt.Fprintf(&footer, "[Lodecut rerun: %s; %d unchanged lines hidden", outcome, len(s.hidden))
	if s.warnings > 0 {
		fmt.Fprintf(&footer, ", %d mention warnings", s.warnings)
	}
	if s.restored > 0 && base.recorded {
		fmt.Fprintf(&footer, ", %d as in the last passing run, not the last run", s.restored)
	}
	if gone > 0 && code != 0 && code != exitStopped {
		fmt.Fprintf(&footer, ", %d failure lines of the last run are gone", gone)
	}
	if code != 0 && len(s.failed) == 0 && !s.changed && (code > 0 || code == exitUnknown && base.exit != 0) {
		footer.WriteString(", none names a failure")
	}
	footer.WriteString("; times ignored]\n")
	footer.Write(absent)
	footer.WriteString(shortHint(id))
	footer.WriteByte('\n')
	s.emit(footer.Bytes())
}

// goneErrors counts the error lines of the last run that did not come back.
// Fixing the first of two compile errors moves the second one, so this goes by
// the text alone and not by its place. An error whose text changed is not one
// that went away, so any new error text makes the count zero.
func goneErrors(last, green, now map[string]int) (gone int) {
	count := func(lines map[string]int) map[string]int {
		errors := map[string]int{}
		for key, n := range lines {
			if text := textOf(key); errorLine.MatchString(text) && !noiseLine.MatchString(strings.TrimSpace(text)) && !noiseFrame.MatchString(strings.TrimSpace(text)) {
				errors[text] += n
			}
		}
		return errors
	}
	before, passing, after := count(last), count(green), count(now)
	for text, n := range after {
		if n > max(before[text], passing[text]) {
			return 0
		}
	}
	for text, n := range before {
		gone += max(0, n-after[text])
	}
	return gone
}

// Tests that passed last time and did not report a pass now. A crash or a
// deleted file can drop tests without printing a failure for them.
func (s *rerunStream) absent() []byte {
	subject := passSubject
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
			if !mentions(s.reported, testName(name)) {
				names = append(names, name)
			}
			seen[name] = expected[name]
		}
	}
	var out bytes.Buffer
	if lost := s.lostFailures(); len(lost) > 0 {
		fmt.Fprintf(&out, "[Lodecut rerun: failed last time and did not report now (%d): %s]\n", len(lost), strings.Join(lost[:min(len(lost), rerunAbsentMax)], "; "))
	}
	if len(names) == 0 {
		return out.Bytes()
	}
	// After a compile error nothing passes, and a list would only distract.
	if len(names) > rerunAbsentMax && len(names)*2 > len(s.last.passOrder) {
		fmt.Fprintf(&out, "[Lodecut rerun: %d of the %d passing lines of the last run did not appear]\n", len(names), len(s.last.passOrder))
		return out.Bytes()
	}
	fmt.Fprintf(&out, "[Lodecut rerun: no pass line this time (%d):", len(names))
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

// How the runners that name every test word a failure, and a pass.
var failedAs = []struct {
	failed *regexp.Regexp
	pass   string
	style  *regexp.Regexp
}{
	{regexp.MustCompile(`^(\S+\.py::.*) (?:FAILED|ERROR)(?:\s+\[\s*\d+%\])?$`), "$1 PASSED", regexp.MustCompile(`^\S+\.py::.* PASSED$`)},
	{regexp.MustCompile(`^--- FAIL: (\S+)(?: \(.*\))?$`), "--- PASS: $1", regexp.MustCompile(`^--- PASS: `)},
	{regexp.MustCompile(`^test (\S.*) \.\.\. FAILED$`), "test $1 ... ok", regexp.MustCompile(`^test .* \.\.\. ok$`)},
	{regexp.MustCompile(`^(\w+ \([\w.]+\)) \.\.\. (?:FAIL|ERROR)$`), "$1 ... ok", regexp.MustCompile(`^\w+ \([\w.]+\) \.\.\. ok$`)},
	{regexp.MustCompile(`^not ok \d+ - (.*)$`), "ok - $1", regexp.MustCompile(`^ok - `)},
	{regexp.MustCompile(`^\(fail\) (.*)$`), "(pass) $1", regexp.MustCompile(`^\(pass\) `)},
}

// lostFailures names tests that failed last time and that this run, which
// names its tests, does not name at all: deleted, skipped or not reached.
func (s *rerunStream) lostFailures() (names []string) {
	for text := range s.last.failures {
		for _, runner := range failedAs {
			if !runner.failed.MatchString(text) {
				continue
			}
			passed := strings.Join(strings.Fields(passText(runner.failed.ReplaceAllString(text, runner.pass))), " ")
			named := false
			for line := range s.seenPass {
				named = named || runner.style.MatchString(line)
			}
			if name := testName(passed); named && s.seenPass[passed] == 0 && !mentions(s.reported, name) && !mentions(s.skipped, name) {
				if r := []rune(name); len(r) > 160 {
					name = string(r[:160]) + "..."
				}
				names = append(names, name)
			}
		}
	}
	slices.Sort(names)
	return names
}

var verdictWords = regexp.MustCompile(`^(?:--- PASS: |PASS |ok (?:\d+ )?(?:- )?|test |[✓✔√] |\(pass\) |Passed |\[INFO\] )|(?: \.\.\. ok| PASSED)$`)

// The test's own name in a passing line.
func testName(line string) string { return verdictWords.ReplaceAllString(line, "") }

// Whether the text names this test, and not only a longer word.
func mentions(text []byte, name string) bool {
	word := func(c byte) bool {
		return c == '_' || c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z'
	}
	for from := 0; name != ""; {
		at := bytes.Index(text[from:], []byte(name))
		if at < 0 {
			return false
		}
		at += from
		end := at + len(name)
		// "adds" is not mentioned by "adds tax to the total".
		if end+1 < len(text) && text[end] == ' ' && word(text[end+1]) {
			from = at + 1
			continue
		}
		if (at == 0 || !word(text[at-1]) || !word(name[0])) && (end == len(text) || !word(text[end]) || !word(name[len(name)-1])) {
			return true
		}
		from = at + 1
	}
	return false
}

func rerunStorable(raw []byte) bool { return eligibleNative(raw) && !hasFoldMarkers(raw) }

// Earlier output of this command in this session and folder.
type rerunBaseline struct {
	found      bool
	open       bool // a run after that one was not recorded
	recorded   bool // the last run itself is known, not only the last passing one
	exit       int
	last, pass []byte
}

// rerunLoad finds the earlier runs and marks the last one as followed by a run
// that has begun. The mark goes when that run is recorded. If it stays, the
// next run knows that it missed one.
func rerunLoad(key, passKey string) rerunBaseline {
	var base rerunBaseline
	own, other := snapshotIndex{}, snapshotIndex{}
	dir, elsewhere := "", otherStore()
	if info, err := os.Lstat(filepath.Join(storeDir(), "entries", snapshotIndexName)); err == nil && info.Mode().IsRegular() {
		if dir, err = entriesDir(); err != nil {
			dir = ""
		}
	}
	if dir == "" && elsewhere == "" {
		return base
	}
	read := func(from, id string) []byte {
		path := filepath.Join(from, id+".gz")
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
	if elsewhere != "" {
		if index, err := snapshotReadIndex(elsewhere); err == nil {
			snapshotTrim(index, time.Now(), key)
			other = index
		}
		if _, found := other[key]; found && dir == "" {
			dir, _ = entriesDir() // to mark this run
		}
	}
	// The run before may have used the other store: inside or outside a sandbox.
	newest := func(key string) (snapshotEntry, string, bool) {
		mine, found := own[key]
		theirs, there := other[key]
		if there && (!found || theirs.Time > mine.Time) {
			return theirs, elsewhere, true
		}
		return mine, dir, found
	}
	load := func() error {
		entry, from, found := newest(key)
		green, greenFrom, passed := newest(passKey)
		base.found, base.recorded, base.exit, base.open = found || passed, found && (entry.Stdout != "" || !entry.Open), entry.Exit, entry.Open
		base.last = read(from, entry.Stdout)
		if passed && green.Exit == 0 {
			base.pass = read(greenFrom, green.Stdout)
		}
		return nil
	}
	if dir == "" {
		_ = load()
		return base
	}
	_ = withRecallLock(dir, func() error {
		index, err := snapshotReadIndex(dir)
		if err != nil {
			return err
		}
		snapshotTrim(index, time.Now(), key)
		own = index
		_ = load()
		if entry, _, found := newest(key); found {
			entry.Open, entry.Time = true, time.Now().UnixNano()
			own[key] = entry
			saveIndex(dir, own)
		}
		return nil
	})
	return base
}

// saveIndex writes the index, or removes it: an old one would describe a run
// that is no longer the last.
func saveIndex(dir string, index snapshotIndex) {
	if snapshotWriteIndex(dir, index) != nil {
		_ = os.Remove(filepath.Join(dir, snapshotIndexName))
	}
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
		storable = keepNative(raw, entry.Stdout) == nil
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
			labelExit(dir, entry.Stdout, code)
		} else {
			// Not deleted: the other store may hold an older run.
			index[key] = snapshotEntry{Open: true, Time: entry.Time}
		}
		snapshotTrim(index, time.Now(), key)
		saveIndex(dir, index)
		return nil
	})
	if !storable {
		return ""
	}
	return entry.Stdout
}

// A comparison names its stored original by 12 of the 32 digits, which recall
// accepts and which saves tokens on every run.
func shortHint(id string) string { return recoveryHint(id[:12]) }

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
	producing = labelFor(scope, "Codex", "", typedCommand(argv))
	cmd := exec.Command(argv[0], argv[1:]...)
	key, err := snapshotKey("rerun:"+scope, cmd)
	passKey, passErr := snapshotKey("rerun-pass:"+scope, cmd)
	if err != nil || passErr != nil || recallDisabled() || isConsole(stderr) {
		return runTerminalTapped(mode, "Rerun", receipt, argv, stdin, stdout, stderr, nil, nil, "")
	}
	base := rerunLoad(key, passKey)
	// Nothing recorded, or too little to be worth comparing.
	if !newRerunStream(io.Discard, base.last, base.pass).compare {
		tap := &rerunTap{}
		code := runTerminalTapped(mode, "Rerun", receipt, argv, stdin, stdout, stderr, tap, nil, "")
		rerunRemember(key, passKey, base.found, tap.raw, code, tap.exited && !tap.over)
		return code
	}
	measure := receipt != "" && !hookObservationDisabled()
	view, viewOut := countObserved(stdout, measure)
	out := newRerunStream(view, base.last, base.pass)
	out.diagnostics = strings.HasPrefix(scope, rerunCheck)
	feed := newPump(out)
	child, rawOut := countObserved(feed, measure)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = stdin, child, child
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
	leftRunning, producerErr := runChild(cmd)
	_ = feed.Close()
	close(done)
	<-stopped
	code := status(producerErr)
	var exit *exec.ExitError
	exited := producerErr == nil || errors.As(producerErr, &exit)
	if leftRunning {
		out.giveBack()
	}
	out.finish(code, base)
	if leftRunning {
		_, _ = io.WriteString(view, childWaitNotice)
	}
	complete := !leftRunning && exited && out.err == nil
	rerunRemember(key, passKey, true, out.raw, code, !leftRunning && exited && (!out.gaveBack || out.whole))
	observeCompletion(receipt, "Rerun", code, rawOut.bytes(), 0, viewOut.bytes(), 0, complete && completeCounts(rawOut, viewOut))
	if producerErr == nil && out.err != nil {
		return 1
	}
	return code
}
