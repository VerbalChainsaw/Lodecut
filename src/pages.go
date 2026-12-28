package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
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
