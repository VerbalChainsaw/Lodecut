package main

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"sync/atomic"
	"time"
	"unicode/utf8"
)

// Ordinary terminal stdout is unchanged; explicit human view only. Use the existing
// content store, eligibility checks, retention, and exact read-back; no second index.
const structuredEvidenceMinimum = 8 << 10

// A server or build daemon that a command leaves running keeps the output
// pipe open. Stop waiting for it this long after the command itself ended.
const childWait = 2 * time.Second

const childWaitNotice = "\n[Lodecut: the command has ended, but a process it started is still running. Anything that process prints from now on is not shown. Lodecut drains it temporarily; redirect persistent helpers to a file.]\n"

// Native commands inherit the terminal streams separately. Close stdout to the
// filter only after Wait has delivered the producer status, so a failed
// structured command never trades the failure body for a success preview.
func runTerminal(mode string, argv []string) int {
	return runTerminalStreams(mode, argv, os.Stdin, os.Stdout, os.Stderr)
}

func runTerminalObserved(mode, receipt string, argv []string) int {
	return runTerminalStreamsObserved(mode, receipt, argv, os.Stdin, os.Stdout, os.Stderr)
}

func runTerminalStreams(mode string, argv []string, stdin io.Reader, stdout, stderr io.Writer) int {
	return runTerminalStreamsObserved(mode, "", argv, stdin, stdout, stderr)
}

func runTerminalStreamsObserved(mode, receipt string, argv []string, stdin io.Reader, stdout, stderr io.Writer) int {
	return runTerminalTapped(mode, mode, receipt, argv, stdin, stdout, stderr, nil, nil, "")
}

// A tap copies both streams as the child wrote them. It never changes what is
// presented, but stderr then passes through a pipe instead of being inherited.
func runTerminalTapped(mode, observedMode, receipt string, argv []string, stdin io.Reader, stdout, stderr io.Writer, tap *rerunTap, focus *focusQuery, presentation string) int {
	c := exec.Command(argv[0], argv[1:]...)
	c.Stdin, c.Stderr = stdin, stderr
	r, w := io.Pipe()
	measure := (receipt != "" || mode == "Run") && !hookObservationDisabled()
	feed := newPump(w)
	childOut, rawOut := countObserved(feed, measure)
	c.Stdout = childOut
	stdout, viewOut := countObserved(stdout, measure)
	var rawErr, viewErr *observedWriter
	if mode == "Run" {
		// Standalone already owns redirected output. Keep stderr separate,
		// but copy it through the same bounded child-pipe lifecycle as stdout.
		// Otherwise an inherited stderr descriptor could hold the caller open
		// after our owned process had returned. The bytes remain unchanged.
		c.Stderr, rawErr = countObserved(io.MultiWriter(stderr), measure)
		viewErr = rawErr
	}
	var stderrWriter *io.PipeWriter
	var stderrFeed *pump
	var stderrDone chan error
	if mode == "Stderr" && !recallDisabled() {
		errReader, errWriter := io.Pipe()
		stderrWriter = errWriter
		stderrDone = make(chan error, 1)
		stderrFeed = newPump(errWriter)
		c.Stderr, rawErr = countObserved(stderrFeed, measure)
		stderr, viewErr = countObserved(stderr, measure)
		go func() {
			err := filterStderr(errReader, stderr)
			_ = errReader.CloseWithError(err)
			stderrDone <- err
		}()
	}
	if tap != nil {
		c.Stdout = io.MultiWriter(tap, c.Stdout)
	}
	if stderrWriter != nil && tap != nil {
		c.Stderr = io.MultiWriter(tap, c.Stderr)
	} else if mode == "Store" && !isConsole(stderr) {
		// One pipe for both streams keeps an error next to the output it
		// belongs to. Separate pipes would deliver them in a different order.
		c.Stderr = c.Stdout
	}
	var ok atomic.Bool
	querySpec, isQuery := strings.CutPrefix(presentation, "query:")
	var queryApplied atomic.Bool
	done := make(chan error, 1)
	go func() {
		if mode == "Run" {
			// An explicit command can produce data for any client. Keep structured,
			// failed and incomplete outputs raw; only compact completed human text.
			initial, interval := firstPreview, nextPreview
			if presentation == "pages" || presentation == "pages_preview" || presentation == "catalog" || isQuery {
				initial, interval = 0, 0
			}
			err := filterCore(r, stdout, func(raw []byte, n int) []byte {
				if !ok.Load() {
					return raw
				}
				if focus != nil {
					return focus.view(raw, n)
				}
				if isQuery {
					result, applied := compactQuery(raw, n, querySpec)
					queryApplied.Store(applied)
					return result
				}
				switch presentation {
				case "search":
					return compactSearch(raw, n)
				case "pages":
					return compactPagedTable(raw, n)
				case "pages_preview":
					return compactSelectiveTable(raw, n)
				case "catalog":
					return compactCatalog(raw, n)
				default:
					return compactLive(raw, n)
				}
			}, pruneRecall, initial, interval)
			_ = r.CloseWithError(err)
			done <- err
			return
		}
		if mode == "Search" {
			// Preserve literal early progress for a slow search. A complete
			// profitable result may group paths only if nothing was previewed.
			err := filterCore(r, stdout, func(raw []byte, n int) []byte {
				if !ok.Load() {
					return raw
				}
				return compactSearch(raw, n)
			}, pruneRecall, firstPreview, nextPreview)
			_ = r.CloseWithError(err)
			done <- err
			return
		}
		if mode == "Pages" {
			// A complete, successful structured result can be viewed as
			// pages. Do not preview an incomplete document or compress a
			// failed producer's output.
			err := filterCore(r, stdout, func(raw []byte, n int) []byte {
				if !ok.Load() {
					return raw
				}
				return compactPagedTable(raw, n)
			}, pruneRecall, 0, 0)
			_ = r.CloseWithError(err)
			done <- err
			return
		}
		modeFlag := "--terminal-store"
		if mode == "View" {
			modeFlag = "--terminal-view"
		} else if observedMode == "Rerun" {
			modeFlag = "--terminal-tests"
		}
		err := filterPresentation(r, stdout, modeFlag, ok.Load)
		_ = r.CloseWithError(err)
		done <- err
	}()
	leftRunning, err := runChild(c)
	ok.Store(err == nil && !leftRunning)
	_ = feed.Close()
	_ = w.Close()
	ferr := <-done
	noticeBytes := int64(0)
	noticeOK := true
	if isQuery && err == nil && !leftRunning && ferr == nil && !queryApplied.Load() {
		// runChild has closed its child pipe handles. Write to the original
		// caller-facing stderr and count our notice only in view, not raw.
		const note = "[Lodecut: query not applied; original stdout shown.]\n"
		n, e := io.WriteString(stderr, note)
		noticeBytes = int64(n)
		noticeOK = e == nil && n == len(note)
	}
	// Finish stdout before the final compact stderr write. While the
	// producer is running, each channel can still display bounded previews
	// or stream directly after its capture ceiling is exceeded.
	var serr error
	if stderrWriter != nil {
		_ = stderrFeed.Close()
		_ = stderrWriter.Close()
		serr = <-stderrDone
	}
	if leftRunning {
		if mode == "Run" {
			_, _ = io.WriteString(stderr, childWaitNotice)
		} else {
			_, _ = io.WriteString(stdout, childWaitNotice)
		}
	}
	_, exited := err.(*exec.ExitError)
	if tap != nil {
		tap.exited = !leftRunning && (err == nil || exited)
	}
	complete := !leftRunning && (err == nil || exited) && ferr == nil && serr == nil && noticeOK &&
		completeCounts(rawOut, rawErr, viewOut, viewErr) && (mode != "Stderr" || stderrWriter != nil) &&
		(observedMode != "Rerun" || tap != nil)
	code := 0
	if err != nil {
		code = status(err)
	} else if ferr != nil {
		code = status(ferr)
	} else {
		code = status(serr)
	}
	// For inherited stderr the byte delta is zero, but its absolute size is
	// not observed. Report this mode as stdout-only rather than changing fd
	// behavior to count it.
	if mode == "Run" {
		cwd, _ := os.Getwd()
		// Measure only the two actual streams Lodecut offers, never credit a
		// later host view. Stderr is copied without any transformation.
		policy := ""
		if presentation == "search" || presentation == "pages" || presentation == "pages_preview" || presentation == "catalog" {
			policy = "explicit_" + presentation
		} else if isQuery {
			policy = "explicit_query"
		}
		observePortableResultPolicy(metricsAppOf(appDir()), "", "", cwd, typedCommand(argv), "pipe", rawOut.bytes()+rawErr.bytes(), viewOut.bytes()+viewErr.bytes()+noticeBytes, complete, code, err == nil || exited, policy)
	} else {
		observeCompletion(receipt, observedMode, code, rawOut.bytes(), rawErr.bytes(), viewOut.bytes(), viewErr.bytes(), complete)
	}
	return code
}

// The release classifier intentionally errs toward raw for *possible* structured
// data. Suppressing a body, even explicitly, requires stronger positive evidence:
// a complete document or a consistent set of records. Skip only npm's leading
// invocation banner; command output and stored bytes are never stripped.
func evidenceFormat(raw []byte) string {
	body := bytes.TrimSpace(bytes.TrimPrefix(raw, []byte{0xef, 0xbb, 0xbf}))
	for skipped := 0; skipped < 4 && bytes.HasPrefix(body, []byte("> ")); skipped++ {
		_, tail, ok := bytes.Cut(body, []byte("\n"))
		if !ok {
			return ""
		}
		body = bytes.TrimSpace(tail)
	}
	if len(body) == 0 {
		return ""
	}
	if body[0] == '{' || body[0] == '[' {
		if json.Valid(body) {
			return "JSON"
		}
		count := 0
		for len(body) > 0 {
			line, rest, _ := bytes.Cut(body, []byte("\n"))
			body = rest
			line = bytes.TrimSpace(line)
			if len(line) == 0 {
				continue
			}
			if (line[0] != '{' && line[0] != '[') || !json.Valid(line) {
				return ""
			}
			count++
		}
		if count >= 2 {
			return "JSONL"
		}
		return ""
	}
	if body[0] == '<' {
		d := xml.NewDecoder(bytes.NewReader(body))
		depth, roots := 0, 0
		for {
			token, err := d.Token()
			if err == io.EOF {
				break
			}
			if err != nil {
				return ""
			}
			switch v := token.(type) {
			case xml.StartElement:
				if depth == 0 {
					roots++
				}
				depth++
			case xml.EndElement:
				depth--
			case xml.CharData:
				if depth == 0 && len(bytes.TrimSpace(v)) > 0 {
					return ""
				}
			}
		}
		if roots == 1 && depth == 0 {
			return "XML"
		}
		return ""
	}
	for _, sep := range []rune{',', '\t'} {
		first, _, _ := bytes.Cut(body, []byte("\n"))
		if !bytes.ContainsRune(first, sep) {
			continue
		}
		r := csv.NewReader(bytes.NewReader(body))
		r.Comma = sep
		r.ReuseRecord = true
		n := 0
		for {
			rec, err := r.Read()
			if err == io.EOF {
				if n >= 2 {
					if sep == ',' {
						return "CSV"
					}
					return "TSV"
				}
				break
			}
			if err != nil || len(rec) < 2 {
				break
			}
			n++
		}
	}
	return ""
}
func structuredEvidence(raw []byte, previewed int, mode string, producerOK func() bool) []byte {
	if mode != "--terminal-view" || len(raw) < structuredEvidenceMinimum {
		return raw
	}
	format := evidenceFormat(raw)
	if format == "" {
		return raw
	}
	id := nativeID(raw)
	if publishNative(raw, id) != nil {
		return raw
	}
	cmd := recallProgram() + " recall " + id
	h := "[Find bounded text: replace --full with --find 'TEXT'.]\n[full output: " + cmd + " --full]\n"
	if producerOK != nil && !producerOK() {
		var hdr bytes.Buffer
		hdr.WriteString("\n[Structured producer did not report success; exact original follows.]\n")
		hdr.WriteString(h)
		if d := diagnosticExcerpt(raw); len(d) > 0 {
			hdr.WriteString("[Matching original diagnostic lines]\n")
			hdr.Write(d)
		}
		return insertAfterPreview(raw[:previewed], hdr.Bytes(), raw[previewed:])
	}
	pre := len(raw)
	if pre > 144 {
		pre = 144
	}
	for pre < len(raw) && !utf8.RuneStart(raw[pre]) {
		pre--
	}
	var v bytes.Buffer
	v.Write(raw[:previewed])
	fmt.Fprintf(&v, "\n[Structured terminal view; %s original retained, %d bytes. Showing only a prefix.]\n", format, len(raw))
	v.Write(bytes.TrimSpace(raw[:pre]))
	v.WriteByte('\n')
	v.WriteString(h)
	return v.Bytes()
}

// A single minified JSON/CSV/XML line can itself exceed the tool display limit.
// Return an exact local excerpt, not the entire line. Byte offsets are zero-based.
func literalEvidence(raw, needle []byte) []byte {
	at := bytes.Index(raw, needle)
	if at < 0 {
		return []byte("No exact literal match.\n")
	}
	a, b := max(0, at-80), min(len(raw), at+len(needle)+80)
	for a < at && !utf8.RuneStart(raw[a]) {
		a++
	}
	for b > at+len(needle) && b < len(raw) && !utf8.RuneStart(raw[b]) {
		b--
	}
	more := bytes.Contains(raw[at+1:], needle)
	return []byte(fmt.Sprintf("[First exact match at byte %d, excerpt [%d,%d); another match: %t]\n%s\n", at, a, b, more, raw[a:b]))
}
