package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"regexp"
	"sort"
)

// Manual mode only: table output is for people/models, never a drop-in JSON
// document. Keep values as raw JSON lexemes (no float64 conversions), reject
// duplicate keys; presentation modes also reject order changes. "-" means missing; it cannot be a
// serialized JSON value, and the string "-" still has quotes. Original framing,
// indentation, escapes and line endings are always available from exact recall.
var asciiKey = regexp.MustCompile("^[A-Za-z_][A-Za-z0-9_.-]{0,63}$")

type schemaRows struct {
	format string
	keys   []string
	index  map[string]int
	raw    []json.RawMessage
	cells  [][]json.RawMessage
}

func parseRows(raw []byte) *schemaRows { return parseRowsMode(raw, true) }

// Exact typed lookup does not depend on object key order. RG's summary event
// reverses the usual type/data order; rejecting that valid JSON would force
// every search response raw. Keep older presentation modes strict.
func parseLookupTable(raw []byte) *schemaRows { return parseRowsMode(raw, false) }

func parseRowsMode(raw []byte, ordered bool) *schemaRows {
	top := bytes.TrimSpace(raw)
	if len(top) == 0 {
		return nil
	}
	var rows []json.RawMessage
	format := "NDJSON"
	switch top[0] {
	case '[':
		format = "JSON array"
		dec := json.NewDecoder(bytes.NewReader(top))
		if token, err := dec.Token(); err != nil || token != json.Delim('[') {
			return nil
		}
		for dec.More() {
			var row json.RawMessage
			if len(rows) >= 8192 || dec.Decode(&row) != nil || len(row) == 0 || row[0] != '{' {
				return nil
			}
			rows = append(rows, row)
		}
		if _, err := dec.Token(); err != nil {
			return nil
		}
		if _, err := dec.Token(); err != io.EOF {
			return nil
		}
	case '{':
		if bytes.Count(top, []byte("\n")) > 8191 {
			return nil
		}
		for _, l := range bytes.Split(top, []byte("\n")) {
			if len(bytes.TrimSpace(l)) == 0 {
				continue
			}
			rows = append(rows, l)
		}
	default:
		return nil
	}
	if len(rows) < 4 || len(rows) > 8192 {
		return nil
	}
	index := map[string]int{}
	keys := []string{}

	// Build the schema first. Permit new keys only at the end of the established
	// ordering; an explicit raw fallback is preferable to guessing a field order.
	rowCells := make([][]json.RawMessage, 0, len(rows))
	for _, row := range rows {
		d := json.NewDecoder(bytes.NewReader(row))
		open, e := d.Token()
		if e != nil || open != json.Delim('{') {
			return nil
		}
		var cells []json.RawMessage
		last := -1
		var seen map[int]bool
		if !ordered {
			seen = map[int]bool{}
		}
		for d.More() {
			key, e := d.Token()
			k, ok := key.(string)
			if e != nil || !ok || !asciiKey.MatchString(k) {
				return nil
			}
			n, exists := index[k]
			if !exists {
				if len(keys) >= 32 {
					return nil
				}
				n = len(keys)
				index[k] = n
				keys = append(keys, k)
			}
			if ordered {
				if n <= last {
					return nil
				}
			} else {
				if seen[n] {
					return nil
				}
				seen[n] = true
			}
			last = n
			var value json.RawMessage
			if d.Decode(&value) != nil {
				return nil
			}
			if bytes.ContainsAny(value, "\r\n") {
				var b bytes.Buffer
				if json.Compact(&b, value) != nil {
					return nil
				}
				value = b.Bytes()
			}
			for len(cells) <= n {
				cells = append(cells, nil)
			}
			cells[n] = value
		}
		if end, e := d.Token(); e != nil || end != json.Delim('}') {
			return nil
		}
		if _, e := d.Token(); e != io.EOF {
			return nil
		}
		rowCells = append(rowCells, cells)
	}
	if len(keys) == 0 {
		return nil
	}
	return &schemaRows{format, keys, index, rows, rowCells}
}
func tableLog(raw []byte) []byte {
	t := parseRows(raw)
	if t == nil {
		return raw
	}
	var rendered bytes.Buffer
	keys, format, rows, rowCells := t.keys, t.format, t.raw, t.cells
	header, _ := json.Marshal(keys)
	fmt.Fprintf(&rendered, "%s: %d rows; keys %s; '-' unquoted = missing\n", format, len(rows), header)
	for _, cells := range rowCells {
		rendered.WriteByte('[')
		for i := range keys {
			if i > 0 {
				rendered.WriteByte(',')
			}
			if i < len(cells) && cells[i] != nil {
				rendered.Write(cells[i])
			} else {
				rendered.WriteByte('-')
			}
		}
		rendered.WriteString("]\n")
	}
	return rendered.Bytes()
}

func compactTable(buf []byte, already int) []byte {
	// A structured table cannot follow a raw progress preview; defer the preview
	// in explicit table mode. Binary, credential-like data and oversized streams
	// share the normal pass-through contract.
	if already != 0 || len(buf) < 512 || !eligibleNative(buf) {
		return buf
	}
	return publishIfUseful(buf, 0, tableLog(buf))
}

func outlineLog(raw []byte) []byte {
	t := parseRows(raw)
	if t == nil {
		return raw
	}
	severity, ok := t.index["severity"]
	if !ok {
		return raw
	}
	_, path := t.index["path"]
	_, test := t.index["test"]
	if !path && !test {
		return raw
	}
	counts := map[string]int{}
	var warnings bytes.Buffer
	for i, cells := range t.cells {
		if severity >= len(cells) {
			return raw
		}
		var level string
		if json.Unmarshal(cells[severity], &level) != nil {
			return raw
		}
		switch level {
		case "info", "pass", "debug", "ok":
		case "warning", "warn":
			warnings.Write(t.raw[i])
			warnings.WriteByte('\n')
		default:
			return raw
		}
		counts[level]++
	}
	levels := make([]string, 0, len(counts))
	for key := range counts {
		levels = append(levels, key)
	}
	sort.Strings(levels)
	var b bytes.Buffer
	fmt.Fprintf(&b, "Typed evidence: %d ordered %s records.", len(t.raw), t.format)
	for _, v := range levels {
		fmt.Fprintf(&b, " %s=%d", v, counts[v])
	}
	b.WriteByte('\n')
	if warnings.Len() > 0 {
		b.WriteString("Warnings (verbatim records):\n")
		b.Write(warnings.Bytes())
	}
	b.WriteString("Exact local rows: recall HASH --path PATH, --test NAME, --severity LEVEL or --line N. Use the hash below.\n")
	return b.Bytes()
}
func compactOutline(buf []byte, already int) []byte {
	if already != 0 || len(buf) < 512 || !eligibleNative(buf) {
		return buf
	}
	return publishIfUseful(buf, 0, outlineLog(buf))
}
func queryRows(raw []byte, fields map[string]string) ([]byte, error) {
	t := parseRows(raw)
	if t == nil {
		return nil, fmt.Errorf("not a supported array of records or NDJSON stream")
	}
	for k := range fields {
		if _, ok := t.index[k]; !ok {
			return nil, fmt.Errorf("no field %q in these records", k)
		}
	}
	var b bytes.Buffer
	for i, row := range t.cells {
		match := true
		for k, value := range fields {
			n := t.index[k]
			if n >= len(row) || row[n] == nil {
				match = false
				break
			}
			if k == "line" {
				if string(row[n]) != value {
					match = false
					break
				}
			} else {
				var s string
				if json.Unmarshal(row[n], &s) != nil || string(row[n]) == "null" || s != value {
					match = false
					break
				}
			}
		}
		if match {
			b.Write(bytes.TrimSpace(t.raw[i]))
			b.WriteByte('\n')
		}
	}
	return b.Bytes(), nil
}
