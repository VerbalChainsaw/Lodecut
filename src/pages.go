package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math/big"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

// Every page is independently decodable. The byte ceiling is deliberately
// stricter than a token ceiling: no learned tokenizer in the native hook path.
const tablePageBytes = 3600
const tablePageMaxRows = 256

type pageDictionary struct {
	entries []string
	ids     map[string]int
}

func makeDictionaries(t *schemaRows, start, end int) []pageDictionary {
	dicts := make([]pageDictionary, len(t.keys))
	for col := range t.keys {
		counts := map[string]int{}
		var order []string
		for _, cells := range t.cells[start:end] {
			if col >= len(cells) || cells[col] == nil {
				continue
			}
			value := string(cells[col])
			if counts[value] == 0 {
				order = append(order, value)
			}
			counts[value]++
		}
		ids := map[string]int{}
		var entries []string
		savings := 0
		for _, value := range order {
			n := counts[value]
			if n < 2 {
				continue
			}
			key := "@" + strconv.Itoa(len(entries))
			cost := estimatedTokens([]byte(value))
			ref := estimatedTokens([]byte(key))
			gain := n*(cost-ref) - cost - 1
			if gain <= 1 || n*(len(value)-len(key)) <= len(value)+1 {
				continue
			}
			savings += gain
			ids[value] = len(entries)
			entries = append(entries, value)
		}
		if savings >= 8 {
			dicts[col] = pageDictionary{entries: entries, ids: ids}
		}
	}
	return dicts
}

func renderTablePage(t *schemaRows, id string, start, end int, dictionary bool) []byte {
	var b bytes.Buffer
	keys, _ := json.Marshal(t.keys)
	fmt.Fprintf(&b, "Paged records %d-%d of %d; keys %s; '-' unquoted = missing\n", start+1, end, len(t.cells), keys)
	var dicts []pageDictionary
	if dictionary {
		dicts = makeDictionaries(t, start, end)
		any := false
		for _, d := range dicts {
			any = any || len(d.entries) > 0
		}
		if any {
			b.WriteString("Unquoted @n uses the zero-based dictionary for that column.\n")
			for col, d := range dicts {
				if len(d.entries) > 0 {
					fmt.Fprintf(&b, "D%d:[%s]\n", col, strings.Join(d.entries, ","))
				}
			}
		}
	}
	for _, cells := range t.cells[start:end] {
		b.WriteByte('[')
		for col := range t.keys {
			if col != 0 {
				b.WriteByte(',')
			}
			if col >= len(cells) || cells[col] == nil {
				b.WriteByte('-')
				continue
			}
			if dictionary {
				if v, ok := dicts[col].ids[string(cells[col])]; ok {
					fmt.Fprintf(&b, "@%d", v)
					continue
				}
			}
			b.Write(cells[col])
		}
		b.WriteString("]\n")
	}
	b.WriteString(recoveryHint(id))
	b.WriteByte('\n')
	if end < len(t.cells) {
		option := "--table-page"
		if dictionary {
			option = "--table-dict-page"
		}
		fmt.Fprintf(&b, "[next rows: %s recall %s %s %d]\n", recallProgram(), id, option, end+1)
	}
	return b.Bytes()
}

// Search a modest number of rows, verifying the actual rendered byte bound.
// Dictionary selection may change at different page lengths; a feasible page
// is retained regardless of whether the selected length is globally optimal.
func boundedTablePage(t *schemaRows, id string, start int, dictionary bool) ([]byte, int, error) {
	return boundedTablePageLimit(t, id, start, dictionary, tablePageBytes)
}

func boundedTablePageLimit(t *schemaRows, id string, start int, dictionary bool, limit int) ([]byte, int, error) {
	if start < 0 || start >= len(t.cells) {
		return nil, start, fmt.Errorf("table page row out of range")
	}
	lo, hi := start+1, min(start+tablePageMaxRows, len(t.cells))
	var best []byte
	end := start
	for lo <= hi {
		mid := (lo + hi) / 2
		p := renderTablePage(t, id, start, mid, dictionary)
		if len(p) <= limit {
			best, end = p, mid
			lo = mid + 1
		} else {
			hi = mid - 1
		}
	}
	if best == nil {
		return nil, start, fmt.Errorf("single record exceeds page bound; exact original is available via --full")
	}
	return best, end, nil
}

// Whole-result cost, including the commands necessary to follow every page.
// Unlike a first-page ratio this accounts for repeated schema, recovery hints,
// and path/hash tokens in each new request. The native baseline deliberately
// excludes the extra commands for native JSON paging so that it is favorable
// to the existing workflow. No tokenizer/dependency is required in the hook.
type tablePagePlan struct {
	first []byte
	cost  int
	pages int
}

func pageCommand(id, option string, row int) string {
	return fmt.Sprintf("%s recall %s %s %d", recallProgram(), id, option, row)
}

func planTablePages(t *schemaRows, id string, dictionary bool) tablePagePlan {
	plan := tablePagePlan{cost: pageInitialCost()}
	option := "--table-page"
	if dictionary {
		option = "--table-dict-page"
	}
	for start := 0; start < len(t.cells); {
		page, end, err := boundedTablePage(t, id, start, dictionary)
		if err != nil || end <= start {
			return tablePagePlan{}
		}
		if start == 0 {
			plan.first = page
		} else {
			plan.cost += estimatedTokens([]byte(pageCommand(id, option, start+1) + "; exit $LASTEXITCODE"))
		}
		plan.cost += estimatedTokens(page)
		plan.pages++
		start = end
	}
	return plan
}

func pageInitialCost() int {
	// Producer capture is common to native paging and this explicit filter.
	// Charge the separate filter invocation (including path), even when the
	// caller pipes a live producer rather than filtering a captured file.
	return estimatedTokens([]byte("python -c \"import sys;sys.stdout.buffer.write(open('captured.json','rb').read())\" | & " +
		quote(filepath.Join(appDir(), "lodecut.exe")) + " filter --table-pages; exit $LASTEXITCODE"))
}

func nativeTableCost(t *schemaRows) int {
	// Estimate minified JSON, never count incidental pretty printing as a gain.
	// Compact preserves values, escapes and numeric lexemes.
	var row bytes.Buffer
	cost := 0
	for _, raw := range t.raw {
		row.Reset()
		if err := json.Compact(&row, raw); err != nil {
			return 0
		}
		cost += estimatedTokens(row.Bytes())
	}
	// Array commas and NDJSON newlines are each conservatively one token.
	return cost + len(t.raw) - 1
}

// Every record must fit independently so a continuation never promises an
// impossible page, even if the first page is profitable.
func tableRowsFit(t *schemaRows, id string) bool {
	for i := range t.cells {
		if len(renderTablePage(t, id, i, i+1, false)) > tablePageBytes {
			return false
		}
	}
	return true
}

func selectTablePlan(raw []byte, t *schemaRows, id string) tablePagePlan {
	if !tableRowsFit(t, id) {
		return tablePagePlan{}
	}
	base := min(estimatedTokens(raw), nativeTableCost(t))
	best := planTablePages(t, id, false)
	dict := planTablePages(t, id, true)
	if dict.first != nil && (best.first == nil || dict.cost < best.cost) {
		best = dict
	}
	// When a whole ordinary table fits the same byte ceiling, it also competes.
	// It conveys all rows and avoids a redundant page legend/continuation.
	whole := append(bytes.Clone(tableLog(raw)), []byte("\n"+recoveryHint(id)+"\n")...)
	if len(whole) <= tablePageBytes {
		candidate := tablePagePlan{first: whole, cost: estimatedTokens(whole) + pageInitialCost(), pages: 1}
		if best.first == nil || candidate.cost < best.cost {
			best = candidate
		}
	}
	// A cheap lexical estimate is not BPE. Demand a meaningful margin over
	// the favorable native baseline, including all page costs, before storing.
	if best.first == nil || base-best.cost < 64 || best.cost*100 > base*80 {
		return tablePagePlan{}
	}
	return best
}

func compactPagedTable(raw []byte, already int) []byte {
	if already != 0 || len(raw) < 512 || !eligibleNative(raw) {
		return raw
	}
	t := parseRows(raw)
	if t == nil {
		return raw
	}
	id := nativeID(raw)
	plan := selectTablePlan(raw, t, id)
	if plan.first == nil || len(plan.first) >= len(raw) {
		return raw
	}
	if publishNative(raw, id) != nil {
		return raw
	}
	return plan.first
}

// Explicit selective intent only: an investigator may need a few records,
// not every continuation. Do not weaken the exhaustive --pages cost gate.
// The first page is independently decodable, while later pages and exact raw
// recall reuse the same retained object. There is no claim of net savings if
// the user subsequently requests everything.
func compactSelectiveTable(raw []byte, already int) []byte {
	if already != 0 || len(raw) < 512 || !eligibleNative(raw) {
		return raw
	}
	t := parseRows(raw)
	if t == nil {
		return raw
	}
	id := nativeID(raw)
	rowsFit := tableRowsFit(t, id)
	note := "Selective preview only; for a few facts use --grep REGEX, for all records use the continuation or --full. Full-result savings not promised.\n"
	if !rowsFit {
		// A later oversized record need not prevent a useful bounded first
		// preview. Never advertise a complete page walk in this case.
		note = "Selective preview only; some records exceed page bounds, continuation not offered. Use --grep REGEX for exact matching lines or --full for the complete original. Full-result savings not promised.\n"
	}
	var best []byte
	var covered int
	var bestDict bool
	for _, dict := range []bool{false, true} {
		page, end, e := boundedTablePageLimit(t, id, 0, dict, tablePageBytes-len(note))
		if e != nil || end >= len(t.cells) {
			continue
		}
		if best == nil || end > covered || end == covered && estimatedTokens(page) < estimatedTokens(best) {
			best, covered, bestDict = page, end, dict
		}
	}
	if best == nil {
		return raw
	}
	if !rowsFit {
		option := "--table-page"
		if bestDict {
			option = "--table-dict-page"
		}
		// The renderer produced this exact suffix when covered < total.
		hint := []byte(fmt.Sprintf("[next rows: %s]\n", pageCommand(id, option, covered+1)))
		if !bytes.HasSuffix(best, hint) {
			return raw
		}
		best = bytes.TrimSuffix(best, hint)
	}
	best = append(best, []byte(note)...)
	base := min(estimatedTokens(raw), nativeTableCost(t))
	cost := estimatedTokens(best) + pageInitialCost()
	if len(best) >= len(raw) || base-cost < 64 || cost*100 > base*80 {
		return raw
	}
	if publishNative(raw, id) != nil {
		return raw
	}
	return best
}

// Catalog is an explicit human investigation view. Do not send a page of
// unrelated records merely to reveal the schema. Preserve the original only
// when its complete successful result is eligible and the manifest is cheaper.
func compactCatalog(raw []byte, already int) []byte {
	if already != 0 || len(raw) < 512 || !eligibleNative(raw) {
		return raw
	}
	t := parseLookupTable(raw)
	if t == nil {
		return raw
	}
	id := nativeID(raw)
	keys, _ := json.Marshal(t.keys)
	var b bytes.Buffer
	fmt.Fprintf(&b, "%s: %d records; fields %s\n", t.format, len(t.cells), keys)
	b.WriteString("No rows sampled; --lookup get/count/related/select/sum/group.\n")
	b.WriteString(pickRecoveryHint(id))
	b.WriteByte('\n')
	base := min(estimatedTokens(raw), nativeTableCost(t))
	cost := estimatedTokens(b.Bytes()) + pageInitialCost()
	if b.Len() >= len(raw) || base-cost < 64 || cost*100 > base*80 {
		return raw
	}
	if publishNative(raw, id) != nil {
		return raw
	}
	return b.Bytes()
}

// Known query in the same command: use the completed producer exactly once.
// The explicit human view is profitable only with its real recovery hint.
func compactQuery(raw []byte, already int, spec string) ([]byte, bool) {
	if already != 0 || len(raw) < 512 || !eligibleNative(raw) {
		return raw, false
	}
	result, err := lookupRows(raw, spec)
	if err != nil {
		return raw, false
	}
	id := nativeID(raw)
	result = append(result, []byte(pickRecoveryHint(id)+"\n")...)
	base := estimatedTokens(raw)
	cost := estimatedTokens(result) + pageInitialCost()
	if len(result) >= len(raw) || base-cost < 64 || cost*100 > base*80 {
		return raw, false
	}
	if publishNative(raw, id) != nil {
		return raw, false
	}
	return result, true
}

func tablePageRecall(raw []byte, id, path string, args []string) ([]byte, error) {
	if len(args) != 4 {
		return nil, fmt.Errorf("use recall HASH --table-page ROW or --table-dict-page ROW (1-based)")
	}
	row, err := strconv.Atoi(args[3])
	if err != nil || row < 1 {
		return nil, fmt.Errorf("table page requires a positive row")
	}
	t := parseRows(raw)
	if t == nil {
		return nil, fmt.Errorf("not a supported array or NDJSON")
	}
	page, _, err := boundedTablePage(t, id, row-1, args[2] == "--table-dict-page")
	if err == nil {
		now := time.Now()
		_ = os.Chtimes(path, now, now)
	}
	return page, err
}

// Exact string field equality across a retained structured result. This is a
// manual human-readable selection, not a machine JSON response. Never create
// a second recovery object or re-run the producer. Missing/null are not strings.
func selectedRowsRecall(raw []byte, path string, args []string) ([]byte, error) {
	if len(args) < 5 || !asciiKey.MatchString(args[3]) {
		return nil, fmt.Errorf("use recall HASH --rows FIELD VALUE [VALUE ...]")
	}
	t := parseRows(raw)
	if t == nil {
		return nil, fmt.Errorf("original is not a supported ordered array or NDJSON; use --full")
	}
	field, ok := t.index[args[3]]
	if !ok {
		return nil, fmt.Errorf("unknown selection field; use --full to inspect original")
	}
	values := map[string][]int{}
	hits := make([]int, len(args)-4)
	for i, value := range args[4:] {
		if len(value) > 512 || !utf8.ValidString(value) {
			return nil, fmt.Errorf("row selector must be valid UTF-8 within 512 bytes")
		}
		values[value] = append(values[value], i)
	}
	selection := &schemaRows{keys: t.keys, index: t.index, format: t.format}
	var indices []int
	for i, cells := range t.cells {
		if field >= len(cells) || len(cells[field]) == 0 || cells[field][0] != '"' {
			continue
		}
		var value string
		if json.Unmarshal(cells[field], &value) != nil {
			return nil, fmt.Errorf("invalid original string")
		}
		matches := values[value]
		if len(matches) == 0 {
			continue
		}
		for _, j := range matches {
			hits[j]++
		}
		selection.cells = append(selection.cells, cells)
		indices = append(indices, i+1)
	}
	render := func(dictionary bool) []byte {
		var b bytes.Buffer
		keys, _ := json.Marshal(t.keys)
		counts, _ := json.Marshal(hits)
		fmt.Fprintf(&b, "Selected %d/%d rows; hits=%s; keys=%s; '-'=missing\n", len(indices), len(t.cells), counts, keys)
		var dicts []pageDictionary
		if dictionary && len(indices) > 1 {
			dicts = makeDictionaries(selection, 0, len(indices))
			for _, dict := range dicts {
				if len(dict.entries) > 0 {
					b.WriteString("@n = zero-based D-column entry\n")
					break
				}
			}
			for col, dict := range dicts {
				if len(dict.entries) > 0 {
					fmt.Fprintf(&b, "D%d:[%s]\n", col, strings.Join(dict.entries, ","))
				}
			}
		}
		for i, cells := range selection.cells {
			fmt.Fprintf(&b, "%d:[", indices[i])
			for col := range t.keys {
				if col > 0 {
					b.WriteByte(',')
				}
				if col >= len(cells) || cells[col] == nil {
					b.WriteByte('-')
				} else {
					if dicts != nil {
						if v, ok := dicts[col].ids[string(cells[col])]; ok {
							fmt.Fprintf(&b, "@%d", v)
							continue
						}
					}
					b.Write(cells[col])
				}
			}
			b.WriteString("]\n")
		}
		return b.Bytes()
	}
	plain, dict := render(false), render(true)
	if len(dict) < len(plain) && estimatedTokens(dict) < estimatedTokens(plain) {
		plain = dict
	}
	if len(plain) > filterLimit {
		return nil, fmt.Errorf("selected view exceeds the original result bound; use --table-page or --full")
	}
	now := time.Now()
	_ = os.Chtimes(path, now, now)
	return plain, nil
}

// A typed, bounded, read-only batch of exact string predicates and projected
// fields. The result is ordinary JSON, with missing fields omitted, null
// retained, original ordinals and exact numeric lexemes. No model or producer
// is asked to infer or rerun anything.
func lookupRowsRecall(raw []byte, path string, args []string) ([]byte, error) {
	if len(args) != 4 {
		return nil, fmt.Errorf("use recall HASH --lookup JSON_OPERATIONS")
	}
	out, err := lookupRows(raw, args[3])
	if err == nil {
		now := time.Now()
		_ = os.Chtimes(path, now, now)
	}
	return out, err
}

// Parse and validate the entire shape before a query can start a producer.
// Field membership and cell types require the actual completed result.
func parseLookupOps(spec string) ([][]json.RawMessage, error) {
	var ops [][]json.RawMessage
	if len(spec) > 65536 || !utf8.ValidString(spec) || json.Unmarshal([]byte(spec), &ops) != nil || len(ops) == 0 {
		return nil, fmt.Errorf("lookup requires get/count/related/select/sum/group tuples")
	}
	for _, op := range ops {
		var kind string
		if len(op) < 2 || json.Unmarshal(op[0], &kind) != nil {
			return nil, fmt.Errorf("invalid lookup operation")
		}
		if kind == "select" {
			if _, err := parseBatchSelection(op); err != nil {
				return nil, err
			}
			continue
		}
		var where [][]json.RawMessage
		if json.Unmarshal(op[1], &where) != nil ||
			(len(where) == 0 && (kind != "sum" && kind != "group" || where == nil)) {
			return nil, fmt.Errorf("invalid lookup operation or predicate")
		}
		if (kind == "get" || kind == "sum" || kind == "group") && len(op) == 3 || kind == "count" && len(op) == 2 || kind == "related" && len(op) == 4 {
		} else {
			return nil, fmt.Errorf("invalid lookup operation; use get, count, related, sum or group")
		}
		seen := map[string]bool{}
		for _, pair := range where {
			var field, value string
			if len(pair) != 2 || len(pair[0]) == 0 || len(pair[1]) == 0 || pair[0][0] != '"' || pair[1][0] != '"' ||
				json.Unmarshal(pair[0], &field) != nil || json.Unmarshal(pair[1], &value) != nil || !asciiKey.MatchString(field) || len(value) > 512 || seen[field] {
				return nil, fmt.Errorf("invalid or duplicate lookup string predicate")
			}
			seen[field] = true
		}
		if kind == "count" {
			continue
		}
		projection := 2
		if kind == "related" || kind == "group" {
			var field string
			if len(op[2]) == 0 || op[2][0] != '"' || json.Unmarshal(op[2], &field) != nil || !asciiKey.MatchString(field) {
				return nil, fmt.Errorf("invalid related/group field")
			}
			if kind == "group" {
				continue
			}
			projection = 3
		}
		var fields []string
		if json.Unmarshal(op[projection], &fields) != nil || len(fields) == 0 || len(fields) > 32 {
			return nil, fmt.Errorf("invalid lookup projection")
		}
		seen = map[string]bool{}
		for _, field := range fields {
			if !asciiKey.MatchString(field) || seen[field] {
				return nil, fmt.Errorf("invalid or duplicate projected field")
			}
			seen[field] = true
		}
	}
	return ops, nil
}

func lookupRows(raw []byte, spec string) ([]byte, error) {
	operations, err := parseLookupOps(spec)
	if err != nil {
		return nil, err
	}
	t := parseLookupTable(raw)
	if t == nil {
		return nil, fmt.Errorf("original is not a supported ordered array or NDJSON; use --full")
	}
	type matchedRow struct {
		Ordinal int                        `json:"ordinal"`
		Values  map[string]json.RawMessage `json:"values"`
	}
	type groupCount struct {
		Value string `json:"value"`
		Count int    `json:"count"`
	}
	type answer struct {
		Sums     map[string]json.RawMessage `json:"sums,omitempty"`
		Groups   *[][2]any                  `json:"groups,omitempty"`
		Hits     int                        `json:"hits"`
		Rows     *[]matchedRow              `json:"rows,omitempty"`
		SeedHits *int                       `json:"seed_hits,omitempty"`
	}
	var out bytes.Buffer
	out.WriteByte('[')
	for i, op := range operations {
		var kind string
		var where [][]json.RawMessage
		// Shape and string types were validated before any data lookup.
		_ = json.Unmarshal(op[0], &kind)
		if kind == "select" {
			encoded, err := batchSelectRows(t, op, filterLimit-out.Len()-3)
			if err != nil {
				return nil, err
			}
			if i > 0 {
				out.WriteByte(',')
			}
			out.Write(encoded)
			continue
		}
		_ = json.Unmarshal(op[1], &where)
		predicates := map[int]string{}
		for _, pair := range where {
			var field, value string
			if len(pair) != 2 || len(pair[0]) == 0 || len(pair[1]) == 0 ||
				pair[0][0] != '"' || pair[1][0] != '"' ||
				json.Unmarshal(pair[0], &field) != nil || json.Unmarshal(pair[1], &value) != nil || len(value) > 512 {
				return nil, fmt.Errorf("invalid lookup string predicate")
			}
			col, ok := t.index[field]
			if _, duplicate := predicates[col]; !ok || duplicate {
				return nil, fmt.Errorf("unknown or duplicate lookup predicate field")
			}
			predicates[col] = value
		}
		var fields []string
		joinCol := -1
		projection := 2
		if kind == "related" {
			var join string
			if len(op[2]) == 0 || op[2][0] != '"' || json.Unmarshal(op[2], &join) != nil {
				return nil, fmt.Errorf("related requires a string join field")
			}
			var ok bool
			joinCol, ok = t.index[join]
			if !ok {
				return nil, fmt.Errorf("unknown related join field")
			}
			projection = 3
		}
		groupCol := -1
		if kind == "group" {
			var field string
			_ = json.Unmarshal(op[2], &field)
			var ok bool
			groupCol, ok = t.index[field]
			if !ok {
				return nil, fmt.Errorf("unknown group field")
			}
		}
		if kind != "count" && kind != "group" {
			if json.Unmarshal(op[projection], &fields) != nil || len(fields) == 0 {
				return nil, fmt.Errorf("get requires projected fields")
			}
			seen := map[string]bool{}
			for _, field := range fields {
				if _, ok := t.index[field]; !ok || seen[field] {
					return nil, fmt.Errorf("unknown or duplicate projected field")
				}
				seen[field] = true
			}
		}
		// String predicates deliberately never coerce missing, null or numeric values.
		matches := func(cells []json.RawMessage) bool {
			for col, expected := range predicates {
				var value string
				if col >= len(cells) || len(cells[col]) == 0 || cells[col][0] != '"' ||
					json.Unmarshal(cells[col], &value) != nil || value != expected {
					return false
				}
			}
			return true
		}
		var seedHits *int
		if joinCol >= 0 {
			// Same-snapshot semijoin: find seed rows and then all rows sharing
			// their join values. Preserve original ordering and no duplicate
			// rows even when multiple seed records share the same value.
			joinKeys := map[string]bool{}
			n := 0
			for _, cells := range t.cells {
				if !matches(cells) {
					continue
				}
				var value string
				if joinCol >= len(cells) || len(cells[joinCol]) == 0 || cells[joinCol][0] != '"' ||
					json.Unmarshal(cells[joinCol], &value) != nil {
					return nil, fmt.Errorf("related seed has missing or non-string join value")
				}
				joinKeys[value] = true
				n++
			}
			seedHits = &n
			matches = func(cells []json.RawMessage) bool {
				var value string
				return joinCol < len(cells) && len(cells[joinCol]) > 0 && cells[joinCol][0] == '"' &&
					json.Unmarshal(cells[joinCol], &value) == nil && joinKeys[value]
			}
		}
		matched := []matchedRow{}
		hits := 0
		projectedBytes := 0
		sums := map[string]*big.Int{}
		if kind == "sum" {
			for _, field := range fields {
				sums[field] = new(big.Int)
			}
		}
		groups := []groupCount{}
		groupIndex := map[string]int{}
		for rowIndex, cells := range t.cells {
			if !matches(cells) {
				continue
			}
			hits++
			if kind == "sum" {
				for _, field := range fields {
					col := t.index[field]
					if col >= len(cells) || len(cells[col]) == 0 || len(cells[col]) > 128 {
						return nil, fmt.Errorf("sum requires bounded integer values in every matched row")
					}
					v, ok := new(big.Int).SetString(string(cells[col]), 10)
					if !ok {
						return nil, fmt.Errorf("sum requires bounded integer values in every matched row")
					}
					sums[field].Add(sums[field], v)
				}
			} else if kind == "group" {
				var val string
				if groupCol >= len(cells) || len(cells[groupCol]) == 0 || cells[groupCol][0] != '"' || json.Unmarshal(cells[groupCol], &val) != nil {
					return nil, fmt.Errorf("group requires string values in every matched row")
				}
				if i, ok := groupIndex[val]; ok {
					groups[i].Count++
				} else {
					projectedBytes += len(cells[groupCol]) + 48
					if projectedBytes+out.Len() > filterLimit {
						return nil, fmt.Errorf("group output exceeds result bound")
					}
					groupIndex[val] = len(groups)
					groups = append(groups, groupCount{val, 1})
				}
			} else if kind != "count" {
				row := matchedRow{Ordinal: rowIndex + 1, Values: map[string]json.RawMessage{}}
				for _, field := range fields {
					col := t.index[field]
					if col < len(cells) && cells[col] != nil {
						projectedBytes += len(field) + len(cells[col]) + 5
						row.Values[field] = cells[col]
					}
				}
				projectedBytes += 40
				if projectedBytes+out.Len() > filterLimit {
					return nil, fmt.Errorf("lookup output exceeds result bound; reduce projection")
				}
				matched = append(matched, row)
			}
		}
		item := answer{Hits: hits, SeedHits: seedHits}
		if kind == "sum" {
			item.Sums = map[string]json.RawMessage{}
			for field, value := range sums {
				item.Sums[field] = json.RawMessage(value.String())
			}
		} else if kind == "group" {
			// Compact, ordinary JSON tuples [string,count] avoid repeating two
			// property names for every group; first occurrence order is retained.
			tuples := make([][2]any, 0, len(groups))
			for _, g := range groups {
				tuples = append(tuples, [2]any{g.Value, g.Count})
			}
			item.Groups = &tuples
		} else if kind != "count" {
			item.Rows = &matched
		}
		encoded, err := json.Marshal(item)
		if err != nil || len(encoded)+out.Len()+3 > filterLimit {
			return nil, fmt.Errorf("lookup output exceeds result bound")
		}
		if i > 0 {
			out.WriteByte(',')
		}
		out.Write(encoded)
	}
	out.WriteString("]\n")
	return out.Bytes(), nil
}

// A batch shares the selection column and projected field names across many
// exact string values. Request order is semantic; each absent value has an
// empty match group. Raw JSON cell values preserve numbers and nested types.
type batchSelection struct {
	field  string
	values []string
	fields []string
}

func parseBatchSelection(op []json.RawMessage) (batchSelection, error) {
	var q batchSelection
	if len(op) != 4 || json.Unmarshal(op[1], &q.field) != nil || !asciiKey.MatchString(q.field) ||
		json.Unmarshal(op[2], &q.values) != nil || len(q.values) == 0 || len(q.values) > 128 ||
		json.Unmarshal(op[3], &q.fields) != nil || len(q.fields) == 0 || len(q.fields) > 32 {
		return q, fmt.Errorf("select requires field, 1-128 distinct string values, and 1-32 projected fields")
	}
	// Go's JSON decoder accepts null into a string without an error. Reject it
	// explicitly rather than silently interpreting a null selector as "".
	var rawValues []json.RawMessage
	_ = json.Unmarshal(op[2], &rawValues)
	seen := map[string]bool{}
	for i, value := range q.values {
		if len(rawValues[i]) == 0 || rawValues[i][0] != '"' || len(value) > 512 || seen[value] {
			return q, fmt.Errorf("invalid or repeated select value")
		}
		seen[value] = true
	}
	seen = map[string]bool{}
	for _, field := range q.fields {
		if !asciiKey.MatchString(field) || seen[field] {
			return q, fmt.Errorf("invalid or repeated select field")
		}
		seen[field] = true
	}
	return q, nil
}

func batchSelectRows(t *schemaRows, op []json.RawMessage, limit int) ([]byte, error) {
	q, err := parseBatchSelection(op)
	if err != nil {
		return nil, err
	}
	keyCol, ok := t.index[q.field]
	if !ok {
		return nil, fmt.Errorf("unknown select predicate field")
	}
	cols := make([]int, len(q.fields))
	for i, field := range q.fields {
		col, ok := t.index[field]
		if !ok {
			return nil, fmt.Errorf("unknown select projected field")
		}
		cols[i] = col
	}
	requested := map[string]int{}
	groups := make([][]json.RawMessage, len(q.values))
	for i, value := range q.values {
		requested[value] = i
		groups[i] = []json.RawMessage{}
	}
	// One scan, not one full table scan per ID. Every row keeps its original
	// 1-based ordinal. Missing projection cells use a null placeholder plus
	// an explicit list of 1-based field positions; actual null has no marker.
	size := 0
	for i, cells := range t.cells {
		var value string
		if keyCol >= len(cells) || len(cells[keyCol]) == 0 || cells[keyCol][0] != '"' ||
			json.Unmarshal(cells[keyCol], &value) != nil {
			continue
		}
		group, ok := requested[value]
		if !ok {
			continue
		}
		vals := make([]json.RawMessage, len(cols))
		var missing []int
		for j, col := range cols {
			if col >= len(cells) || cells[col] == nil {
				missing = append(missing, j+1)
			} else {
				vals[j] = cells[col]
			}
		}
		row := []any{i + 1, vals}
		if len(missing) != 0 {
			row = append(row, missing)
		}
		encoded, err := json.Marshal(row)
		size += len(encoded) + 1
		if err != nil || size > limit {
			return nil, fmt.Errorf("select output exceeds result bound; reduce projection")
		}
		groups[group] = append(groups[group], encoded)
	}
	encoded, err := json.Marshal(struct {
		Fields  []string            `json:"fields"`
		Matches [][]json.RawMessage `json:"matches_by_selector"`
	}{q.fields, groups})
	if err != nil || len(encoded) > limit {
		return nil, fmt.Errorf("select output exceeds result bound; reduce projection")
	}
	return encoded, nil
}
