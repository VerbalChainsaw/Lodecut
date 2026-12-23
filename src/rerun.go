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
//   - Any other line may be hidden only if the last PASSING run printed it.
//   - Failure lines, the details after them, totals and new lines always show.
//
// The command always executes, and the complete new output is stored first.
const (
	rerunStreamMinimum = 1024 // smaller streams cannot repay the footer
	rerunBlockTokens   = 16   // below this a marker costs as much as the lines
	rerunTotalTokens   = 110  // below this the footer costs as much as the lines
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
	passDotnet  = regexp.MustCompile(`^(Passed .*\S)\s*\[[^\]]*\]$`)
	passInline  = regexp.MustCompile(` ?# time=[0-9.]+ms|,? Time elapsed: [0-9.]+ s`)

	tapNumber = regexp.MustCompile(`^ok \d+`)

	passLine = regexp.MustCompile(`^(?:PASS(?:\s|$)|[✓✔√] |ok \d+\b|ok\s+\S+\s+(?:\(cached\)|[0-9.]+s)|--- PASS: |=== (?:RUN|PAUSE|CONT|NAME)\s|# Subtest: |Passed .*\[[^\]]*\d m?s\]$|(?:\[INFO\] )?Tests run: \d+, Failures: 0, Errors: 0,.* in \S)` +
		`|\.\.\. (?:ok|ignored)$| PASSED(?:\s+\[\s*\d+%\])?$|^\S+\.py [.sx]+(?:\s+\[\s*\d+%\])?$|^[.sx]+\s+\[\s*\d+%\]$`)
	tapDetail = regexp.MustCompile(`^(?:---|\.\.\.|duration_ms:? [0-9.]+|type: '(?:test|suite)')$`)

	totalLine = regexp.MustCompile(`^(?:test result: |TOTAL\s+\d|All files\s*\||(?:Passed|Failed|Skipped|Total)\s*:\s+\d|Tests?(?: Files| Suites| suites)?:? +\S.*\b(?:passed|failed|skipped|total|todo)\b|Snapshots?:? +\d|Time: |[#ℹ] (?:tests|suites|pass|fail|cancelled|skipped|todo) \d|\d+ (?:passing|failing|pending)\b|=+ .* in [0-9.]+s\b.*=+$|\d+ (?:passed|failed|skipped|error|xfailed|xpassed|deselected|warning)\S*.* in [0-9.]+s|Ran \d+ tests? in |OK(?: \(|$)|Passed! |Failed! |Total tests: |BUILD |(?:\[\w+\] )?Tests run: )`)

	// These start a failure section. Its details stay visible until the next
	// unchanged passing line.
	failLine = regexp.MustCompile(`^(?:FAIL|FAILED|FATAL|ERROR|not ok|--- FAIL|panic:|fatal error:|Traceback|E  |● |\[ERROR\]|failures:$|Failed \S|\d+\) |=+ (?:FAILURES|ERRORS) =+)|[✕✗✘✖❯]|\.\.\. (?:FAIL|FAILED|ERROR)$| (?:FAILED|ERROR)(?:\s+\[\s*\d+%\])?$|panicked at `)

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
	fileCount = regexp.MustCompile(`^(\S+\.py) [.sx]+$|^(ok \S+) coverage: .*$|^(.*\S) \(\d+ tests?\b[^)]*\)$`)
	dotsOnly  = regexp.MustCompile(`^[.sx]+$`)

	// Producer lines that read like this adapter's own markers.
	rerunSpoof = regexp.MustCompile(`^\[(?:\d+ unchanged lines|x\d+)\]|^\[RTK rerun`)
)

// Return what a line is and the text used to compare it with earlier runs.
func classifyRerun(line []byte, afterPass bool) (rerunKind, string) {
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
	case failLine.Match(core) && !bytes.Equal(core, []byte("● Console")):
		return rerunFailure, string(core)
	case passLine.Match(core) || afterPass && tapDetail.Match(core):
		core = tapNumber.ReplaceAll(core, []byte("ok"))
		core = tapTime.ReplaceAll(core, nil)
		core = passInline.ReplaceAll(core, nil)
		core = passPercent.ReplaceAll(core, nil)
		core = passVitest.ReplaceAll(core, []byte(")"))
		core = passGo.ReplaceAll(core, []byte("$1"))
		core = passDotnet.ReplaceAll(core, []byte("$1"))
		core = passParens.ReplaceAll(core, nil)
		return rerunPass, prefix + string(bytes.Join(bytes.Fields(core), []byte(" ")))
	case totalLine.Match(core):
		return rerunTotal, string(core)
	}
	text = clockValue.ReplaceAll(text, []byte("<time>"))
	return rerunOther, string(tapTime.ReplaceAll(text, nil))
}

// How often an earlier run printed each line.
type rerunLines struct {
	pass, other map[string]int
	passOrder   []string
}

func indexRerun(raw []byte) rerunLines {
	index := rerunLines{pass: map[string]int{}, other: map[string]int{}}
	afterPass := false
	for len(raw) > 0 {
		line, rest, _ := bytes.Cut(raw, []byte("\n"))
		raw = rest
		kind, text := classifyRerun(line, afterPass)
		afterPass = kind == rerunPass
		switch kind {
		case rerunPass:
			if index.pass[text] == 0 {
				index.passOrder = append(index.passOrder, text)
			}
			index.pass[text]++
		case rerunOther:
			index.other[text]++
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
	err         error

	partial   []byte
	midline   bool // the start of the current line is already visible
	afterPass bool
	seenPass  map[string]int
	hidOther  map[string]int
	failing   bool
	detail    bool   // failing, in a section that holds only details
	header    []byte // hidden line naming the running Go test
	after     int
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
	s := &rerunStream{out: out, seenPass: map[string]int{}, hidOther: map[string]int{},
		lastInput: now, nextProgress: now, wait: rerunFirstProgress}
	s.last, s.green = indexRerun(last), indexRerun(green)
	// Leave complete machine-readable documents alone. "go test" output is also
	// well-formed TSV, so recognized passing lines settle it.
	document := func(raw []byte, index rerunLines) bool {
		return len(index.pass) == 0 && evidenceFormat(raw) != ""
	}
	s.compare = max(len(last), len(green)) >= rerunStreamMinimum && !document(last, s.last) && !document(green, s.green)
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
	kind, text := classifyRerun(line, s.afterPass)
	s.afterPass = kind == rerunPass
	hide := false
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
		known := s.hidOther[text] < s.green.other[text]
		hide = known && !s.failing && s.after == 0
		switch {
		case hide:
			s.hidOther[text]++
		case !known && text != "":
			s.after = rerunContext
		case s.after > 0:
			s.after--
		}
	case rerunFailure:
		s.failing = true
	}
	if visible {
		return
	}
	if hide {
		s.block = append(s.block, rerunLine{line, kind == rerunPass, estimatedTokens(line)})
		return
	}
	keep := 0
	if kind != rerunOther {
		s.header = nil
	}
	if kind == rerunOther || kind == rerunFailure {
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
	if tokens < rerunBlockTokens {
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
		s.emit([]byte(fmt.Sprintf("[%d unchanged lines]\n", cut)))
		s.markers = true
		s.tokens += tokens
		for _, line := range block[:cut] {
			s.hidden = append(s.hidden, line.data)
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
	s.emit(line)
	s.shown = line
}

// The same notation as foldLog.
func (s *rerunStream) flushRepeats() {
	if s.repeats == 1 {
		s.emit(s.shown)
	} else if s.repeats > 1 {
		s.emit([]byte(fmt.Sprintf("[x%d]\n", s.repeats+1)))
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
		len(s.block) == 0 && s.repeats == 0 && (s.midline || len(s.partial) == 0) {
		return
	}
	s.flushBlock(min(1, len(s.block)))
	s.flushRepeats()
	if !s.midline && len(s.partial) > 0 {
		s.emit(s.partial)
		s.midline = true
	}
	s.nextProgress = now.Add(s.wait)
	s.wait = min(2*s.wait, rerunLastProgress)
}

// Finish the view once the command has ended. The footer is written only
// after the complete output has been stored and read back.
func (s *rerunStream) finish(code int, prior int) {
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
	pending := 0
	for _, line := range s.block {
		pending += line.tokens
	}
	if !s.markers && pending < rerunTotalTokens || s.markers && pending < rerunBlockTokens {
		s.flushBlock(len(s.block))
		pending = 0
	}
	if !s.markers && pending == 0 {
		s.flushRepeats()
		return
	}
	id := nativeID(s.raw)
	if !rerunStorable(s.raw) || publishNative(s.raw, id) != nil {
		s.giveBack()
		return
	}
	s.flushBlock(0)
	s.flushRepeats()
	var footer bytes.Buffer
	if !bytes.HasSuffix(s.raw, []byte("\n")) {
		footer.WriteByte('\n')
	}
	fmt.Fprintf(&footer, "[RTK rerun: exit %d, compared run exit %d. Hid %d lines unchanged from earlier runs, ignoring times. New lines, failures and changed totals are shown.]\n",
		code, prior, len(s.hidden))
	footer.Write(s.absent())
	footer.WriteString(recoveryHint(id))
	footer.WriteByte('\n')
	s.emit(footer.Bytes())
}

// Tests that passed last time and did not report a pass now. A crash or a
// deleted file can drop tests without printing a failure for them.
func (s *rerunStream) absent() []byte {
	// A file whose number of tests changed still passed.
	subject := func(text string) string { return fileCount.ReplaceAllString(text, "$1$2$3") }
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
			!strings.HasPrefix(name, "=== ") && !strings.HasPrefix(name, "# Subtest: ") {
			names = append(names, name)
			seen[name] = expected[name]
		}
	}
	if len(names) == 0 {
		return nil
	}
	var out bytes.Buffer
	fmt.Fprintf(&out, "[RTK rerun: passed in the compared run, no pass line now (%d):", len(names))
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
		if !found {
			return nil
		}
		base.found, base.exit = true, entry.Exit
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
		if green, ok := index[passKey]; ok && green.Exit == 0 {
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
	if !known && (!storable || len(raw) < rerunStreamMinimum) {
		return ""
	}
	entry := snapshotEntry{Exit: code, Time: time.Now().UnixNano()}
	if storable && len(raw) >= rerunStreamMinimum {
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

// Say so whenever output is kept and the view does not already show how to
// recall it. Nothing is stored without the reader being told.
func rerunNotice(raw []byte, id string) []byte {
	if id == "" {
		return nil
	}
	notice := "[RTK rerun: output kept so the next run can show only changes. End a command with # raw to keep nothing.]\n" + recoveryHint(id) + "\n"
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

var shownRecall = regexp.MustCompile(`\[full output: [^\n]* recall ([0-9a-f]{32}) --full\]`)

func (h *hintWatch) Write(data []byte) (int, error) {
	h.mu.Lock()
	for _, match := range shownRecall.FindAllSubmatch(data, -1) {
		h.ids[string(match[1])] = true
	}
	h.mu.Unlock()
	return h.Writer.Write(data)
}

// notice tells about a stored copy unless a view already named that copy.
func (h *hintWatch) notice(raw []byte, id string) {
	h.mu.Lock()
	shown := h.ids[id]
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
	return err == nil && info.Mode()&os.ModeCharDevice != 0
}

func runRerun(scope, receipt string, argv []string, stdin io.Reader, stdout, stderr io.Writer) int {
	mode := "Store"
	if verboseUnittest("python " + strings.Join(argv[1:], " ")) {
		mode = "Stderr"
	}
	cmd := exec.Command(argv[0], argv[1:]...)
	key, err := snapshotKey("rerun:"+scope, cmd)
	passKey, passErr := snapshotKey("rerun-pass:"+scope, cmd)
	if err != nil || passErr != nil || recallDisabled() || isConsole(stderr) {
		return runTerminalTapped(mode, "Rerun", receipt, argv, stdin, stdout, stderr, nil)
	}
	base := rerunLoad(key, passKey)
	if !base.found {
		watch := &hintWatch{Writer: stdout, ids: map[string]bool{}}
		tap := &rerunTap{}
		code := runTerminalTapped(mode, "Rerun", receipt, argv, stdin, watch, stderr, tap)
		watch.notice(tap.raw, rerunRemember(key, passKey, false, tap.raw, code, tap.exited && !tap.over))
		return code
	}
	measure := receipt != "" && !hookObservationDisabled()
	view, viewOut := countObserved(stdout, measure)
	watch := &hintWatch{Writer: view, ids: map[string]bool{}}
	out := newRerunStream(watch, base.last, base.pass)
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
	out.finish(code, base.exit)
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
