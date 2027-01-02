package main

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"errors"
	"io"
	"path/filepath"
	"regexp"
	"runtime"
	"time"
	"unicode"
	"unicode/utf8"
)

const (
	filterLimit  = 8 * 1024 * 1024
	previewLimit = 4096
	firstPreview = 750 * time.Millisecond
	nextPreview  = 5 * time.Second
)

// Output is held back so that repeats can be folded, but never for long. A
// command that hangs or is stopped must already have shown what it printed.
var (
	filterQuiet = 2 * time.Second  // no new output for this long
	filterHold  = 10 * time.Second // steady output, oldest held line this old
)

// Lodecut may normalize CRLF to LF. A preview already displayed the original
// newline, so compare complete line text and consume the equivalent newline
// without redisplaying a line.
func previewSuffix(output, prefix []byte) ([]byte, bool) {
	if bytes.HasPrefix(output, prefix) {
		return output[len(prefix):], true
	}
	for len(prefix) > 0 {
		pn, on := bytes.IndexByte(prefix, '\n'), bytes.IndexByte(output, '\n')
		if pn < 0 || on < 0 ||
			!bytes.Equal(bytes.TrimSuffix(prefix[:pn], []byte("\r")), bytes.TrimSuffix(output[:on], []byte("\r"))) {
			return nil, false
		}
		prefix, output = prefix[pn+1:], output[on+1:]
	}
	return output, true
}

// Structured streams can begin after arbitrary shell or package-manager
// preambles. Scan the whole bounded filter input once. False positives merely
// disable compression; never parse an entire remaining tail per log line.
// Node's assertion inspector emits JavaScript-style object properties with
// trailing commas in a stack-trace inspection block. These are not CSV rows.
var objectProperty = regexp.MustCompile(`^[A-Za-z_$][A-Za-z0-9_$]*:[ \t]+.+,$`)
var xmlStart = regexp.MustCompile(`^<(?:[A-Za-z_][A-Za-z0-9_.:-]*(?:[ \t/>])|\?xml[ \t]|!DOCTYPE[ \t])`)

func looksJSONLine(line []byte) bool {
	if len(line) == 0 || (line[0] != '{' && line[0] != '[') {
		return false
	}
	if json.Valid(line) {
		return true
	}
	rest := bytes.TrimSpace(line[1:])
	if len(rest) == 0 {
		return true // pretty JSON opens on its own line
	}
	if line[0] == '{' && (rest[0] == '"' || rest[0] == '}') {
		return true // potential multi-line JSON object
	}
	// Pretty arrays open with a nested record/string/literal, or numbers
	// ending in comma. In particular do not misclassify [1/42] build records.
	if line[0] == '[' {
		if bytes.ContainsRune([]byte("{[\""), rune(rest[0])) || bytes.HasPrefix(rest, []byte("true,")) || bytes.HasPrefix(rest, []byte("false,")) || bytes.HasPrefix(rest, []byte("null,")) {
			return true
		}
		if (rest[0] == '-' || (rest[0] >= '0' && rest[0] <= '9')) && bytes.HasSuffix(rest, []byte(",")) {
			return true
		}
	}
	return false
}

// go test prints this row for every package without tests.
var goNoTests = regexp.MustCompile(`^\?[ \t]+[A-Za-z0-9_./@+~:-]+[ \t]+\[no test files\]$`)

// "Tests: 3 failed, 9 passed" is a sentence, not a record. Unquoted CSV
// normally has no space after its commas.
func spacedCommas(line []byte) bool {
	return bytes.Contains(line, []byte(", ")) && line[0] != '"' && !bytes.Contains(line, []byte(",\""))
}

// Commas outside quotes, and whether the row holds only numbers. A log can
// repeat a sentence, but a repeated row of numbers is more likely data.
func spacedRow(line []byte) (width int, numeric bool) {
	quoted := false
	numeric = true
	for _, c := range line {
		switch {
		case c == '"':
			quoted = !quoted
		case c == ',' && !quoted:
			width++
		}
		numeric = numeric && bytes.IndexByte([]byte("0123456789.,+- \t"), c) >= 0
	}
	return width, numeric
}

// Space-separated CSV does exist, so a long run of differing rows that makes
// up at least half of the output still counts as structured.
const spacedRowsMinimum = 8

func delimitedWidth(line []byte, separator rune) int {
	if !bytes.ContainsRune(line, separator) || (separator == '\t' && (goPass.Match(line) || goNoTests.Match(line))) {
		return 0
	}
	if !bytes.ContainsRune(line, '"') {
		return bytes.Count(line, []byte{byte(separator)}) + 1
	}
	// Parse only this line. A quoted multiline record is ambiguous and must
	// bypass as well. We never reparse the remaining stream.
	r := csv.NewReader(bytes.NewReader(line))
	r.Comma = separator
	record, err := r.Read()
	if err != nil {
		if line[0] == '"' || bytes.Contains(line, []byte{byte(separator), '"'}) {
			return -1
		}
		return 0
	}
	return len(record)
}

func structuredOutput(buf []byte) bool {
	rest := bytes.TrimSpace(bytes.TrimPrefix(buf, []byte{0xef, 0xbb, 0xbf}))
	widths := [2]int{}
	previousProperty := [2]bool{}
	inspection := false
	var previousSpaced []byte
	lines, spacedWidth, spacedRun, spacedLongest := 0, 0, 0, 0
	for len(rest) > 0 {
		line, tail, _ := bytes.Cut(rest, []byte("\n"))
		rest = tail
		line = bytes.TrimSpace(bytes.TrimPrefix(bytes.TrimSpace(line), []byte{0xef, 0xbb, 0xbf}))
		if len(line) == 0 {
			continue
		}
		// Limit the property exception to the stack-trace object opened by Node's
		// inspected Error/AssertionError. A headerless CSV whose values happen
		// to look like JavaScript properties should still pass through exactly.
		if bytes.HasSuffix(line, []byte("{")) && (bytes.HasPrefix(line, []byte("at ")) || bytes.Contains(line, []byte("AssertionError"))) {
			inspection = true
		}
		if bytes.Equal(line, []byte("}")) || bytes.Equal(line, []byte("},")) {
			inspection = false
		}
		if looksJSONLine(line) || xmlStart.Match(line) {
			return true
		}
		lines++
		spaced := spacedCommas(line)
		if spaced {
			width, numeric := spacedRow(line)
			if width != spacedWidth {
				spacedWidth, spacedRun = width, 1
			} else if numeric || !bytes.Equal(line, previousSpaced) {
				spacedRun++
			}
			spacedLongest = max(spacedLongest, spacedRun)
			previousSpaced = line
		} else {
			spacedWidth, spacedRun, previousSpaced = 0, 0, nil
		}
		for i, separator := range []rune{',', '\t'} {
			width := delimitedWidth(line, separator)
			if spaced && separator == ',' && len(line) < 24*1024 {
				width = 0
			}
			property := inspection && separator == ',' && objectProperty.Match(line)
			// Two object-like properties are insufficient evidence of a CSV
			// stream. A genuine CSV header or adjacent non-property record
			// still qualifies, including trailing or internal empty fields.
			consistent := widths[i] == width && !(property && previousProperty[i])
			if width < 0 || (width > 1 && (consistent || len(line) >= 24*1024)) {
				return true
			}
			widths[i], previousProperty[i] = width, property
		}
	}
	return spacedLongest >= spacedRowsMinimum && spacedLongest*2 >= lines
}

type filterRead struct {
	data []byte
	err  error
}

func filter(in io.Reader, out io.Writer) error {
	return filterCore(in, out, compactLive, pruneRecall, firstPreview, nextPreview)
}
func filterAutomatic(in io.Reader, out io.Writer) error { return filterPresentation(in, out, "", nil) }
func filterPresentation(in io.Reader, out io.Writer, mode string, producerOK func() bool) error {
	return filterHeld(in, out, mode, producerOK, filterQuiet, filterHold)
}

// Hold lines back for at most this long after the last and the first of them.
func filterHeld(in io.Reader, out io.Writer, mode string, producerOK func() bool, quiet, longest time.Duration) error {
	// Exact folds preserve failures as well as successes.
	machineData := structuredOutput
	if mode == "--terminal-tests" {
		machineData = isDocument
	}
	return filterCoreGuarded(in, out, func(buf []byte, n int) []byte {
		folded := compactGuarded(buf, n, machineData)
		if len(folded) < len(buf) {
			return frontloadRecovery(buf, folded, n)
		}
		if !eligibleNative(buf) || hasFoldMarkers(buf) {
			return buf
		}
		if machineData(buf) {
			return structuredEvidence(buf, n, mode, producerOK)
		}
		return supplementLongForOutcome(buf, n, producerOK != nil && producerOK())
	}, pruneRecall, firstPreview, nextPreview, true, machineData, quiet, longest)
}

// Tests, builds and linters print code, tables and messages full of commas and
// angle brackets. Nothing but a complete document is data in their case.
func isDocument(buf []byte) bool {
	return evidenceFormat(buf) != "" && len(indexRerun(buf).pass) == 0
}

// Text that was checked before and that nothing writes to any more. A hook asks
// several times about one result, and the scan for secrets reads all of it.
var knownEligible []byte

// Work on the not-yet-displayed suffix so an earlier progress message cannot
// force an entire large build back to raw. The recovery hash always covers the
// complete original stream. Eligibility checks run before any persistent write.
func eligibleNative(buf []byte) bool {
	if len(buf) > 0 && len(buf) == len(knownEligible) && &buf[0] == &knownEligible[0] {
		return true
	}
	return len(buf) <= filterLimit && !recallDisabled() && !bytes.ContainsRune(buf, 0) && utf8.Valid(buf) && !hasSecret(buf)
}
func recoveryHint(id string) string {
	return "[full output: " + recallProgram() + " recall " + id + " --full]"
}

// How the agent's shell starts this executable. Codex runs PowerShell.
var recallProgram = defaultRecallProgram

func defaultRecallProgram() string {
	if runtime.GOOS == "windows" {
		return "& " + quote(filepath.Join(appDir(), programName()))
	}
	return claudeRecallProgram("Bash")()
}

func compactLive(buf []byte, previewed int) []byte {
	return compactGuarded(buf, previewed, structuredOutput)
}

func compactGuarded(buf []byte, previewed int, machineData func([]byte) bool) []byte {
	if len(buf) < 512 || !eligibleNative(buf) || machineData(buf) || hasFoldMarkers(buf) {
		return buf
	}
	folded := foldAfter(buf[:previewed], buf[previewed:])
	if previewed == 0 || buf[previewed-1] == '\n' && !lineReference.Match(buf[:previewed]) {
		if dictionary := factorInterleaved(buf[previewed:]); dictionary != nil && estimatedTokens(dictionary) < estimatedTokens(folded) {
			folded = dictionary
		}
	}
	return publishIfUseful(buf, previewed, folded)
}

// A cheap conservative proxy, not a model tokenizer. Count lexical chunks,
// individual punctuation, decimal groups and Unicode runes. Discount long
// runs of identical characters and whitespace that BPE merges particularly
// well. Require a substantial reduction even after recovery metadata.
func estimatedTokens(buf []byte) int {
	tokens := 0
	for len(buf) > 0 {
		r, size := utf8.DecodeRune(buf)
		end := size
		if unicode.IsSpace(r) {
			for end < len(buf) && buf[end] == buf[0] && size == 1 {
				end++
			}
			width := 64
			if r == '\n' || r == '\r' || r == '\t' {
				width = 4
			}
			tokens += (end + width - 1) / width
		} else if r < 128 && (unicode.IsLetter(r) || unicode.IsDigit(r)) {
			for end < len(buf) && ((buf[end] >= 'a' && buf[end] <= 'z') || (buf[end] >= 'A' && buf[end] <= 'Z') || (r >= '0' && r <= '9' && buf[end] >= '0' && buf[end] <= '9')) {
				// Digit groups differ from words under common tokenizers.
				if unicode.IsDigit(r) != (buf[end] >= '0' && buf[end] <= '9') {
					break
				}
				end++
			}
			width := 4
			if unicode.IsDigit(r) {
				width = 3
			} else if end > 8 && bytes.Count(buf[:end], buf[:1]) == end {
				width = 16
			}
			tokens += (end + width - 1) / width
		} else if r < 128 {
			for end < len(buf) && buf[end] == buf[0] {
				end++
			}
			tokens += (end + 7) / 8
		} else {
			tokens++
		}
		buf = buf[end:]
	}
	return tokens
}

func publishIfUseful(buf []byte, previewed int, folded []byte) []byte {
	if previewed < 0 || previewed > len(buf) {
		return buf
	}
	suffix := buf[previewed:]
	if len(folded)+64 >= len(suffix) || !eligibleNative(buf) {
		return buf
	}
	id := nativeID(buf)
	hint := "\n" + recoveryHint(id) + "\n"
	if len(folded)+len(hint)+64 >= len(suffix) {
		return buf
	}
	tail := make([]byte, 0, len(folded)+len(hint))
	tail = append(tail, folded...)
	tail = append(tail, hint...)
	before, after := estimatedTokens(suffix), estimatedTokens(tail)
	// Include a minimum margin and reject marginal estimates. This prevents
	// newline normalization alone from charging for a recovery command.
	if before-after < 24 || after*100 > before*85 {
		return buf
	}
	if err := publishNative(buf, id); err != nil {
		return buf
	}
	summary := make([]byte, 0, previewed+len(tail))
	summary = append(summary, buf[:previewed]...)
	return append(summary, tail...)
}

// The producer can supply data while the preview timer fires. An unbuffered
// channel preserves order and keeps queued data bounded by a single read.
func filterCore(in io.Reader, out io.Writer, compact func([]byte, int) []byte, prune func(), initial, interval time.Duration) error {
	return filterCoreWithExpansion(in, out, compact, prune, initial, interval, false)
}

func filterCoreWithExpansion(in io.Reader, out io.Writer, compact func([]byte, int) []byte, prune func(), initial, interval time.Duration, allowExpanded bool) error {
	return filterCoreGuarded(in, out, compact, prune, initial, interval, allowExpanded, structuredOutput, filterQuiet, filterHold)
}

func filterCoreGuarded(in io.Reader, out io.Writer, compact func([]byte, int) []byte, prune func(), initial, interval time.Duration, allowExpanded bool, machineData func([]byte) bool, quiet, longest time.Duration) error {
	reads := make(chan filterRead)
	done := make(chan struct{})
	defer close(done)
	go func() {
		for {
			data := make([]byte, 32*1024)
			n, err := in.Read(data)
			select {
			case reads <- filterRead{data: data[:n], err: err}:
			case <-done:
				return
			}
			if err != nil {
				return
			}
		}
	}()

	timer := time.NewTimer(initial)
	defer timer.Stop()
	timerTick := timer.C
	if initial <= 0 {
		timer.Stop()
		timerTick = nil
	}
	var holdTick <-chan time.Time
	if initial > 0 {
		hold := time.NewTicker(min(quiet, longest) / 4)
		defer hold.Stop()
		holdTick = hold.C
	}
	previewDue := false
	previewed := 0
	passthrough := false
	var buf []byte
	var lastRead, heldSince time.Time
	var folded [][2]int // parts of buf already shown folded

	write := func(data []byte) error {
		if len(data) == 0 {
			return nil
		}
		n, err := out.Write(data)
		if err == nil && n != len(data) {
			err = io.ErrShortWrite
		}
		return err
	}

	preview := func() error {
		if !previewDue || passthrough || previewed >= previewLimit {
			return nil
		}
		end := min(len(buf), previewLimit)
		window := buf[previewed:end]
		// Print complete lines only. Partial UTF-8 and long/binary lines remain
		// buffered for the normal exact-output path.
		newline := bytes.IndexByte(window, '\n')
		if newline < 0 {
			return nil
		}
		line := window[:newline+1]
		// Include leading blank lines with the first visible progress line.
		for len(bytes.TrimSpace(line)) == 0 {
			next := bytes.IndexByte(window[len(line):], '\n')
			if next < 0 {
				return nil
			}
			line = window[:len(line)+next+1]
		}
		if !utf8.Valid(line) || bytes.ContainsRune(line, 0) {
			return nil
		}
		if previewed > 0 {
			// Consecutive repeated lines will be deduplicated at EOF. Leave
			// the extra copies for the filter so a slow repetitive build
			// keeps the compression benefit.
			previous := bytes.TrimSuffix(buf[:previewed], []byte("\n"))
			previous = previous[bytes.LastIndexByte(previous, '\n')+1:]
			if bytes.Equal(previous, bytes.TrimSuffix(line, []byte("\n"))) {
				return nil
			}
		}
		if err := write(line); err != nil {
			return err
		}
		previewed += len(line)
		previewDue = false
		timer.Reset(interval)
		timerTick = timer.C
		return nil
	}

	// Show what is held so far. A profitable part may be folded; the hint that
	// recovers the original follows at the end of the output.
	flush := func(end int) error {
		segment := buf[previewed:end]
		if len(segment) == 0 {
			return nil
		}
		view := segment
		// An idle flush can expose an unfinished line. Fold only whole
		// records, preserving literal prefixes and suffixes on either side.
		start, wholeEnd := previewed, end
		if start > 0 && buf[start-1] != '\n' {
			if n := bytes.IndexByte(buf[start:end], '\n'); n >= 0 {
				start += n + 1
			} else {
				start = end
			}
		}
		if wholeEnd > start && buf[wholeEnd-1] != '\n' {
			wholeEnd = start + bytes.LastIndexByte(buf[start:wholeEnd], '\n') + 1
		}
		complete := buf[start:wholeEnd]
		if allowExpanded && len(complete) >= 512 && eligibleNative(buf) && !machineData(buf) && !hasFoldMarkers(buf) {
			short := foldAfter(buf[:start], complete)
			before, after := estimatedTokens(complete), estimatedTokens(short)
			if before-after >= 24 && after*100 <= before*85 {
				view = insertAfterPreview(buf[previewed:start], short, buf[wholeEnd:end])
				folded = append(folded, [2]int{start, wholeEnd})
			}
		}
		previewed = end
		heldSince = time.Now()
		return write(view)
	}
	// The original could not be stored, so repeat the folded parts in full.
	unfold := func() error {
		if len(folded) == 0 {
			return nil
		}
		if err := write([]byte("\n[Lodecut: the full output could not be stored. The folded parts follow in full.]\n")); err != nil {
			return err
		}
		for _, part := range folded {
			if err := write(buf[part[0]:part[1]]); err != nil {
				return err
			}
		}
		folded = nil
		return write([]byte("[Lodecut: end of folded parts]\n"))
	}

	for {
		select {
		case now := <-holdTick:
			if passthrough || len(buf) == previewed {
				continue
			}
			var err error
			if now.Sub(lastRead) >= quiet {
				err = flush(len(buf))
			} else if now.Sub(heldSince) >= longest {
				err = flush(max(previewed, bytes.LastIndexByte(buf, '\n')+1))
			}
			if err != nil {
				return err
			}
		case <-timerTick:
			timerTick = nil
			previewDue = true
			if err := preview(); err != nil {
				return err
			}
		case read := <-reads:
			lastRead = time.Now()
			if len(buf) == previewed {
				heldSince = lastRead
			}
			if !passthrough && len(buf)+len(read.data) > filterLimit {
				if err := write(buf[previewed:]); err != nil {
					return err
				}
				if err := unfold(); err != nil {
					return err
				}
				buf = nil
				passthrough = true
				timer.Stop()
				timerTick = nil
			}
			if passthrough {
				if err := write(read.data); err != nil {
					return err
				}
			} else {
				buf = append(buf, read.data...)
			}
			if read.err == nil {
				if err := preview(); err != nil {
					return err
				}
				continue
			}
			if !passthrough {
				result := buf[previewed:]
				compressed := false
				if errors.Is(read.err, io.EOF) && previewed > 0 && buf[previewed-1] != '\n' {
					// Complete the literal progress line (including a split
					// UTF-8 rune) before introducing any generated evidence.
					end := len(buf)
					if newline := bytes.IndexByte(buf[previewed:], '\n'); newline >= 0 {
						end = previewed + newline + 1
					}
					if err := write(buf[previewed:end]); err != nil {
						return err
					}
					previewed = end
					result = buf[previewed:]
				}
				if errors.Is(read.err, io.EOF) {
					compacted := compact(buf, previewed)
					// Only emit a compressed result if the early prefix still
					// matches the original line text. Recovery always restores
					// the whole input, including the preview.
					if len(compacted) < len(buf) || (allowExpanded && !bytes.Equal(compacted, buf)) {
						if tail, ok := previewSuffix(compacted, buf[:previewed]); ok && (len(tail) < len(result) || allowExpanded) {
							result, compressed = tail, true
						}
					}
				}
				if err := write(result); err != nil {
					return err
				}
				if len(folded) > 0 {
					id := nativeID(buf)
					hint := []byte(recoveryHint(id))
					if !eligibleNative(buf) || publishNative(buf, id) != nil {
						if err := unfold(); err != nil {
							return err
						}
					} else if !bytes.Contains(result, hint) {
						if err := write(append(append([]byte("\n"), hint...), '\n')); err != nil {
							return err
						}
					}
				}
				if compressed {
					prune()
				}
			}
			if errors.Is(read.err, io.EOF) {
				return nil
			}
			return read.err
		}
	}
}
