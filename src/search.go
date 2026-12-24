package main

import (
	"bytes"
	"encoding/json"
	"strings"
	"unicode"
	"unicode/utf8"
)

const (
	searchViewMarker     = "@LDC-RG-1 Exact rg rows; each @LDC-FILE JSON path prefixes following original line numbers and text until the next @LDC-FILE."
	searchRootViewMarker = "@LDC-RG-2 Exact rg rows. Path = @LDC-ROOT prefix + @F part + optional @LDC-TAIL suffix. Original line numbers and text follow each @F."
	searchRootMarker     = "@LDC-ROOT "
	searchTailMarker     = "@LDC-TAIL "
	searchShortMarker    = "@F "
	searchFileMarker     = "@LDC-FILE "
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

// Factor a literal common directory and optionally a shared final filename.
// No path normalization or case folding. The existing per-file format wins
// when the added metadata cannot repay its cost.
func searchCommonAffixes(raw []byte) (root, tail []byte) {
	var prior []byte
	groups := 0
	for len(raw) > 0 {
		at := bytes.IndexByte(raw, '\n')
		if at < 0 {
			return nil, nil
		}
		path, _, ok := parseSearchRow(raw[:at+1])
		if !ok {
			return nil, nil
		}
		raw = raw[at+1:]
		if bytes.Equal(prior, path) {
			continue
		}
		prior = path
		groups++
		if groups == 1 {
			at := bytes.LastIndexAny(path, "/\\") + 1
			root, tail = path[:at], path[at:]
			if len(tail) < 12 {
				tail = nil
			}
		} else {
			n := 0
			for n < min(len(root), len(path)) && root[n] == path[n] {
				n++
			}
			root = root[:bytes.LastIndexAny(root[:n], "/\\")+1]
		}
		if !bytes.HasSuffix(path, tail) || len(path) < len(root)+len(tail) {
			tail = nil
		}
		if len(root) < 16 {
			return nil, nil
		}
	}
	if groups < 3 {
		return nil, nil
	}
	return root, tail
}

// Prefix one JSON path per contiguous group, optionally factoring one
// shared directory and filename. Row order, duplicates and raw LF/CRLF survive.
func encodeSearch(raw, root, suffix []byte) ([]byte, bool) {
	var out bytes.Buffer
	marker := searchFileMarker
	if len(root) > 0 {
		marker = searchShortMarker
		out.WriteString(searchRootMarker)
		out.Write(encodeRaw(string(root)))
		out.WriteByte('\n')
		if len(suffix) > 0 {
			out.WriteString(searchTailMarker)
			out.Write(encodeRaw(string(suffix)))
			out.WriteByte('\n')
		}
	}
	var prior []byte
	for len(raw) > 0 {
		lineEnd := bytes.IndexByte(raw, '\n')
		if lineEnd < 0 {
			return nil, false
		}
		line := raw[:lineEnd+1]
		raw = raw[lineEnd+1:]
		path, tail, ok := parseSearchRow(line)
		if !ok || !bytes.HasPrefix(path, root) || !bytes.HasSuffix(path, suffix) || len(path) < len(root)+len(suffix) {
			return nil, false
		}
		if !bytes.Equal(path, prior) {
			out.WriteString(marker)
			out.Write(encodeRaw(string(path[len(root) : len(path)-len(suffix)])))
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
	var root, suffix string
	marker := searchFileMarker
	if rest, found := bytes.CutPrefix(encoded, []byte(searchRootMarker)); found {
		line, remainder, ok := bytes.Cut(rest, []byte("\n"))
		if !ok || json.Unmarshal(line, &root) != nil || !validSearchPath([]byte(root)) ||
			len(root) < 16 || !strings.ContainsAny(root[len(root)-1:], "/\\") {
			return nil, false
		}
		encoded = remainder
		marker = searchShortMarker
		if rest, found := bytes.CutPrefix(encoded, []byte(searchTailMarker)); found {
			line, remainder, ok := bytes.Cut(rest, []byte("\n"))
			if !ok || json.Unmarshal(line, &suffix) != nil || len(suffix) < 12 ||
				strings.ContainsAny(suffix, "/\\") {
				return nil, false
			}
			encoded = remainder
		}
	}
	haveRow := false
	for len(encoded) > 0 {
		lineEnd := bytes.IndexByte(encoded, '\n')
		if lineEnd < 0 {
			return nil, false
		}
		line := encoded[:lineEnd+1]
		encoded = encoded[lineEnd+1:]
		if bytes.HasPrefix(line, []byte(marker)) {
			if len(path) > 0 && !haveRow {
				return nil, false
			}
			var decoded string
			if err := json.Unmarshal(line[len(marker):lineEnd], &decoded); err != nil ||
				(decoded == "" && suffix == "") || !validSearchPath([]byte(root+decoded+suffix)) {
				return nil, false
			}
			path = []byte(root + decoded + suffix)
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
	id := nativeID(raw)
	hint := recoveryHint(id)
	var best, body []byte
	before, bestTokens := 0, 0
	try := func(marker string, root, suffix []byte) {
		encoded, ok := encodeSearch(raw, root, suffix)
		if !ok || len(marker)+len(hint)+len(encoded)+66 >= len(raw) {
			return
		}
		view := []byte(marker + "\n" + hint + "\n")
		view = append(view, encoded...)
		if before == 0 {
			before = estimatedTokens(raw)
		}
		after := estimatedTokens(view)
		if before-after >= 64 && after*100 <= before*80 && (best == nil || after < bestTokens) {
			best, body, bestTokens = view, encoded, after
		}
	}
	try(searchViewMarker, nil, nil)
	if root, suffix := searchCommonAffixes(raw); root != nil {
		try(searchRootViewMarker, root, suffix)
	}
	if best == nil {
		return raw
	}
	decoded, ok := decodeSearch(body)
	if !ok || !bytes.Equal(decoded, raw) || publishNative(raw, id) != nil {
		return raw
	}
	return best
}
