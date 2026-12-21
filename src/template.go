package main

import (
	"bytes"
	"fmt"
	"regexp"
	"strings"
)

// Only literal progress records with varying ASCII decimal fields are eligible.
// Every field is retained verbatim (including leading zeroes), and record order
// remains explicit. Unknown or diagnostic-bearing lines stay on the original path.
var numericProgress = regexp.MustCompile("(?i)^[ \\t]*(?:compiling |building |processing |running |downloading |\\[[0-9]+/[0-9]+\\] building )")
var diagnosticWords = regexp.MustCompile("(?i)\\b(?:error|errors|warning|warn|fail|failed|failure|assertion|panic|fatal|exception|traceback|expected|actual)\\b")

type decimalRecord struct {
	literals []string
	values   []string
	ending   string
}

func splitDecimalRecord(line []byte) (decimalRecord, bool) {
	var record decimalRecord
	if len(line) > 2048 || !numericProgress.Match(line) || diagnosticWords.Match(line) || bytes.ContainsAny(line, "{}\x1b") {
		return record, false
	}
	text := string(line)
	if strings.HasSuffix(text, "\r\n") {
		record.ending = "\r\n"
	} else if strings.HasSuffix(text, "\n") {
		record.ending = "\n"
	} else {
		return record, false
	}
	text = strings.TrimSuffix(text, record.ending)
	start := 0
	for i := 0; i < len(text); {
		if text[i] < '0' || text[i] > '9' {
			i++
			continue
		}
		record.literals = append(record.literals, text[start:i])
		j := i + 1
		for j < len(text) && text[j] >= '0' && text[j] <= '9' {
			j++
		}
		if j-i > 64 || len(record.values) == 16 {
			return decimalRecord{}, false
		}
		record.values = append(record.values, text[i:j])
		start = j
		i = j
	}
	if len(record.values) == 0 {
		return decimalRecord{}, false
	}
	record.literals = append(record.literals, text[start:])
	return record, true
}

func sameDecimalShape(a, b decimalRecord) bool {
	if a.ending != b.ending || len(a.literals) != len(b.literals) {
		return false
	}
	for i, literal := range a.literals {
		if literal != b.literals[i] {
			return false
		}
	}
	return true
}

// factorNumeric emits a bounded, reversible presentation of a consecutive
// group. It removes redundant literal text rather than dropping records.
func factorNumeric(lines [][]byte, start int) ([]byte, int) {
	first, ok := splitDecimalRecord(lines[start])
	if !ok {
		return nil, start
	}
	records := []decimalRecord{first}
	end := start + 1
	rawSize := len(lines[start])
	for end < len(lines) && len(records) < 4096 {
		next, ok := splitDecimalRecord(lines[end])
		if !ok || !sameDecimalShape(first, next) {
			break
		}
		records = append(records, next)
		rawSize += len(lines[end])
		end++
	}
	if len(records) < 12 {
		return nil, end
	}

	// Share a placeholder only when its exact decimal spelling agrees for
	// every source record. Constant values stay as literal template text.
	fields := make([]int, len(first.values))
	var columns []int
	constant := make([]bool, len(fields))
	for i := range fields {
		constant[i] = true
		for _, r := range records[1:] {
			if r.values[i] != first.values[i] {
				constant[i] = false
				break
			}
		}
		if constant[i] {
			continue
		}
		existing := -1
		for j, source := range columns {
			equal := true
			for _, r := range records {
				if r.values[i] != r.values[source] {
					equal = false
					break
				}
			}
			if equal {
				existing = j
				break
			}
		}
		if existing < 0 {
			existing = len(columns)
			columns = append(columns, i)
		}
		fields[i] = existing
	}
	if len(columns) == 0 {
		return nil, end
	}

	// Check exact reconstruction from the shared field mapping before
	// publishing any compact representation.
	for row, r := range records {
		var reconstructed strings.Builder
		for field, literal := range first.literals[:len(first.values)] {
			reconstructed.WriteString(literal)
			if constant[field] {
				reconstructed.WriteString(first.values[field])
			} else {
				reconstructed.WriteString(r.values[columns[fields[field]]])
			}
		}
		reconstructed.WriteString(first.literals[len(first.values)])
		reconstructed.WriteString(first.ending)
		if reconstructed.String() != string(lines[start+row]) {
			return nil, end
		}
	}
	var out bytes.Buffer
	fmt.Fprintf(&out, "[%d ordered progress records; template uses numbered fields, substitute exact values below]\n", len(records))
	for field, literal := range first.literals[:len(first.values)] {
		out.WriteString(literal)
		if constant[field] {
			out.WriteString(first.values[field])
		} else {
			fmt.Fprintf(&out, "{%d}", fields[field]+1)
		}
	}
	out.WriteString(first.literals[len(first.values)])
	out.WriteByte('\n')
	if len(columns) == 1 {
		out.WriteString("[{1} values in record order; retain leading zeroes]\n")
		for i, r := range records {
			if i > 0 {
				if i%24 == 0 {
					out.WriteByte('\n')
				} else {
					out.WriteByte(' ')
				}
			}
			out.WriteString(r.values[columns[0]])
		}
		out.WriteByte('\n')
	} else {
		fmt.Fprintf(&out, "[%d values per record, fields {1} through {%d} in order; one row per record]\n", len(columns), len(columns))
		for _, r := range records {
			for j, col := range columns {
				if j > 0 {
					out.WriteByte(' ')
				}
				out.WriteString(r.values[col])
			}
			out.WriteByte('\n')
		}
	}
	out.WriteString("[end progress records]\n")
	// Guard small byte changes before the outer whole-output profit check.
	if out.Len()+96 >= rawSize*85/100 {
		return nil, end
	}
	return out.Bytes(), end
}
