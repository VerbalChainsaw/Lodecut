package main

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Recognize only fully specified success records. Preserve every row value,
// including package names, times, coverage and original order.
var goPass = regexp.MustCompile(`^ok[ \t]+[A-Za-z0-9_./@+~:-]+[ \t]+(?:[0-9]+(?:\.[0-9]+)?s|\(cached\))(?:[ \t]+coverage: [0-9.]+% of statements)?$`)
var cargoPass = regexp.MustCompile(`^test [A-Za-z0-9_:.<>-]+ \.\.\. ok$`)

func recordType(s []byte) string {
	if len(s) > 2048 {
		return ""
	}
	s = bytes.TrimRight(s, "\r\n")
	switch {
	case bytes.HasPrefix(s, []byte("ok")) && goPass.Match(s):
		return "Go"
	case bytes.HasPrefix(s, []byte("test ")) && cargoPass.Match(s):
		return "Cargo"
	}
	return ""
}

// Factor fixed success-record framing only. The header describes exactly how
// to expand the next n rows; all package/test identities and timings are shown.
func factorSuccess(lines [][]byte, start int) ([]byte, int) {
	kind := recordType(lines[start])
	if kind == "" {
		return nil, start
	}
	end := start + 1
	for end < len(lines) && recordType(lines[end]) == kind {
		end++
	}
	n := end - start
	if n < 20 {
		return nil, end
	}
	var out bytes.Buffer
	if kind == "Go" {
		fmt.Fprintf(&out, "[Go package PASS: %d rows (package, time, optional coverage); prefix each row with ok]\n", n)
	} else {
		fmt.Fprintf(&out, "[Cargo PASS: %d rows; each row is test <name> ... ok]\n", n)
	}
	for _, line := range lines[start:end] {
		if kind == "Go" {
			out.Write(bytes.TrimLeft(line[2:], " \t"))
		} else {
			value := bytes.TrimRight(line, "\r\n")
			out.Write(value[5 : len(value)-len(" ... ok")])
			out.WriteByte('\n')
		}
	}
	// No local savings: leave the original run intact. The overall threshold
	// additionally includes the executable recovery command.
	original := bytes.Join(lines[start:end], nil)
	if estimatedTokens(out.Bytes())*100 > estimatedTokens(original)*85 {
		return nil, end
	}
	return out.Bytes(), end
}

var repeatMarker = regexp.MustCompile(`\[x\d+\]`)

// Existing display markers could be mistaken for our frame syntax.
func hasFoldMarkers(raw []byte) bool {
	// Not just "[x": every failing .NET test prints [xUnit.net 00:00:00.12].
	if bytes.Contains(raw, []byte("[x")) && repeatMarker.Match(raw) {
		return true
	}
	for _, marker := range []string{"[same ", " passing, each as: ", strings.TrimSpace(suiteNote), "[previous ", "[full output:", "[Go package PASS:", "[Cargo PASS:", "[Lodecut ", "[RTK ", " ordered progress records; template", "[end progress records]", "[{1} values in record order", " values per record, fields {1} through {"} {
		if bytes.Contains(raw, []byte(marker)) {
			return true
		}
	}
	return false
}

func foldLog(raw []byte) []byte { return foldAfter(nil, raw) }

// foldAfter folds a part of the output. Prior is what is already visible.
func foldAfter(prior, raw []byte) []byte {
	if hasFoldMarkers(raw) {
		return raw
	}
	if bytes.Count(raw, []byte("\n")) > 65536 {
		return raw
	}
	// Colors cost many tokens and tell a model nothing.
	lines := bytes.SplitAfter(ansiCode.ReplaceAll(raw, nil), []byte("\n"))
	if len(lines) > 0 && len(lines[len(lines)-1]) == 0 {
		lines = lines[:len(lines)-1]
	}
	var out bytes.Buffer
	echo := &echoWriter{prior: ansiCode.ReplaceAll(prior, nil), emit: func(line []byte) { out.Write(line) }}
	skipNumericUntil, skipSuccessUntil, skipPassesUntil := 0, 0, 0
	for i := 0; i < len(lines); {
		// An exact block is lossless apart from terminal newline spelling, which
		// recall preserves. Pick the shortest period, and never reorder records.
		folded := false
		for width := 1; width <= 8 && i+width*3 <= len(lines); width++ {
			if !bytes.Equal(lines[i], lines[i+width]) {
				continue
			}
			n := 1
			for i+(n+1)*width <= len(lines) {
				ok := true
				for j := 0; j < width; j++ {
					if !bytes.Equal(lines[i+j], lines[i+n*width+j]) {
						ok = false
						break
					}
				}
				if !ok {
					break
				}
				n++
			}
			if n < 3 {
				continue
			}
			echo.release()
			for _, l := range lines[i : i+width] {
				echo.show(l)
			}
			if width == 1 {
				echo.mark([]byte(fmt.Sprintf("[x%d]\n", n)))
			} else {
				echo.mark([]byte(fmt.Sprintf("[previous %d lines x%d total]\n", width, n)))
			}
			i += width * n
			folded = true
			break
		}
		if folded {
			continue
		}
		if encoded, next := factorSuites(lines, i); next > i {
			if !bytes.Contains(prior, []byte(suiteNote)) && !bytes.Contains(out.Bytes(), []byte(suiteNote)) {
				echo.mark([]byte(suiteNote))
			}
			echo.mark(encoded)
			i = next
			continue
		}
		// An unprofitable group has already been scanned. Continue checking
		// each original line for exact repeats, but do not rescan its suffixes.
		if i >= skipNumericUntil {
			encoded, next := factorNumeric(lines, i)
			if next > i && len(encoded) > 0 {
				echo.mark(encoded)
				i = next
				continue
			}
			skipNumericUntil = next
		}
		if i >= skipSuccessUntil {
			encoded, next := factorSuccess(lines, i)
			if i >= skipPassesUntil {
				// Do not scan an unprofitable group again for each of its lines.
				other, end := factorPasses(lines, i)
				if len(other) == 0 {
					skipPassesUntil = end
				} else if end >= next && (len(encoded) == 0 || estimatedTokens(other) < estimatedTokens(encoded)) {
					encoded, next = other, end
				}
			}
			if next > i && len(encoded) > 0 {
				echo.mark(encoded)
				i = next
				continue
			}
			skipSuccessUntil = next
		}
		if i >= skipPassesUntil {
			encoded, next := factorPasses(lines, i)
			if next > i && len(encoded) > 0 {
				echo.mark(encoded)
				i = next
				continue
			}
			skipPassesUntil = next
		}
		if encoded, next := factorTotals(lines, i); next > i {
			echo.mark(encoded)
			i = next
			continue
		}
		echo.line(lines[i])
		i++
	}
	echo.release()
	return out.Bytes()
}

func nativeID(raw []byte) string { sum := sha256.Sum256(raw); return fmt.Sprintf("%x", sum[:16]) }

// Publish only after writing, closing and reading back the exact recoverable
// bytes. Native files share v1's retention lock/cap, not its SQLite format.
func publishNative(raw []byte, id string) error {
	if err := keepNative(raw, id); err != nil {
		return err
	}
	if storeUnproven {
		return errors.New("the Lodecut recall store is new and may not last")
	}
	return nil
}

func keepNative(raw []byte, id string) error {
	dir, err := entriesDir()
	if err != nil {
		return err
	}
	return keepNativeIn(dir, raw, id, false)
}

// A snapshot already owns this directory's recall lock across both streams
// and the index commit. Reacquiring it works on Windows but stalls Unix flock.
func keepNativeIn(dir string, raw []byte, id string, locked bool) error {
	if len(raw) > filterLimit || nativeID(raw) != id {
		return errors.New("invalid native recall publication")
	}
	path := filepath.Join(dir, id+".gz")
	// Content address is immutable. Reuse an exact verified object rather than
	// recompressing, rewriting or evicting unrelated entries on every repeat.
	// Acquire the same lock as retention; snapshot callers already own it.
	var reused bool
	reuse := func() error {
		info, err := os.Lstat(path)
		if os.IsNotExist(err) {
			return nil
		}
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() {
			return errors.New("native recall entry is not a regular file")
		}
		got, err := readNative(path, id)
		if err != nil {
			return nil // repair corrupt regular object by verified replacement
		}
		if !bytes.Equal(got, raw) {
			return errors.New("native recall content address collision")
		}
		// Honor a newly lowered retention limit even when the object already exists.
		if err := makeRoom(dir, filepath.Base(path), info.Size(), 1); err != nil {
			return err
		}
		now := time.Now()
		if err := os.Chtimes(path, now, now); err != nil {
			return err
		}
		labelSaved(dir, id, raw)
		reused = true
		return nil
	}
	if locked {
		if err := reuse(); err != nil {
			return err
		}
	} else if _, err := os.Lstat(path); !os.IsNotExist(err) {
		// New objects do not need a preliminary lock. The locked commit
		// still rechecks the destination in case another writer won.
		if err := withRecallLock(dir, reuse); err != nil {
			return err
		}
	}
	if reused {
		return nil
	}
	pending, err := os.MkdirTemp(dir, "pending-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(pending)
	temp := filepath.Join(pending, "entry.gz")
	f, err := os.OpenFile(temp, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	z, err := gzip.NewWriterLevel(f, gzip.BestSpeed)
	if err != nil {
		f.Close()
		return err
	}
	_, werr := z.Write(raw)
	zerr := z.Close()
	serr := f.Sync()
	cerr := f.Close()
	if werr != nil {
		return werr
	}
	if zerr != nil {
		return zerr
	}
	if serr != nil {
		return serr
	}
	if cerr != nil {
		return cerr
	}
	check, err := readNative(temp, id)
	if err != nil {
		return err
	}
	if !bytes.Equal(check, raw) {
		return fmt.Errorf("native recall verification failed")
	}
	info, err := os.Stat(temp)
	if err != nil {
		return err
	}
	name := id + ".gz"
	commit := func() error {
		// Another process may have published the same object while we encoded.
		if err := reuse(); err != nil || reused {
			return err
		}
		if err := makeRoom(dir, name, info.Size(), 1); err != nil {
			return err
		}
		if err := os.Rename(temp, filepath.Join(dir, name)); err != nil {
			return err
		}
		labelSaved(dir, id, raw)
		return nil
	}
	if locked {
		return commit()
	}
	return withRecallLock(dir, commit)
}

func readNative(path, id string) ([]byte, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, errors.New("native recall entry is not a regular file")
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	opened, err := f.Stat()
	if err != nil || !os.SameFile(info, opened) || !opened.Mode().IsRegular() {
		return nil, errors.New("native recall entry changed during open")
	}
	z, err := gzip.NewReader(f)
	if err != nil {
		return nil, err
	}
	defer z.Close()
	raw, err := io.ReadAll(io.LimitReader(z, filterLimit+1))
	if err != nil {
		return nil, err
	}
	if len(raw) > filterLimit || nativeID(raw) != id {
		return nil, fmt.Errorf("invalid native recall entry")
	}
	return raw, nil
}

func nativeRecall(path string, args []string) ([]byte, error) {
	id := strings.TrimSuffix(filepath.Base(path), ".gz")
	raw, err := readNative(path, id)
	if err != nil {
		return nil, err
	}
	if len(args) >= 3 && args[2] == "--lookup" {
		return lookupRowsRecall(raw, path, args)
	}
	if len(args) >= 3 && args[2] == "--rows" {
		return selectedRowsRecall(raw, path, args)
	}
	if len(args) >= 3 && (args[2] == "--table-page" || args[2] == "--table-dict-page") {
		return tablePageRecall(raw, id, path, args)
	}
	if len(args) >= 3 && args[2] == "--about" {
		if len(args) != 4 || len(args[3]) > 256 {
			return nil, fmt.Errorf("use recall HASH --about \"WORDS\"")
		}
		now := time.Now()
		_ = os.Chtimes(path, now, now)
		return aboutLines(raw, args[3]), nil
	}
	if len(args) >= 3 && args[2] == "--find" {
		if len(args) != 4 || args[3] == "" || len(args[3]) > 256 {
			return nil, fmt.Errorf("use recall HASH --find TEXT (1 to 256 UTF-8 bytes)")
		}
		now := time.Now()
		_ = os.Chtimes(path, now, now)
		return literalEvidence(raw, []byte(args[3])), nil
	}
	start, limit := 1, int(^uint(0)>>1)
	var grep *regexp.Regexp
	context := 0
	contextSet := false
	fields := map[string]string{}
	for i := 2; i < len(args); i++ {
		arg := args[i]
		if arg == "--full" {
			continue
		}
		if i+1 >= len(args) {
			return nil, fmt.Errorf("%s needs an argument", arg)
		}
		i++
		switch arg {
		case "--from", "--lines":
			n, err := strconv.Atoi(args[i])
			if err != nil || n < 1 {
				return nil, fmt.Errorf("%s needs a positive number", arg)
			}
			if arg == "--from" {
				start = n
			} else {
				limit = n
			}
		case "--path", "--test", "--severity", "--line":
			key := arg[2:]
			if _, dup := fields[key]; dup {
				return nil, fmt.Errorf("duplicate query field %s", key)
			}
			if key == "line" {
				n, e := strconv.Atoi(args[i])
				if e != nil || n < 1 {
					return nil, fmt.Errorf("--line needs a positive line number")
				}
			}
			fields[key] = args[i]
		case "--context":
			n, e := strconv.Atoi(args[i])
			if e != nil || n < 0 || n > 20 || contextSet {
				return nil, fmt.Errorf("--context needs a single integer from 0 to 20")
			}
			context, contextSet = n, true
		case "--grep":
			grep, err = regexp.Compile(args[i])
			if err != nil {
				return nil, err
			}
		default:
			return nil, fmt.Errorf("unknown recall argument %s", arg)
		}
	}
	if contextSet && grep == nil {
		return nil, fmt.Errorf("--context requires --grep")
	}
	if len(fields) > 0 {
		raw, err = queryRows(raw, fields)
		if err != nil {
			return nil, err
		}
	}
	// Match "last use" retention semantics (best effort on read-only media).
	now := time.Now()
	_ = os.Chtimes(path, now, now)
	if start == 1 && limit == int(^uint(0)>>1) && grep == nil {
		return raw, nil
	}
	var out bytes.Buffer
	// Keep only a bounded window of previous lines and emit a line once,
	// even when multiple matching windows overlap.
	type numberedLine struct {
		number int
		data   []byte
	}
	previous := make([]numberedLine, 0, context)
	lastEmitted, through := 0, 0
	for n := 1; len(raw) > 0; n++ {
		if limit == 0 && n > through {
			break
		}
		k := bytes.IndexByte(raw, '\n')
		if k < 0 {
			k = len(raw)
		} else {
			k++
		}
		line := raw[:k]
		raw = raw[k:]
		matched := limit > 0 && n >= start && (grep == nil || grep.Match(bytes.TrimRight(line, "\r\n")))
		if matched {
			for _, prior := range previous {
				if prior.number > lastEmitted {
					out.Write(prior.data)
					lastEmitted = prior.number
				}
			}
			limit--
			through = n + context
		}
		if n <= through && n > lastEmitted {
			out.Write(line)
			lastEmitted = n
		}
		if context > 0 {
			if len(previous) == context {
				copy(previous, previous[1:])
				previous = previous[:len(previous)-1]
			}
			previous = append(previous, numberedLine{n, line})
		}
	}
	return out.Bytes(), nil
}
