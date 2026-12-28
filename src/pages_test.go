package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

func testPagedRows(n int) ([]byte, [][]byte) {
	rawRows := make([][]byte, 0, n)
	for i := 0; i < n; i++ {
		extra := ""
		if i%3 == 1 {
			extra = ",\"optional\":null"
		}
		if i%3 == 2 {
			extra = ",\"optional\":\"-\""
		}
		row := fmt.Sprintf("{\"test_case_identifier\":\"case_%04d\",\"source_file_path\":\"src/module_%02d_unittest_data.ts\",\"source_line_number\":%d,\"severity\":\"warning\",\"result_message\":\"verified é — pass, \\\"quoted\\\" @0\",\"precise_value\":%d,\"nested_context\":{\"slot\":%d,\"label\":\"-\"},\"literal_at\":\"@0\"%s}", i, i%8, i+1, uint64(9007199254740993)+uint64(i), i%7, extra)
		rawRows = append(rawRows, []byte(row))
	}
	raw := append([]byte("["), bytes.Join(rawRows, []byte(","))...)
	raw = append(raw, ']', '\r', '\n')
	return raw, rawRows
}

var pageTestHeader = regexp.MustCompile("^Paged records ([0-9]+)-([0-9]+) of ([0-9]+); keys (\\[.*\\]); '-' unquoted = missing$")
var pageTestNext = regexp.MustCompile("recall ([a-f0-9]{32}) (--table-(?:dict-)?page) ([0-9]+)")

// Independent reader of the visible page syntax: parse raw JSON cell lexemes,
// unquoted absence markers and explicit local references. Never call the view
// renderer or its schema parser for reconstruction.
func decodeTestPage(t *testing.T, page []byte) (int, int, int, [][]byte) {
	t.Helper()
	lines := bytes.Split(page, []byte("\n"))
	header := pageTestHeader.FindSubmatch(lines[0])
	if header == nil {
		t.Fatalf("bad page header: %s", lines[0])
	}
	first, _ := strconv.Atoi(string(header[1]))
	last, _ := strconv.Atoi(string(header[2]))
	total, _ := strconv.Atoi(string(header[3]))
	var keys []string
	if err := json.Unmarshal(header[4], &keys); err != nil {
		t.Fatal(err)
	}
	dict := map[int][]json.RawMessage{}
	var rows [][]byte
	for _, line := range lines[1:] {
		if bytes.HasPrefix(line, []byte("D")) {
			label, values, ok := bytes.Cut(line, []byte(":"))
			if !ok {
				t.Fatal("invalid dictionary")
			}
			col, err := strconv.Atoi(string(label[1:]))
			if err != nil || col < 0 || col >= len(keys) {
				t.Fatal("invalid dictionary column")
			}
			var vals []json.RawMessage
			if err = json.Unmarshal(values, &vals); err != nil {
				t.Fatal(err)
			}
			dict[col] = vals
			continue
		}
		if !bytes.HasPrefix(line, []byte("[")) || !bytes.HasSuffix(line, []byte("]")) || bytes.HasPrefix(line, []byte("[full output:")) || bytes.HasPrefix(line, []byte("[next rows:")) {
			continue
		}
		row := line[1 : len(line)-1]
		var fields [][]byte
		for col, key := range keys {
			if len(row) == 0 {
				t.Fatal("missing visible cell")
			}
			var cell []byte
			var used int
			if row[0] == '-' && (len(row) == 1 || row[1] == ',') {
				used = 1 // missing
			} else if row[0] == '@' {
				delim := bytes.IndexByte(row, ',')
				if delim < 0 {
					delim = len(row)
				}
				used = delim
				n, err := strconv.Atoi(string(row[1:used]))
				list := dict[col]
				if err != nil || n < 0 || n >= len(list) {
					t.Fatal("invalid reference")
				}
				cell = list[n]
			} else {
				reader := json.NewDecoder(bytes.NewReader(row))
				var value json.RawMessage
				if err := reader.Decode(&value); err != nil {
					t.Fatalf("invalid literal: %v", err)
				}
				used = int(reader.InputOffset())
				cell = value
			}
			if cell != nil {
				encodedKey, _ := json.Marshal(key)
				field := append(bytes.Clone(encodedKey), ':')
				fields = append(fields, append(field, cell...))
			}
			row = row[used:]
			if col < len(keys)-1 {
				if len(row) == 0 || row[0] != ',' {
					t.Fatal("missing delimiter")
				}
				row = row[1:]
			}
		}
		if len(row) != 0 {
			t.Fatal("extra cells")
		}
		decoded := append([]byte("{"), bytes.Join(fields, []byte(","))...)
		rows = append(rows, append(decoded, '}'))
	}
	if last-first+1 != len(rows) {
		t.Fatal("page row count mismatch")
	}
	return first, last, total, rows
}

func TestCompactPagesWholeResultAndRecall(t *testing.T) {
	isolatedRecall(t)
	raw, want := testPagedRows(140)
	output := compactPagedTable(raw, 0)
	if !bytes.HasPrefix(output, []byte("Paged records ")) || !bytes.Contains(output, []byte("Unquoted @n")) {
		t.Fatalf("expected bounded dictionary view: %.100s", output)
	}
	hash := nativeID(raw)
	gotFull, err := engine([]string{"recall", hash, "--full"}, nil)
	if err != nil || !bytes.Equal(gotFull, raw) {
		t.Fatalf("full bytes differ: %v", err)
	}
	var actual [][]byte
	for {
		if len(output) > tablePageBytes {
			t.Fatalf("oversize page: %d", len(output))
		}
		first, last, total, rows := decodeTestPage(t, output)
		if first != len(actual)+1 || total != len(want) {
			t.Fatal("page coordinate mismatch")
		}
		actual = append(actual, rows...)
		next := pageTestNext.FindSubmatch(output)
		if last == total {
			if next != nil {
				t.Fatal("unexpected continuation")
			}
			break
		}
		if next == nil || string(next[1]) != hash || string(next[3]) != strconv.Itoa(last+1) {
			t.Fatal("incorrect continuation")
		}
		output, err = engine([]string{"recall", hash, string(next[2]), string(next[3])}, nil)
		if err != nil {
			t.Fatal(err)
		}
	}
	if len(actual) != len(want) {
		t.Fatal("missing records")
	}
	for i := range want {
		if !bytes.Equal(actual[i], want[i]) {
			t.Fatalf("field, literal, numeric lexeme or order changed at row %d:\ngot %s\nwant %s", i, actual[i], want[i])
		}
	}
	for _, args := range [][]string{{"--table-page", "0"}, {"--table-dict-page", "141"}, {"--table-page", "NaN"}, {"--table-page"}, {"--table-page", "1", "extra"}} {
		if data, err := engine(append([]string{"recall", hash}, args...), nil); err == nil || len(data) != 0 {
			t.Fatalf("invalid page accepted: %v", args)
		}
	}
}

func uniquePagedRows(n int, longKeys bool) []byte {
	var rows []string
	for i := 0; i < n; i++ {
		if longKeys {
			rows = append(rows, fmt.Sprintf("{\"longer_validation_identifier_field_for_test_inventory\":\"case-%d\",\"source_input_process_inventory_identifier_name\":\"path-%d\",\"long_diagnostic_record_number_for_build_inventory\":%d}", i, i, i))
		} else {
			rows = append(rows, fmt.Sprintf("{\"id\":\"api_member_%03d_%s\",\"doc\":\"%s unique definition %d\",\"ref\":\"%s-%d\"}", i, strings.Repeat("Name", 13), strings.Repeat("Distinct member metadata and documentation in a public fixture. ", 5), i, strings.Repeat("reference-", 12), i))
		}
	}
	return []byte(strings.Join(rows, "\n") + "\n")
}

func TestCompactPagesCostGateAndPassThrough(t *testing.T) {
	isolatedRecall(t)
	short, _ := testPagedRows(4)
	raw, _ := testPagedRows(140)
	sparse := uniquePagedRows(195, false)
	// A repetitive key schema with unique cells favors simple pages.
	plain := uniquePagedRows(140, true)
	plan := selectTablePlan(plain, parseRows(plain), nativeID(plain))
	if plan.first == nil || !bytes.HasPrefix(plan.first, []byte("Paged records ")) || !bytes.Contains(plan.first, []byte(" --table-page ")) || bytes.Contains(plan.first, []byte("Unquoted @n")) {
		t.Fatalf("expected cheaper plain page plan: %.120s", plan.first)
	}
	fixtures := map[string][]byte{
		"short":                   short,
		"unique sparse inventory": sparse,
		"malformed":               raw[:len(raw)-5],
		"duplicate key":           []byte(strings.Repeat("{\"id\":1,\"id\":2,\"msg\":\"abc repeated fields\"}\n", 30)),
		"reordered key":           []byte(strings.Repeat("{\"a\":1,\"b\":\"repeated field\"}\n{\"b\":\"repeated field\",\"a\":2}\n", 30)),
		"large record":            []byte(strings.Repeat("{\"msg\":\""+strings.Repeat("x", 5000)+"\"}\n", 4)),
		"sensitive":               []byte(strings.Repeat("{\"api_key\":\"synthetic-example\",\"msg\":\"repeated\"}\n", 60)),
		"binary":                  append(bytes.Clone(raw), 0),
		"invalid utf8":            append(bytes.Clone(raw), 0xff),
	}
	for name, fixture := range fixtures {
		t.Run(name, func(t *testing.T) {
			if got := compactPagedTable(fixture, 0); !bytes.Equal(got, fixture) {
				t.Fatalf("unprofitable or unsafe bytes changed: %.160s", got)
			}
		})
	}
	// Raw preview already emitted: never follow it with a structured view.
	if !bytes.Equal(compactPagedTable(raw, 80), raw) {
		t.Fatal("preview changed")
	}
	paths, _ := filepath.Glob(filepath.Join(recallDir(), "entries", "*.gz"))
	if len(paths) > 0 {
		t.Fatalf("fallback stored data: %v", paths)
	}
	t.Setenv("LODECUT_RECALL_DISABLE", "1")
	if !bytes.Equal(compactPagedTable(raw, 0), raw) {
		t.Fatal("recall-disabled emitted transformed view")
	}
	t.Setenv("LODECUT_RECALL_DISABLE", "")
	broken := filepath.Join(t.TempDir(), "not-directory")
	if err := os.WriteFile(broken, []byte("x"), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("LODECUT_STATE_DIR", broken)
	if !bytes.Equal(compactPagedTable(raw, 0), raw) {
		t.Fatal("transformed without successful retention")
	}
}

func TestSelectivePagesPreviewOnly(t *testing.T) {
	isolatedRecall(t)
	raw := uniquePagedRows(195, false)
	if !bytes.Equal(compactPagedTable(raw, 0), raw) {
		t.Fatal("baseline unexpectedly admitted exhaustive pages")
	}
	preview := compactSelectiveTable(raw, 0)
	if bytes.Equal(preview, raw) || !bytes.Contains(preview, []byte("Selective preview")) {
		t.Fatal("selective view missing")
	}
	first, last, total, shown := decodeTestPage(t, preview)
	if first != 1 || last >= total || total != 195 || len(shown) != last {
		t.Fatal("preview coordinates")
	}
	id := nativeID(raw)
	full, err := engine([]string{"recall", id, "--full"}, nil)
	if err != nil || !bytes.Equal(full, raw) {
		t.Fatalf("exact original not recovered: %v", err)
	}
	next := pageTestNext.FindSubmatch(preview)
	if next == nil {
		t.Fatal("continuation missing")
	}
	following, err := engine([]string{"recall", id, string(next[2]), string(next[3])}, nil)
	if err != nil {
		t.Fatal(err)
	}
	start, _, _, _ := decodeTestPage(t, following)
	if start != last+1 {
		t.Fatal("continuation wrong")
	}
	for _, in := range [][]byte{raw[:len(raw)-10], []byte(strings.Repeat("{\"api_key\":\"synthetic-example\",\"msg\":\"repeated\"}\n", 60)), []byte(strings.Repeat("{\"msg\":\""+strings.Repeat("x", 5000)+"\"}\n", 4))} {
		if got := compactSelectiveTable(in, 0); !bytes.Equal(got, in) {
			t.Fatal("unsafe/malformed/oversize changed")
		}
	}
	t.Setenv("LODECUT_RECALL_DISABLE", "1")
	if !bytes.Equal(compactSelectiveTable(raw, 0), raw) {
		t.Fatal("disabled recovery transformed")
	}
}

// Real ripgrep summary events put data before type. Exact lookup can accept
// that without changing strict table presentation or allowing duplicate keys.
func TestLookupReorderedSearchEvents(t *testing.T) {
	raw := []byte("{\"type\":\"begin\",\"data\":{\"path\":\"a\"}}\n{\"type\":\"match\",\"data\":{}}\n{\"type\":\"end\",\"data\":{}}\n{\"data\":{},\"type\":\"summary\"}\n")
	if parseRows(raw) != nil {
		t.Fatal("strict presentation changed")
	}
	result, err := lookupRows(raw, `[["group",[],"type"]]`)
	if err != nil || string(result) != "[{\"groups\":[[\"begin\",1],[\"match\",1],[\"end\",1],[\"summary\",1]],\"hits\":4}]\n" {
		t.Fatalf("query: %s %v", result, err)
	}
	dup := bytes.Replace(raw, []byte(`"data":{},"type":"summary"`), []byte(`"type":"summary","type":"match"`), 1)
	if parseLookupTable(dup) != nil {
		t.Fatal("duplicate admitted")
	}
}
