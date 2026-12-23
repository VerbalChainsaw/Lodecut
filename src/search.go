package main

import (
	"bytes"
	"encoding/json"
	"unicode"
	"unicode/utf8"
)

const (
	searchViewMarker = "@LDC-RG-1 Exact rg rows; each @LDC-FILE JSON path prefixes following original line numbers and text until the next @LDC-FILE."
	searchFileMarker = "@LDC-FILE "
)

// Only a rooted Windows drive colon may appear inside the file path. Treat
// every other colon as the path/line separator, never as part of a filename.
// Numeric-only path strings are ambiguous with searches without filenames.
func searchDriveRoot(path []byte) bool {
	return len(path) >= 3 &&
		((path[0] >= 'a' && path[0] <= 'z') || (path[0] >= 'A' && path[0] <= 'Z')) &&
		path[1] == ':' && (path[2] == '\\' || path[2] == '/')
}

func validSearchPath(path []byte) bool {
	if len(path) == 0 || !utf8.Valid(path) || bytes.ContainsAny(path, "<>|?*\"") {
		return false
	}
	part := path
	if searchDriveRoot(path) {
		part = path[2:]
	}
	if bytes.ContainsRune(part, ':') {
		return false
	}
	hasNonDigit := false
	for _, r := range string(path) {
		if unicode.IsControl(r) || unicode.Is(unicode.Cf, r) {
			return false
		}
		if r < '0' || r > '9' {
			hasNonDigit = true
		}
	}
	return hasNonDigit
}

// The remainder contains its original decimal line number, colon, match bytes
// and EOL. Never remove a carriage return before LF or rewrite Unicode text.
func validSearchRowTail(tail []byte) bool {
	if len(tail) < 3 || tail[0] < '1' || tail[0] > '9' || tail[len(tail)-1] != '\n' {
		return false
	}
	i := 1
	for i < len(tail) && tail[i] >= '0' && tail[i] <= '9' {
		i++
	}
	if i >= len(tail) || tail[i] != ':' {
		return false
	}
	return true
}

// A complete input must have rg's flat path:number:text lines. Parse only the
// first delimiter after a possible drive prefix, since the match may itself
// contain arbitrary colons and numbers.
func parseSearchRow(line []byte) (path, tail []byte, ok bool) {
	start := 0
	if searchDriveRoot(line) {
		start = 2
	}
	separator := bytes.IndexByte(line[start:], ':')
	if separator < 0 {
		return nil, nil, false
	}
	separator += start
	path, tail = line[:separator], line[separator+1:]
	return path, tail, validSearchPath(path) && validSearchRowTail(tail)
}

func searchSafeText(raw []byte) bool {
	if len(raw) < 512 || !eligibleNative(raw) || hasFoldMarkers(raw) ||
		bytes.Contains(raw, []byte("@LDC-")) || bytes.Contains(raw, []byte("@RTK-")) || raw[len(raw)-1] != '\n' {
		return false
	}
	for i, r := range string(raw) {
		if r == '\r' {
			if i+1 == len(raw) || raw[i+1] != '\n' {
				return false
			}
		} else if (unicode.IsControl(r) && r != '\n' && r != '\t') || unicode.Is(unicode.Cf, r) {
			return false
		}
	}
	return true
}

// Prefix one explicit JSON path per contiguous group. Each following row is
// the precise original tail, so group order, duplicates, line numbers, match
// bytes and mixed LF/CRLF survive. No dictionary aliases or semantic filtering.
func encodeSearch(raw []byte) ([]byte, bool) {
	var out bytes.Buffer
	var prior []byte
	for len(raw) > 0 {
		lineEnd := bytes.IndexByte(raw, '\n')
		if lineEnd < 0 {
			return nil, false
		}
		line := raw[:lineEnd+1]
		raw = raw[lineEnd+1:]
		path, tail, ok := parseSearchRow(line)
		if !ok {
			return nil, false
		}
		if !bytes.Equal(path, prior) {
			encoded, err := json.Marshal(string(path))
			if err != nil {
				return nil, false
			}
			out.WriteString(searchFileMarker)
			out.Write(encoded)
			out.WriteByte('\n')
			prior = path
		}
		out.Write(tail)
		if out.Len() > filterLimit {
			return nil, false
		}
	}
	return out.Bytes(), true
}

// Independently decode the emitted group grammar before publishing a view.
// Reject empty groups, malformed path headers, unrecognized rows or output
// exceeding the existing raw capture limit.
func decodeSearch(encoded []byte) ([]byte, bool) {
	var out bytes.Buffer
	var path []byte
	haveRow := false
	for len(encoded) > 0 {
		lineEnd := bytes.IndexByte(encoded, '\n')
		if lineEnd < 0 {
			return nil, false
		}
		line := encoded[:lineEnd+1]
		encoded = encoded[lineEnd+1:]
		if bytes.HasPrefix(line, []byte(searchFileMarker)) {
			if len(path) > 0 && !haveRow {
				return nil, false
			}
			var decoded string
			if err := json.Unmarshal(line[len(searchFileMarker):lineEnd], &decoded); err != nil ||
				!validSearchPath([]byte(decoded)) {
				return nil, false
			}
			path = []byte(decoded)
			haveRow = false
			continue
		}
		if len(path) == 0 || !validSearchRowTail(line) || out.Len()+len(path)+1+len(line) > filterLimit {
			return nil, false
		}
		out.Write(path)
		out.WriteByte(':')
		out.Write(line)
		haveRow = true
	}
	if !haveRow {
		return nil, false
	}
	return out.Bytes(), true
}

// Search is a complete, successful stdout path only. A preview, uncertain
// grammar or small/unprofitable result stays raw, with no added persistence.
func compactSearch(raw []byte, previewed int) []byte {
	if previewed != 0 || !searchSafeText(raw) {
		return raw
	}
	body, ok := encodeSearch(raw)
	if !ok {
		return raw
	}
	id := nativeID(raw)
	var view bytes.Buffer
	view.WriteString(searchViewMarker)
	view.WriteByte('\n')
	view.WriteString(recoveryHint(id))
	view.WriteByte('\n')
	view.Write(body)
	if view.Len()+64 >= len(raw) {
		return raw
	}
	before, after := estimatedTokens(raw), estimatedTokens(view.Bytes())
	if before-after < 64 || after*100 > before*80 {
		return raw
	}
	decoded, ok := decodeSearch(body)
	if !ok || !bytes.Equal(decoded, raw) || publishNative(raw, id) != nil {
		return raw
	}
	return view.Bytes()
}
