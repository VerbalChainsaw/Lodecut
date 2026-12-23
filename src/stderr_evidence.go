package main

import (
	"bytes"
	"fmt"
	"io"
	"regexp"
	"strconv"
)

const (
	unittestMarker = "@LDC-UNITTEST-1 "
	unittestTag    = "@LDC-"
)

var (
	unittestPassPattern = regexp.MustCompile("^([A-Za-z_][A-Za-z0-9_]*) \\(([A-Za-z_][A-Za-z0-9_.]*)\\) \\.\\.\\. ok(\\r?\\n)$")
	unittestStack       = regexp.MustCompile("^  File (\"[^\"\\r\\n]+\"), (line [0-9]+, in [^\\r\\n]+)(\\r?\\n)$")
	unittestFooter      = regexp.MustCompile("^Ran [0-9]+ tests? in [0-9.]+s\\r?$")
	unittestMethod      = regexp.MustCompile("^[A-Za-z_][A-Za-z0-9_]*$")
	unittestClass       = regexp.MustCompile("^[A-Za-z_][A-Za-z0-9_.]*$")
	unittestFile        = regexp.MustCompile("^@LDC-FILE ([0-9]+) (line [0-9]+, in [^\\r\\n]+)(\\r?\\n)$")
	unittestPath        = regexp.MustCompile("^\"[^\"\\r\\n]+\"$")
)

type unittestPass struct {
	class, method, eol []byte
}

// RE2 lacks backreferences, so explicitly compare the repeated method suffix.
func parseUnittestPass(line []byte) (unittestPass, bool) {
	if len(line) > 2048 || !bytes.HasSuffix(line, []byte(" ... ok\n")) && !bytes.HasSuffix(line, []byte(" ... ok\r\n")) {
		return unittestPass{}, false
	}
	m := unittestPassPattern.FindSubmatch(line)
	if m == nil || len(m[2]) <= len(m[1])+1 || !bytes.Equal(m[2][len(m[2])-len(m[1]):], m[1]) || m[2][len(m[2])-len(m[1])-1] != '.' {
		return unittestPass{}, false
	}
	return unittestPass{class: m[2][:len(m[2])-len(m[1])-1], method: m[1], eol: m[3]}, true
}

func unittestLines(raw []byte) [][]byte {
	lines := bytes.SplitAfter(raw, []byte("\n"))
	if len(lines) > 0 && len(lines[len(lines)-1]) == 0 {
		lines = lines[:len(lines)-1]
	}
	return lines
}

// Positive evidence is a complete verbose unittest report. ANSI, non-text
// controls, ambiguous marker syntax and sensitive inputs never use the view.
func eligibleUnittest(raw []byte) bool {
	if len(raw) < 512 || !eligibleNative(raw) || hasFoldMarkers(raw) ||
		bytes.Contains(raw, []byte(unittestTag)) || bytes.Contains(raw, []byte("@RTK-")) || bytes.Count(raw, []byte("\n")) > 65536 {
		return false
	}
	for i, c := range raw {
		if c == '\r' {
			if i+1 == len(raw) || raw[i+1] != '\n' {
				return false
			}
		} else if c < 32 && c != '\t' && c != '\n' || c == 127 {
			return false
		}
	}
	passes, footer := 0, false
	for _, line := range unittestLines(raw) {
		if _, ok := parseUnittestPass(line); ok {
			passes++
		}
		if unittestFooter.Match(bytes.TrimSuffix(line, []byte("\n"))) {
			footer = true
		}
	}
	return passes >= 4 && footer
}

// Encode consecutive exact success rows and repeated stack-frame paths. The
// class, method names, order, count, line ending and varying frame details are
// all present. Every unsupported line, including failures, stays byte-exact.
func encodeUnittest(raw []byte) []byte {
	lines := unittestLines(raw)
	counts := make(map[string]int)
	var paths []string
	for _, line := range lines {
		if !bytes.HasPrefix(line, []byte("  File ")) {
			continue
		}
		m := unittestStack.FindSubmatch(line)
		if m != nil && len(m[1]) > 40 {
			path := string(m[1])
			if counts[path] == 0 {
				paths = append(paths, path)
			}
			counts[path]++
		}
	}
	ids := make(map[string]int)
	var out bytes.Buffer
	for _, path := range paths {
		if counts[path] >= 3 {
			id := len(ids) + 1
			ids[path] = id
			fmt.Fprintf(&out, "@LDC-PATH %d %s\n", id, path)
		}
	}
	for i := 0; i < len(lines); {
		if first, ok := parseUnittestPass(lines[i]); ok {
			end := i + 1
			for end < len(lines) {
				next, ok := parseUnittestPass(lines[end])
				if !ok || !bytes.Equal(next.class, first.class) || !bytes.Equal(next.eol, first.eol) {
					break
				}
				end++
			}
			if end-i >= 2 {
				ending := "LF"
				if len(first.eol) == 2 {
					ending = "CRLF"
				}
				fmt.Fprintf(&out, "@LDC-OK %s %d %s\n", first.class, end-i, ending)
				for _, line := range lines[i:end] {
					entry, _ := parseUnittestPass(line)
					out.Write(entry.method)
					out.WriteByte('\n')
				}
			} else {
				out.Write(lines[i])
			}
			i = end
			continue
		}
		if bytes.HasPrefix(lines[i], []byte("  File ")) {
			m := unittestStack.FindSubmatch(lines[i])
			if m != nil && ids[string(m[1])] != 0 {
				fmt.Fprintf(&out, "@LDC-FILE %d %s%s", ids[string(m[1])], m[2], m[3])
				i++
				continue
			}
		}
		out.Write(lines[i])
		i++
	}
	return out.Bytes()
}

// Independently interpret only the emitted view grammar before publication.
// A malformed annotation, duplicate path, unexpected tag, excessive decoded
// length, or ambiguous count prevents compression.
func decodeUnittest(encoded []byte) ([]byte, bool) {
	lines := unittestLines(encoded)
	paths := make(map[int][]byte)
	var out bytes.Buffer
	for i := 0; i < len(lines); i++ {
		line := lines[i]
		switch {
		case bytes.HasPrefix(line, []byte("@LDC-PATH ")):
			idText, path, ok := bytes.Cut(bytes.TrimSuffix(line[len("@LDC-PATH "):], []byte("\n")), []byte(" "))
			id, err := strconv.Atoi(string(idText))
			if !ok || err != nil || id <= 0 || paths[id] != nil || !unittestPath.Match(path) {
				return nil, false
			}
			paths[id] = path
		case bytes.HasPrefix(line, []byte("@LDC-OK ")):
			fields := bytes.Split(bytes.TrimSuffix(line, []byte("\n")), []byte(" "))
			if len(fields) != 4 || !unittestClass.Match(fields[1]) {
				return nil, false
			}
			count, err := strconv.Atoi(string(fields[2]))
			if err != nil || count < 2 || count > len(lines)-i-1 {
				return nil, false
			}
			eol := "\n"
			if string(fields[3]) == "CRLF" {
				eol = "\r\n"
			} else if string(fields[3]) != "LF" {
				return nil, false
			}
			for _, methodLine := range lines[i+1 : i+1+count] {
				method := bytes.TrimSuffix(methodLine, []byte("\n"))
				if !unittestMethod.Match(method) || out.Len()+len(method)*2+len(fields[1])+len(eol)+16 > filterLimit {
					return nil, false
				}
				fmt.Fprintf(&out, "%s (%s.%s) ... ok%s", method, fields[1], method, eol)
			}
			i += count
		case bytes.HasPrefix(line, []byte("@LDC-FILE ")):
			m := unittestFile.FindSubmatch(line)
			if m == nil {
				return nil, false
			}
			id, err := strconv.Atoi(string(m[1]))
			if err != nil || paths[id] == nil {
				return nil, false
			}
			fmt.Fprintf(&out, "  File %s, %s%s", paths[id], m[2], m[3])
		case bytes.HasPrefix(line, []byte(unittestTag)):
			return nil, false
		default:
			out.Write(line)
		}
		if out.Len() > filterLimit {
			return nil, false
		}
	}
	return out.Bytes(), true
}

func compactStderr(raw []byte, previewed int) []byte {
	if previewed < 0 || previewed >= len(raw) || !eligibleUnittest(raw) ||
		(previewed > 0 && raw[previewed-1] != '\n') {
		return raw
	}
	suffix := raw[previewed:]
	body := encodeUnittest(suffix)
	id := nativeID(raw)
	header := []byte(unittestMarker + "Exact Python unittest stderr. @LDC-OK lists passing method names in order: NAME (CLASS.NAME) ... ok, with declared newline. @LDC-FILE keeps exact path and frame details. Use --find 'TEXT' or --grep REGEX for original lines. " + recoveryHint(id) + "\n")
	// The host may clip the middle of combined stdout and stderr. Keep
	// stderr's own exact handle at both edges of its view.
	footer := stderrRecoveryFooter(id)
	after := estimatedTokens(header) + estimatedTokens(body) + estimatedTokens(footer)
	before := estimatedTokens(suffix)
	if len(body)+len(header)+len(footer)+64 >= len(suffix) || before-after < 64 || after*100 > before*85 {
		return raw
	}
	decoded, ok := decodeUnittest(body)
	if !ok || !bytes.Equal(decoded, suffix) || publishNative(raw, id) != nil {
		return raw
	}
	return insertAfterPreview(raw[:previewed], header, append(body, footer...))
}

func stderrRecoveryFooter(id string) []byte {
	return []byte("\n@LDC-END stderr " + recoveryHint(id) + "\n")
}

// Reuse the native bounded read/preview/overflow path. The early preview is
// literal stderr, the final view describes only the unseen suffix, and the
// recovery handle covers the entire stderr stream.
func filterStderr(in io.Reader, out io.Writer) error {
	return filterCore(in, out, compactStderr, pruneRecall, firstPreview, nextPreview)
}
