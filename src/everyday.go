package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// Views for the output of any command, chosen by what the output is and not by
// the command's name: JSON, search results and logs. Source code, diffs and
// anything that is not clearly one of the three stay as they are.

const everydayMinimum = 2 * 1024

// A command that already picks lines or fields wants exactly those.
var picksLines = regexp.MustCompile(`(?i)(?:^|[\s|;&(])(?:e?grep|rg|ag|findstr|select-string|sls|awk|sed|jq|yq|cut|uniq|sort|wc|git)(?:\.exe)?(?:\s|$)`)

// A command that is likely to print a secret is neither stored nor shortened.
var everydayPrivate = regexp.MustCompile(`(?i)secret|passwd|password|credential|api[-_]?key|\.env\b|\.pem\b|\btoken|(?:^|[;&|(]\s*)(?:env|printenv|set|export|declare)\b|\benv:|\benvironment\b|GetEnvironmentVariables|process\.env|os\.environ`)

// A list of names and values, as PowerShell prints variables in a table or as
// JSON. The scan for secrets looks for "name = value".
var everydayNamed = regexp.MustCompile(`(?im)(?:password|passwd|secret|token|api_?key|credential|connection_?string)[a-z0-9_]*(?:[ \t]{2,}\S|"\s*,\s*"?value"?\s*:)`)

func everydayEligible(command string, raw []byte) bool {
	if everydayPrivate.MatchString(command) || !eligibleNative(raw) || everydayNamed.Match(raw) {
		return false
	}
	knownEligible = raw
	return true
}

// The output of any command that has ended, for an agent that lets Lodecut replace
// it. session is empty where another agent may have seen the earlier output.
func everyday(session, key, command string, raw []byte) []byte {
	if len(raw) < shownMinimum || strings.HasSuffix(strings.TrimSpace(command), "# raw") || !everydayEligible(command, raw) || deliveredBefore() {
		return raw
	}
	if ago, same := alreadyShown(session, key, raw); same {
		lines := bytes.Count(bytes.TrimRight(raw, "\n"), []byte("\n")) + 1
		note := []byte(fmt.Sprintf("[Lodecut: the same %d lines as this command printed %s. If its result is not above any more, read it below.]", lines, ago))
		if view := publishIfUseful(raw, 0, note); len(view) < len(raw) {
			return view
		}
	}
	return everydayView(command, raw)
}

const oversizedView = 10000

const searchHint = "[In place of --full below: --about \"WORDS\" finds the closest lines, --grep REGEX --context 2 the exact ones.]\n"

// Output that is too large for the agent, which would show its first lines and
// a file name. A summary with everything unusual says more in less.
func oversized(command string, raw []byte) []byte {
	if !everydayEligible(command, raw) {
		return nil
	}
	if view := everydayView(command, raw); len(view) < len(raw) && len(view) <= oversizedView {
		return view
	}
	root := jsonParse(raw)
	if root == nil {
		if short := excerpt(raw); short != nil {
			if view := publishIfUseful(raw, 0, append(short, searchHint...)); len(view) <= oversizedView {
				return view
			}
		}
		return nil
	}
	var out strings.Builder
	fmt.Fprintf(&out, "[Lodecut: an outline of %d bytes of JSON, too large to show]\n", len(raw))
	root.outline(&out, "", 3)
	out.WriteString("\n" + searchHint)
	if view := publishIfUseful(raw, 0, []byte(out.String())); len(view) <= oversizedView {
		return view
	}
	return nil
}

const (
	excerptHead    = 6
	excerptTail    = 4
	excerptTrouble = 8
	excerptLine    = 140
	excerptFiles   = 25
)

// Any other text that is too large to show: where it begins and ends, the
// lines that mention a problem, and for a search which files it found.
func excerpt(raw []byte) []byte {
	text := strings.TrimRight(string(ansiCode.ReplaceAll(raw, nil)), "\r\n")
	lines := strings.Split(text, "\n")
	if len(lines) < 2*(excerptHead+excerptTail) {
		return nil
	}
	var out strings.Builder
	fmt.Fprintf(&out, "[Lodecut: %d lines, too large to show. Here are the first and last lines", len(lines))
	put := func(at int) {
		line := strings.TrimRight(lines[at], " \t\r")
		if len(line) > excerptLine {
			line = strings.ToValidUTF8(line[:excerptLine], "") + "..."
		}
		fmt.Fprintf(&out, "%d: %s\n", at+1, line)
	}
	var files []string
	hits := map[string]int{}
	for _, line := range lines {
		row := pathMatch.FindStringSubmatch(line)
		if row == nil {
			continue
		}
		if hits[row[1]]++; hits[row[1]] == 1 {
			files = append(files, row[1])
		}
	}
	var trouble []int
	problems := 0
	if len(files) > 0 && len(files)*3 < len(lines)*2 && len(hits) > 1 {
		total := 0
		for _, n := range hits {
			total += n
		}
		if total*10 < len(lines)*9 {
			files = nil
		}
	} else {
		files = nil
	}
	if files == nil {
		for at := excerptHead; at < len(lines)-excerptTail; at++ {
			if len(lines[at]) < 500 && supplementDiagnostic.MatchString(lines[at]) {
				if problems++; len(trouble) < excerptTrouble {
					trouble = append(trouble, at)
				}
			}
		}
	}
	switch {
	case files != nil:
		out.WriteString(" and the matches per file.]\n")
	case len(trouble) > 0:
		fmt.Fprintf(&out, " and %d of the %d others that mention a problem.]\n", len(trouble), problems)
	default:
		out.WriteString(".]\n")
	}
	for at := 0; at < excerptHead; at++ {
		put(at)
	}
	out.WriteString("...\n")
	for _, at := range trouble {
		put(at)
	}
	if len(trouble) > 0 {
		out.WriteString("...\n")
	}
	for at := len(lines) - excerptTail; at < len(lines); at++ {
		put(at)
	}
	for i, file := range files {
		if i == excerptFiles {
			fmt.Fprintf(&out, " and %d more files", len(files)-i)
			break
		}
		if i > 0 {
			out.WriteString(", ")
		}
		fmt.Fprintf(&out, "%s %d", file, hits[file])
	}
	if files != nil {
		out.WriteByte('\n')
	}
	return []byte(out.String())
}

func everydayView(command string, raw []byte) []byte {
	if len(raw) < everydayMinimum || !eligibleNative(raw) || hasFoldMarkers(raw) {
		return raw
	}
	if view := jsonView(raw); view != nil {
		return publishIfUseful(raw, 0, view)
	}
	if view := pathView(raw); view != nil {
		return publishIfUseful(raw, 0, view)
	}
	if !isLog(logLines(raw)) { // "2026-05-01 14:10:00" is no file name with a line number
		if view := compactSearch(raw, 0); len(view) < len(raw) {
			return view // names without an extension
		}
	}
	if !picksLines.MatchString(command) {
		if view := logView(raw); view != nil {
			return publishIfUseful(raw, 0, view)
		}
	}
	return raw
}

// JSON

type jsonNode struct {
	text   string // a scalar exactly as written
	object bool
	array  bool
	keys   []string // as written, with quotes
	items  []*jsonNode
	size   int // of the one-line form
}

type jsonReader struct {
	data []byte
	at   int
}

func (r *jsonReader) space() {
	for r.at < len(r.data) && bytes.IndexByte([]byte(" \t\r\n"), r.data[r.at]) >= 0 {
		r.at++
	}
}

func (r *jsonReader) scalar() string {
	start := r.at
	if r.data[r.at] == '"' {
		for r.at++; r.data[r.at] != '"'; r.at++ {
			if r.data[r.at] == '\\' {
				r.at++
			}
		}
		r.at++
		return string(r.data[start:r.at])
	}
	for r.at < len(r.data) && bytes.IndexByte([]byte(" \t\r\n,]}"), r.data[r.at]) < 0 {
		r.at++
	}
	return string(r.data[start:r.at])
}

// The input was checked by json.Valid, so the structure can be trusted.
func (r *jsonReader) node() *jsonNode {
	r.space()
	open := r.data[r.at]
	if open != '{' && open != '[' {
		text := r.scalar()
		return &jsonNode{text: text, size: len(text)}
	}
	node := &jsonNode{object: open == '{', array: open == '['}
	r.at++
	for {
		r.space()
		switch r.data[r.at] {
		case '}', ']':
			r.at++
			node.size += 2
			return node
		case ',':
			r.at++
			continue
		}
		if node.object {
			node.keys = append(node.keys, r.scalar())
			r.space()
			r.at++ // the colon
		}
		item := r.node()
		node.items = append(node.items, item)
		if node.size += item.size + 2; node.object {
			node.size += len(node.keys[len(node.keys)-1]) + 2
		}
	}
}

var jsonPlainKey = regexp.MustCompile(`^"[A-Za-z_$][A-Za-z0-9_$-]*"$`)

func jsonKey(key string) string {
	if jsonPlainKey.MatchString(key) {
		return key[1 : len(key)-1]
	}
	return key
}

func (n *jsonNode) line(out *strings.Builder) {
	switch {
	case n.object:
		out.WriteByte('{')
		for i, item := range n.items {
			if i > 0 {
				out.WriteString(", ")
			}
			out.WriteString(jsonKey(n.keys[i]) + ": ")
			item.line(out)
		}
		out.WriteByte('}')
	case n.array:
		out.WriteByte('[')
		for i, item := range n.items {
			if i > 0 {
				out.WriteString(", ")
			}
			item.line(out)
		}
		out.WriteByte(']')
	default:
		out.WriteString(n.text)
	}
}

func (n *jsonNode) oneLine() string {
	var out strings.Builder
	n.line(&out)
	return out.String()
}

const (
	jsonLineMax   = 160
	jsonRowsMin   = 4
	jsonFieldsMax = 60
)

func (n *jsonNode) write(out *strings.Builder, indent string) {
	if !n.object && !n.array {
		out.WriteString(n.text)
		return
	}
	if n.size <= jsonLineMax {
		n.line(out)
		return
	}
	if n.table(out, indent) {
		return
	}
	inner := indent + " "
	plain := func(i int) bool { return !n.items[i].object && !n.items[i].array }
	open, end := "[", "]"
	if n.object {
		open, end = "{", "}"
	}
	out.WriteString(open)
	width := 0
	for i, item := range n.items {
		key := ""
		if n.object {
			key = jsonKey(n.keys[i]) + ": "
		}
		if width > 0 && width < jsonLineMax && plain(i) {
			out.WriteString(", ") // short values share a line
		} else {
			out.WriteString("\n" + inner)
			width = 0
		}
		out.WriteString(key)
		if plain(i) {
			out.WriteString(item.text)
			width += len(key) + len(item.text) + 2
		} else {
			item.write(out, inner)
			width = 0
		}
	}
	out.WriteString("\n" + indent + end)
}

// A string without quotes, unless it could then be read as something else.
func jsonCell(text string) string {
	if len(text) < 3 || text[0] != '"' {
		return text
	}
	bare := text[1 : len(text)-1]
	if strings.ContainsAny(bare, `|\"`) || strings.TrimSpace(bare) != bare || bare == "-" ||
		strings.ContainsAny(bare[:1], `{[`) || json.Valid([]byte(bare)) {
		return text
	}
	return bare
}

// Objects with mostly the same fields become rows. A field with one value in
// every row is named once.
func (n *jsonNode) table(out *strings.Builder, indent string) bool {
	if !n.array || len(n.items) < jsonRowsMin {
		return false
	}
	var fields []string
	column, filled := map[string]int{}, 0
	for _, row := range n.items {
		if !row.object {
			return false
		}
		seen := map[string]bool{}
		for _, key := range row.keys {
			if seen[key] {
				return false // the same name twice
			}
			seen[key] = true
			if _, known := column[key]; !known {
				column[key] = len(fields)
				fields = append(fields, key)
			}
			filled++
		}
	}
	if len(fields) == 0 || len(fields) > jsonFieldsMax || filled*10 < len(fields)*len(n.items)*6 {
		return false
	}
	cells := make([][]string, len(n.items))
	for i, row := range n.items {
		cells[i] = make([]string, len(fields))
		for f := range cells[i] {
			cells[i][f] = "-"
		}
		for k, item := range row.items {
			text := item.oneLine()
			if !item.object && !item.array {
				text = jsonCell(text)
			}
			cells[i][column[row.keys[k]]] = text
		}
	}
	inner, constant := indent+" ", map[int]bool{}
	fmt.Fprintf(out, "[%d rows, missing fields are -\n", len(n.items))
	var same, names []string
	for f, field := range fields {
		one := cells[0][f] != "-"
		for i := 1; i < len(cells) && one; i++ {
			one = cells[i][f] == cells[0][f]
		}
		if one {
			constant[f] = true
			same = append(same, jsonKey(field)+": "+cells[0][f])
		} else {
			names = append(names, jsonKey(field))
		}
	}
	if len(same) > 0 {
		out.WriteString(inner + "in every row: " + strings.Join(same, " | ") + "\n")
	}
	if len(names) > 0 {
		out.WriteString(inner + strings.Join(names, " | ") + "\n")
		for i := range cells {
			var row []string
			for f, cell := range cells[i] {
				if !constant[f] {
					row = append(row, cell)
				}
			}
			out.WriteString(inner + strings.Join(row, " | ") + "\n")
		}
	}
	out.WriteString(indent + "]")
	return true
}

func jsonDepth(data []byte) int {
	depth, deepest, quoted := 0, 0, false
	for i := 0; i < len(data); i++ {
		switch c := data[i]; {
		case quoted && c == '\\':
			i++
		case c == '"':
			quoted = !quoted
		case quoted:
		case c == '{' || c == '[':
			depth++
			deepest = max(deepest, depth)
		case c == '}' || c == ']':
			depth--
		}
	}
	return deepest
}

// Every value stays exactly as written. Only the layout changes.
func jsonView(raw []byte) []byte {
	root := jsonParse(raw)
	if root == nil {
		return nil
	}
	var out strings.Builder
	out.WriteString("[Lodecut: the same JSON, laid out shorter]\n")
	root.write(&out, "")
	out.WriteByte('\n')
	return []byte(out.String())
}

func jsonParse(raw []byte) *jsonNode {
	data := bytes.TrimSpace(bytes.TrimPrefix(raw, []byte{0xef, 0xbb, 0xbf}))
	if len(data) == 0 || data[0] != '{' && data[0] != '[' || jsonDepth(data) > 100 {
		return nil
	}
	if json.Valid(data) {
		return (&jsonReader{data: data}).node()
	}
	root := &jsonNode{array: true}
	for _, line := range bytes.Split(data, []byte("\n")) {
		if line = bytes.TrimSpace(line); len(line) == 0 {
			continue
		}
		if line[0] != '{' || !json.Valid(line) {
			return nil
		}
		item := (&jsonReader{data: line}).node()
		root.items = append(root.items, item)
		root.size += item.size + 2
	}
	return root
}

const (
	outlineItems = 12
	outlineText  = 60
)

// What a document holds: names, sizes and a first example.
func (n *jsonNode) outline(out *strings.Builder, indent string, depth int) {
	if n.size <= outlineText || !n.object && !n.array {
		text := n.oneLine()
		if len(text) > outlineText {
			text = strings.ToValidUTF8(text[:outlineText], "") + fmt.Sprintf("... (%d characters)", len(text))
		}
		out.WriteString(text)
		return
	}
	inner := indent + " "
	if n.array {
		fmt.Fprintf(out, "[%d items, the first: ", len(n.items))
		n.items[0].outline(out, inner, depth-1)
		out.WriteString("]")
		return
	}
	if depth <= 0 {
		fmt.Fprintf(out, "{%d fields}", len(n.keys))
		return
	}
	fmt.Fprintf(out, "{%d fields\n", len(n.keys))
	for i, item := range n.items {
		if i == outlineItems && len(n.items) > outlineItems+2 {
			fmt.Fprintf(out, "%s... and %d more, the last: %s\n", inner, len(n.items)-i, jsonKey(n.keys[len(n.keys)-1]))
			break
		}
		out.WriteString(inner + jsonKey(n.keys[i]) + ": ")
		if i > 2 && len(n.items) > outlineItems {
			depth = min(depth, 1) // a long list of alike things
		}
		item.outline(out, inner, depth-1)
		out.WriteByte('\n')
	}
	out.WriteString(indent + "}")
}

// Search results without line numbers

const pathText = `^((?:[A-Za-z]:[\\/])?[^\s:*?"<>|]+?\.[A-Za-z0-9]{1,8})`

var (
	pathMatch = regexp.MustCompile(pathText + `:(.*)$`)
	pathNear  = regexp.MustCompile(pathText + `-(\d+-.*)$`) // a context line
	// Rows that would read as this view's own marks, or a name that may be the
	// start of a context line.
	pathMarks = regexp.MustCompile(`^(?:== |-\d|--$)`)
	pathMixed = regexp.MustCompile(`\.\w{1,8}-\d+-`)
)

// "grep -r" prints the file's name on every line. Name it once per group.
func pathView(raw []byte) []byte {
	var out bytes.Buffer
	prior, groups, rows := "", 0, 0
	for _, line := range bytes.Split(bytes.TrimRight(raw, "\r\n"), []byte("\n")) {
		if bytes.Equal(line, []byte("--")) {
			out.WriteString("--\n")
			continue
		}
		row, near := pathMatch.FindSubmatch(line), false
		if row == nil {
			if row, near = pathNear.FindSubmatch(line), true; row == nil {
				return nil
			}
		}
		if !near && pathMarks.Match(row[2]) || pathMixed.Match(row[1]) {
			return nil
		}
		rows++
		if path := string(row[1]); path != prior {
			prior = path
			groups++
			out.WriteString("== " + path + "\n")
		}
		if near {
			out.WriteByte('-')
		}
		out.Write(row[2])
		out.WriteByte('\n')
	}
	if rows < 8 || groups*3 > rows*2 {
		return nil
	}
	return append([]byte("[Lodecut: search results by file; - marks a context line]\n"), out.Bytes()...)
}

// Logs

var (
	logStamp = regexp.MustCompile(`\d{4}[-/]\d\d[-/]\d\d(?:[T ]\d\d:\d\d(?::\d\d(?:[.,]\d+)?)?(?:Z|[+-]\d\d:?\d\d)?)?|\b\d\d:\d\d:\d\d(?:[.,]\d+)?`)
	logLevel = regexp.MustCompile(`(?i)\b(?:trace|debug|info|notice|warn|warning|error|fatal|critical)\b`)
	// What differs between lines that say the same: times, ids and numbers.
	logSlot    = regexp.MustCompile(logStamp.String() + `|\b[0-9a-fA-F]{8}(?:-[0-9a-fA-F]{4}){3}-[0-9a-fA-F]{12}\b|\b(?:0x)?[0-9a-fA-F]{6,}\b|\d+(?:\.\d+){2,}|\d+(?:\.\d+)?`)
	logTrouble = regexp.MustCompile(`(?i)warn|error|fail|fatal|panic|exception|traceback|critical|denied|refused|timed? ?out|unable|cannot|can't|not found|killed|abort`)
	// How a line of a log begins: the time comes first, or after a word or two
	// such as the service, the level or "time=".
	logStart = regexp.MustCompile(`^(?:\S+\s+){0,2}?\W{0,3}(?:\w+"?[=:]\s?"?)?(?:(?:\d{4}[-/])?\d\d[-/]\d\d[T ])?\d{1,2}:\d\d:\d\d(?:[.,]\d+)?(?:Z|[+-]\d\d:?\d\d)?(?: [AP]M)?["')\]]?[:|]?\s+\S` +
		`|^\S+ \S+ \S+ \[\d\d/[A-Z][a-z]{2}/\d{4}:\d\d:\d\d:\d\d |^(?:<\d+>)?[A-Z][a-z]{2} [ \d]\d \d\d:\d\d:\d\d \S`)
	// Statements, listings and fields of a document have times in them too.
	logNever  = regexp.MustCompile(`(?i)^\s*(?:\(|(?:insert|update|delete|select|values|set|where|and|or)\b.*\d'|[-dlbcps][-rwxst]{9}[.+@]?\s)|^\s*["']?\w+["']?:\s["']?\d{4}-|[,;]$`)
	logDiff   = regexp.MustCompile(`(?m)^@@ -\d+(?:,\d+)? \+\d+(?:,\d+)? @@|^diff --git `)
	logDigits = regexp.MustCompile(`\d`)
	// The number after one of these words decides whether something worked.
	logVerdict = regexp.MustCompile(`(?i)(?:exit\w*(?:\s+(?:with|code|status|value|was|is|of)){0,3}|code|status|err\w*|fail\w*|result|return\w*|rc|signal|HTTP)["']?\W{0,3}$`)
	logRelease = regexp.MustCompile(`(?i)(?:\bv|version|release|build|node|python|go)\W{0,2}$`)
	logNumber  = regexp.MustCompile(`^\d+(?:\.\d+)?$`)
)

const (
	logLinesMin   = 40
	logPatternMin = 5
	logValuesMax  = 12 // a field with few values, like a status, is not summed up
	logTroubleAll = 10
	logTroubleMax = 3
)

type logPattern struct {
	parts       []string // the text around the slots
	values      [][]string
	lines       []int
	first, last int
}

func logSplit(line string) (parts, values []string) {
	at := 0
	for _, slot := range logSlot.FindAllStringIndex(line, -1) {
		parts, values = append(parts, line[at:slot[0]]), append(values, line[slot[0]:slot[1]])
		at = slot[1]
	}
	return append(parts, line[at:]), values
}

func distinct(values []string, most int) []string {
	var found []string
	for _, value := range values {
		if !slices.Contains(found, value) {
			if found = append(found, value); len(found) > most {
				return nil
			}
		}
	}
	return found
}

// Rows of a table with a time in them are data, not a log.
func tabular(line string) bool {
	level := logLevel.MatchString(line[:min(len(line), 80)])
	return strings.Count(line, ",") > 2 && !strings.Contains(line, ", ") || strings.Count(line, "|") > 2 ||
		!level && (strings.Contains(line, "\t") || strings.Count(line, "|") == 2)
}

// verdict reports whether a slot says how something ended: an exit status or
// the status in an access log, which follows HTTP/1.1".
func (p *logPattern) verdict(slot int) bool {
	return logVerdict.MatchString(p.parts[slot]) ||
		slot > 0 && strings.HasSuffix(p.parts[slot-1], "HTTP/") && strings.Trim(p.parts[slot], `"' `) == ""
}

// split reports whether the lines are kept apart by the value of a slot. A
// status 500 must not disappear in "<200 to 500>", nor the one job that ended
// with 137 in "<0 to 137>".
func (p *logPattern) split(slot int) bool {
	values := p.values[slot]
	if !logNumber.MatchString(values[0]) {
		return false
	}
	if p.verdict(slot) {
		return len(distinct(values, 10*logValuesMax)) > 1
	}
	found := distinct(values, logValuesMax)
	if len(found) < 2 {
		return false
	}
	usual := 0
	for _, value := range found {
		n := 0
		for _, other := range values {
			if other == value {
				n++
			}
		}
		usual = max(usual, n)
	}
	return len(values) >= 3*len(found) || usual >= 4 && usual*5 >= len(values)*4
}

func logLines(raw []byte) []string {
	text := strings.ReplaceAll(string(ansiCode.ReplaceAll(raw, nil)), "\r\n", "\n")
	return strings.Split(strings.TrimRight(text, "\n"), "\n")
}

func isLog(lines []string) bool {
	if len(lines) < logLinesMin {
		return false
	}
	stamped, levels := 0, 0
	for _, line := range lines {
		if logDiff.MatchString(line) {
			return false
		}
		if tabular(line) || logNever.MatchString(line) {
			continue
		}
		if head := line[:min(len(line), 80)]; logStart.MatchString(line) {
			stamped++
		} else if logLevel.MatchString(head) {
			levels++
		}
	}
	return (stamped+levels)*2 >= len(lines) && (stamped*4 >= len(lines) || levels*10 >= len(lines)*7)
}

// How a slot reads when its lines are summed up.
func logRange(before string, values []string) string {
	if one := distinct(values, 1); one != nil {
		return one[0]
	}
	if strings.Contains(values[0], ".") && logRelease.MatchString(before) {
		return "<id>" // release 1.10 follows 1.9
	}
	low, high, numbers := values[0], values[0], true
	for _, value := range values {
		numbers = numbers && logNumber.MatchString(value)
	}
	sameForm := func() bool {
		form := logDigits.ReplaceAllString(values[0], "0")
		for _, value := range values {
			if logDigits.ReplaceAllString(value, "0") != form {
				return false
			}
		}
		return true
	}
	switch {
	case numbers:
		lowest, _ := strconv.ParseFloat(low, 64)
		highest := lowest
		for _, value := range values {
			if n, _ := strconv.ParseFloat(value, 64); n < lowest {
				lowest, low = n, value
			} else if n > highest {
				highest, high = n, value
			}
		}
	case logStamp.MatchString(values[0]) && sameForm():
		low, high = slices.Min(values), slices.Max(values)
	case logStamp.MatchString(values[0]):
		return "<time>"
	default:
		return "<id>"
	}
	return "<" + low + " to " + high + ">"
}

// Lines that differ only in times, ids and numbers are summed up. Every other
// line, and everything that mentions a problem, is shown with its number.
func logView(raw []byte) []byte {
	lines := logLines(raw)
	if !isLog(lines) {
		return nil
	}
	patterns := map[string]*logPattern{}
	order := []string{}
	add := func(key string, parts, values []string, at int) {
		pattern := patterns[key]
		if pattern == nil {
			pattern = &logPattern{parts: parts, values: make([][]string, len(values)), first: at}
			patterns[key] = pattern
			order = append(order, key)
		}
		for i, value := range values {
			pattern.values[i] = append(pattern.values[i], value)
		}
		pattern.lines = append(pattern.lines, at)
		pattern.last = at
	}
	for at, line := range lines {
		parts, values := logSplit(line)
		add(strings.Join(parts, "\x00"), parts, values, at)
	}
	for _, key := range slices.Clone(order) {
		pattern := patterns[key]
		var split []int
		for i := range pattern.values {
			if pattern.split(i) {
				split = append(split, i)
			}
		}
		if len(split) == 0 {
			continue
		}
		delete(patterns, key)
		for row, at := range pattern.lines {
			values, name := make([]string, len(pattern.values)), key
			for i := range values {
				values[i] = pattern.values[i][row]
			}
			for _, i := range split {
				name += "\x01" + values[i]
			}
			add(name, pattern.parts, values, at)
		}
	}
	show := make([]bool, len(lines))
	var common []*logPattern
	summed := 0
	for _, key := range order {
		pattern := patterns[key]
		if pattern == nil {
			continue
		}
		most := 0
		switch trouble := logTrouble.MatchString(strings.Join(pattern.parts, " ")); {
		case len(pattern.lines) < logPatternMin:
			most = len(pattern.lines)
		case trouble && len(pattern.lines) <= logTroubleAll:
			most = len(pattern.lines)
		case trouble:
			most = logTroubleMax
		}
		for _, at := range pattern.lines[:most] {
			show[at] = true
		}
		if len(pattern.lines) > most {
			common = append(common, pattern)
			summed += len(pattern.lines)
		}
	}
	if summed*10 < len(lines)*6 {
		return nil
	}
	for at := len(lines) - 2; at < len(lines); at++ {
		show[at] = true // where the log stands
	}
	var out strings.Builder
	fmt.Fprintf(&out, "[Lodecut log view: %d lines. %d of them follow the patterns below; <> marks what varies. Unusual lines, problems and the last two lines are shown with their number.]\n", len(lines), summed)
	slices.SortStableFunc(common, func(a, b *logPattern) int { return len(b.lines) - len(a.lines) })
	for _, pattern := range common {
		fmt.Fprintf(&out, "%dx, lines %d to %d: ", len(pattern.lines), pattern.first+1, pattern.last+1)
		for i, part := range pattern.parts {
			out.WriteString(part)
			if i < len(pattern.values) {
				out.WriteString(logRange(part, pattern.values[i]))
			}
		}
		out.WriteByte('\n')
	}
	for at, line := range lines {
		if show[at] {
			fmt.Fprintf(&out, "%d: %s\n", at+1, line)
		}
	}
	return []byte(out.String())
}
