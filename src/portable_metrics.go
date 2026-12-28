package main

import (
	"bufio"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"time"
)

const portableLedger = "portable-observations"
const observationDays = 30

// The v1 native Codex ledger is retained for the independently installed
// Windows observer. Its command decision and completion remain authoritative.
// The supplemental ledger stores only the project relation, non-native
// output comparisons and recall costs. No command, output, query or path.
type portableObservation struct {
	Kind     string `json:"kind"`
	ID       string `json:"id"`
	At       string `json:"at"`
	App      string `json:"app"`
	Project  string `json:"project"`
	Source   string `json:"source,omitempty"`
	Reason   string `json:"reason,omitempty"`
	Raw      int64  `json:"raw_bytes,omitempty"`
	View     int64  `json:"view_bytes,omitempty"`
	Recall   int64  `json:"recall_bytes,omitempty"`
	Known    bool   `json:"status_known,omitempty"`
	Status   int    `json:"status,omitempty"`
	Complete bool   `json:"complete,omitempty"`
}

func projectIdentity(cwd string) string {
	if !filepath.IsAbs(cwd) {
		return "unknown"
	}
	at := filepath.Clean(cwd)
	if canonical, err := filepath.EvalSymlinks(at); err == nil {
		at = canonical
	}
	// A Git worktree is a project. Else the actual command workdir is the
	// project; no repository commands, path disclosure, or directory scan.
	project := at
	for dir := at; ; dir = filepath.Dir(dir) {
		if _, err := os.Lstat(filepath.Join(dir, ".git")); err == nil {
			project = dir
			break
		}
		if dir == filepath.Dir(dir) {
			break
		}
	}
	if runtime.GOOS == "windows" {
		project = strings.ToLower(project)
	}
	sum := sha256.Sum256([]byte("lodecut-project-v1\x00" + runtime.GOOS + "\x00" + project))
	return hex.EncodeToString(sum[:16])
}

func validMetricsApp(app string) bool {
	if app == "codex" || app == "claude" || app == "shared" || app == "standalone" || app == "dsh" {
		return true
	}
	return agentTargets[app] != nil
}

func portableIdentity(app, session, tool string) string {
	if app == "codex" {
		id, _, _ := hookObservationIdentity(session, tool)
		return id
	}
	if session != "" && tool != "" && len(session) <= 256 && len(tool) <= 256 {
		sum := sha256.Sum256([]byte(app + "\x00" + session + "\x00" + tool))
		return hex.EncodeToString(sum[:16])
	}
	id, _, _ := hookObservationIdentity("", "")
	return id
}

func appendPortable(now time.Time, row portableObservation) bool {
	if hookObservationDisabled() || !validMetricsApp(row.App) || !hookObservationID.MatchString(row.ID) {
		return false
	}
	// The command wrapper can be sandboxed while its hook is not; both
	// directories are included by the portable read path.
	if validateNativeStatePath(recallDir()) != nil {
		return false
	}
	return appendLocalObservation(storeDir(), portableLedger, now, row)
}

func observedReason(command string, shortened bool) string {
	if shortened {
		return "shortened"
	}
	if hookObservationFamily(command) == "private" && !strings.HasSuffix(strings.TrimSpace(command), " # raw") {
		return "private_command"
	}
	reason := hookObservationReason(command, "", "")
	if reason == "other" || reason == "unsupported" {
		return "raw_or_not_profitable"
	}
	return reason
}

// Call only for completed app-visible output, with the actual view returned by
// the host adapter (nil = raw). A previously wrapped command isn't a second
// producer; its native accounting already exists.
func observeAgentView(app, session, toolUse, folder, command string, raw, view []byte, code int, known bool, hostFailure ...bool) {
	observeAgentViewPolicy(app, session, toolUse, folder, command, raw, view, code, known, "", hostFailure...)
}

func observeAgentViewPolicy(app, session, toolUse, folder, command string, raw, view []byte, code int, known bool, reason string, hostFailure ...bool) {
	if ownCommand.MatchString(command) {
		return
	}
	original := int64(len(raw))
	shown := int64(len(view))
	if view == nil || len(view) == 0 {
		shown = original
	}
	observePortableResultPolicy(app, session, toolUse, folder, command, "host", original, shown, true, code, known, reason, hostFailure...)
}

// The pipe route counts bytes from the actual stream, not the host's later
// truncated transcript. An interrupted stream is never used for savings.
func observePipe(app, session, run, folder, command string, raw, view int64, complete bool, code int, known bool) {
	observePortableResult(app, session, run, folder, command, "pipe", raw, view, complete, code, known)
}
func observePipeOutcome(event claudeEventInput, run string, code int) {
	if hookObservationDisabled() {
		return
	}
	now := time.Now().UTC()
	_ = appendPortable(now, portableObservation{Kind: "outcome", ID: portableIdentity("claude", sessionHash(event.Session), run), At: now.Format(time.RFC3339Nano), App: "claude", Project: projectIdentity(event.Cwd), Known: true, Status: code, Reason: "pipe_exit"})
}
func observePortableResult(app, session, toolUse, folder, command, source string, raw, view int64, complete bool, code int, known bool, hostFailure ...bool) {
	observePortableResultPolicy(app, session, toolUse, folder, command, source, raw, view, complete, code, known, "", hostFailure...)
}

func observePortableResultPolicy(app, session, toolUse, folder, command, source string, raw, view int64, complete bool, code int, known bool, policy string, hostFailure ...bool) {
	if hookObservationDisabled() || raw < 0 || view < 0 {
		return
	}
	now := time.Now().UTC()
	reason := observedReason(command, view < raw)
	if policy != "" {
		reason = policy
	}
	if len(hostFailure) > 0 && hostFailure[0] {
		reason = "host_failure"
	} else if !complete {
		reason = "incomplete"
	} else if known && code != 0 {
		reason = "producer_failed"
	}
	_ = appendPortable(now, portableObservation{Kind: "result", ID: portableIdentity(app, session, toolUse), At: now.Format(time.RFC3339Nano),
		App: app, Project: projectIdentity(folder), Source: source, Reason: reason, Raw: raw, View: view,
		Complete: complete, Known: known, Status: code})
}

func metricsAppOf(dir string) string {
	name := filepath.Base(dir)
	if strings.EqualFold(name, "lodecut-output") {
		if strings.EqualFold(filepath.Base(filepath.Dir(dir)), "skills") {
			return "codex"
		}
		return "claude"
	}
	if strings.EqualFold(name, agentFolder) {
		return "shared"
	}
	return "standalone"
}

// Charge every recall attempt to the app and the requesting working project;
// the content being retrieved may have originated elsewhere. Shared optional
// host binaries are intentionally unattributed unless an explicit caller host
// was supplied by the adapter. Argument text is measured without being logged;
// shell quoting, tool envelope and model billing are not measured.
var metricsCallerApp string

func observeRecallCost(args []string, outputBytes int64, success bool) {
	if hookObservationDisabled() {
		return
	}
	app := metricsAppOf(appDir())
	if validMetricsApp(metricsCallerApp) {
		app = metricsCallerApp
	}
	cwd, _ := os.Getwd()
	cost := int64(len(programName()))
	if validMetricsApp(metricsCallerApp) {
		cost += int64(len(" --host " + metricsCallerApp))
	}
	for _, arg := range args {
		cost += 1 + int64(len(arg))
	}
	now := time.Now().UTC()
	reason := "recall"
	if !success {
		reason = "recall_failed"
	}
	_ = appendPortable(now, portableObservation{Kind: "recall", ID: portableIdentity(app, "", ""), At: now.Format(time.RFC3339Nano),
		App: app, Project: projectIdentity(cwd), Reason: reason, Recall: cost + outputBytes, Complete: true, Known: true, Status: map[bool]int{true: 0, false: 1}[success]})
}

func pruneLocalObservations(dir string, now time.Time) {
	before := now.UTC().Truncate(24*time.Hour).AddDate(0, 0, -(observationDays - 1))
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	for _, entry := range entries {
		name := entry.Name()
		if len(name) != len("2006-01-02.jsonl") || !strings.HasSuffix(name, ".jsonl") {
			continue
		}
		day, err := time.Parse("2006-01-02", strings.TrimSuffix(name, ".jsonl"))
		if err != nil || !day.Before(before) || entry.Type()&os.ModeSymlink != 0 {
			continue
		}
		if info, err := entry.Info(); err == nil && info.Mode().IsRegular() {
			_ = os.Remove(filepath.Join(dir, name))
		}
	}
}

type metricsRoot struct{ path, app string }

func metricsRoots() []metricsRoot {
	roots := []metricsRoot{}
	add := func(path, app string) {
		if !filepath.IsAbs(path) {
			return
		}
		path = filepath.Clean(path)
		for _, existing := range roots {
			if existing.path == path {
				return
			}
		}
		roots = append(roots, metricsRoot{path, app})
		temp := temporaryStoreOf(ourState, path)
		if info, err := os.Lstat(temp); err == nil && info.IsDir() && privateFolder(info) && info.Mode()&os.ModeSymlink == 0 {
			roots = append(roots, metricsRoot{temp, app})
		}
	}
	add(recallDir(), metricsAppOf(appDir()))
	// An explicit override isolates an experiment; do not silently inspect
	// the actual user's other profiles behind it.
	if os.Getenv("LODECUT_STATE_DIR") != "" {
		return roots
	}
	if home, err := os.UserHomeDir(); err == nil {
		codex := homeFrom("CODEX_HOME", ".codex")(home)
		claude := homeFrom("CLAUDE_CONFIG_DIR", ".claude")(home)
		add(recallDirOf(filepath.Join(codex, "skills", "lodecut-output")), "codex")
		add(recallDirOf(filepath.Join(claude, "lodecut-output")), "claude")
		add(recallDirOf(filepath.Join(home, agentFolder)), "shared")
	}
	return roots
}

type metricsCoverage struct{ files, rejected, clipped int }

func readMetricsRows(root, ledger string, days int, coverage *metricsCoverage, read func([]byte, string)) {
	if validateNativeStatePath(root) != nil {
		coverage.rejected++
		return
	}
	dir := filepath.Join(root, ledger)
	for _, path := range []string{root, dir} {
		if info, err := os.Lstat(path); err != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
			if err == nil || !os.IsNotExist(err) {
				coverage.rejected++
			}
			return
		}
	}
	now := time.Now().UTC()
	for day := 0; day < days; day++ {
		expected := now.AddDate(0, 0, -day).Format("2006-01-02")
		path := filepath.Join(dir, expected+".jsonl")
		before, err := os.Lstat(path)
		if os.IsNotExist(err) {
			continue
		}
		if err != nil || !before.Mode().IsRegular() || before.Size() > hookObservationMaxBytes {
			coverage.rejected++
			continue
		}
		f, err := os.Open(path)
		if err != nil {
			coverage.rejected++
			continue
		}
		info, err := f.Stat()
		if err != nil || !os.SameFile(before, info) {
			coverage.rejected++
			f.Close()
			continue
		}
		coverage.files++
		if info.Size() > hookObservationMaxBytes-1024 {
			coverage.clipped++
		}
		scanner := bufio.NewScanner(io.LimitReader(f, hookObservationMaxBytes))
		scanner.Buffer(make([]byte, 1024), 4096)
		for scanner.Scan() {
			read(scanner.Bytes(), expected)
		}
		if scanner.Err() != nil {
			coverage.rejected++
		}
		f.Close()
	}
}

type metricKey struct{ App, Project string }
type metricTotals struct {
	measured, raw, incomplete, failures, recalls int64
	original, shown, cost                        int64
	opportunities                                map[string]*opportunityTotals
}
type opportunityTotals struct {
	completed, raw, unknown, original, shown, rawBytes int64
}

// Share the same accepted and deduplicated results as savings. These bounded
// categories expose where to investigate next, not a promise that every raw
// byte is compressible. Never echo an arbitrary receipt reason.
func recordOpportunity(t *metricTotals, reason string, raw, view int64, complete bool) {
	switch reason {
	case "raw_or_not_profitable", "private_command", "raw_optout", "compound", "missing_scope", "unsupported",
		"producer_failed", "host_failure", "incomplete", "rewritten", "conflicting_receipts", "unmatched_native", "orphan_outcome", "shortened",
		"compound_recovery", "compound_machine", "compound_source", "compound_already_viewed", "compound_small", "compound_ineligible",
		"compound_over_limit", "compound_recovery_unavailable", "compound_nontext", "compound_protection_guard",
		"compound_unclassified", "compound_no_profitable_view", "compound_stderr", "compound_host_edit", "dsh_read_context", "dsh_grep_context", "dsh_glob_context", "explicit_pages", "explicit_pages_preview", "explicit_catalog", "explicit_query", "explicit_search":
	default:
		reason = "other"
	}
	if complete {
		switch {
		case view < raw:
			if reason == "explicit_pages" || reason == "explicit_pages_preview" || reason == "explicit_catalog" || reason == "explicit_query" || reason == "explicit_search" {
				reason += "_reduced"
			} else {
				reason = "already_reduced"
			}
		case view > raw:
			reason = "expanded_view"
		case reason == "explicit_pages" || reason == "explicit_pages_preview" || reason == "explicit_catalog" || reason == "explicit_query" || reason == "explicit_search":
			reason += "_raw"
		case reason == "shortened" || reason == "rewritten":
			reason = "unchanged"
		}
	}
	if t.opportunities == nil {
		t.opportunities = map[string]*opportunityTotals{}
	}
	o := t.opportunities[reason]
	if o == nil {
		o = &opportunityTotals{}
		t.opportunities[reason] = o
	}
	if !complete {
		o.unknown++
		return
	}
	o.completed++
	o.original += raw
	o.shown += view
	if raw == view {
		o.raw++
		o.rawBytes += raw
	}
}

type nativeRows struct {
	decision   *hookDecisionObservation
	completion *hookCompletionObservation
	meta       *portableObservation
	post       *portableObservation
	conflict   bool
}

func validMetricTime(value, day string) bool {
	t, err := time.Parse(time.RFC3339Nano, value)
	return err == nil && t.UTC().Format("2006-01-02") == day && !t.After(time.Now().Add(time.Minute))
}

func addMetricResult(t *metricTotals, raw, view int64, complete, known bool, status int, reason string) {
	if known && status != 0 {
		reason = "producer_failed"
	}
	recordOpportunity(t, reason, raw, view, complete)
	if known && status != 0 {
		t.failures++
	}
	if !complete {
		t.incomplete++
		return
	}
	if raw == view {
		t.raw++
	} else {
		t.measured++
	}
	t.original += raw
	t.shown += view
}

// Doctor and savings use identical bounded reads, validation and deduplication.
func collectSavings() (map[metricKey]*metricTotals, metricsCoverage) {
	counts := map[metricKey]*metricTotals{}
	get := func(k metricKey) *metricTotals {
		if counts[k] == nil {
			counts[k] = &metricTotals{}
		}
		return counts[k]
	}
	coverage := metricsCoverage{}
	native := map[string]*nativeRows{}
	post := map[string]portableObservation{}
	recalls := map[string]portableObservation{}
	outcomes := map[string]portableObservation{}
	conflicts := map[string]bool{}
	addUnique := func(rows map[string]portableObservation, row portableObservation) bool {
		key := row.Kind + row.App + row.ID
		index := row.App + row.ID
		if conflicts[key] {
			return false
		}
		if old, ok := rows[index]; ok {
			old.At, row.At = "", ""
			if old != row {
				delete(rows, index)
				conflicts[key] = true
				coverage.rejected++
				return false
			}
		}
		rows[index] = row
		return true
	}
	getNative := func(id string) *nativeRows {
		if native[id] == nil {
			native[id] = &nativeRows{}
		}
		return native[id]
	}
	for _, root := range metricsRoots() {
		readMetricsRows(root.path, "hook-observations", observationDays, &coverage, func(line []byte, day string) {
			var head struct{ Kind, ID, At string }
			if json.Unmarshal(line, &head) != nil || !hookObservationID.MatchString(head.ID) || !validMetricTime(head.At, day) {
				coverage.rejected++
				return
			}
			switch head.Kind {
			case "decision":
				var d hookDecisionObservation
				if json.Unmarshal(line, &d) != nil || !validHookObservationMode(d.Mode) {
					coverage.rejected++
					return
				}
				n := getNative(d.ID)
				if n.decision != nil && (n.decision.Mode != d.Mode || n.decision.Decision != d.Decision) {
					coverage.rejected++
					n.conflict = true
					return
				}
				n.decision = &d
			case "completion":
				var c hookCompletionObservation
				if json.Unmarshal(line, &c) != nil || !validHookObservationMode(c.Mode) || min(c.RawOut, c.RawErr, c.ViewOut, c.ViewErr) < 0 || max(c.RawOut, c.RawErr, c.ViewOut, c.ViewErr) > 1<<40 {
					coverage.rejected++
					return
				}
				n := getNative(c.ID)
				if n.completion != nil && (n.completion.Mode != c.Mode || n.completion.Status != c.Status || n.completion.Complete != c.Complete || n.completion.RawOut != c.RawOut || n.completion.RawErr != c.RawErr || n.completion.ViewOut != c.ViewOut || n.completion.ViewErr != c.ViewErr) {
					coverage.rejected++
					n.conflict = true
					return
				}
				n.completion = &c
			default:
				coverage.rejected++
			}
		})
		readMetricsRows(root.path, portableLedger, observationDays, &coverage, func(line []byte, day string) {
			var row portableObservation
			if json.Unmarshal(line, &row) != nil || !hookObservationID.MatchString(row.ID) || !validMetricTime(row.At, day) || !validMetricsApp(row.App) || (row.Project != "unknown" && !hookObservationID.MatchString(row.Project)) || min(row.Raw, row.View, row.Recall) < 0 || max(row.Raw, row.View, row.Recall) > 1<<40 {
				coverage.rejected++
				return
			}
			switch row.Kind {
			case "project":
				if row.App != "codex" {
					coverage.rejected++
					return
				}
				n := getNative(row.ID)
				if n.meta != nil && n.meta.Project != row.Project {
					n.conflict = true
					coverage.rejected++
					return
				}
				n.meta = &row
			case "result":
				if addUnique(post, row) {
					if row.App == "codex" {
						getNative(row.ID).post = &row
					}
				} else if row.App == "codex" {
					getNative(row.ID).conflict = true
				}
			case "recall":
				addUnique(recalls, row)
			case "outcome":
				addUnique(outcomes, row)
			default:
				coverage.rejected++
			}
		})
	}
	for id, n := range native {
		project := "unknown"
		if n.meta != nil {
			project = n.meta.Project
		}
		if n.conflict {
			delete(post, "codex"+id)
			t := get(metricKey{"codex", project})
			t.incomplete++
			recordOpportunity(t, "conflicting_receipts", 0, 0, false)
			continue
		}
		if n.post != nil {
			delete(post, "codex"+id)
			v := n.post
			t := get(metricKey{v.App, v.Project})
			addMetricResult(t, v.Raw, v.View, v.Complete, v.Known, v.Status, v.Reason)
			if !v.Known && v.Reason == "host_failure" {
				t.failures++
			}
			continue
		}
		t := get(metricKey{"codex", project})
		if n.completion != nil && n.decision != nil && n.decision.Decision == "rewrite" && n.decision.Mode == n.completion.Mode {
			c := n.completion
			// Legacy streams and old Git wrappers without complete counts
			// are unknown; never infer a zero-byte successful producer.
			addMetricResult(t, c.RawOut+c.RawErr, c.ViewOut+c.ViewErr, c.Complete, true, c.Status, n.decision.Reason)
		} else {
			t.incomplete++
			reason := "unmatched_native"
			if n.decision != nil {
				reason = n.decision.Reason
				if n.decision.Family == "private" && reason != "raw_optout" {
					reason = "private_command"
				}
			}
			recordOpportunity(t, reason, 0, 0, false)
		}
	}
	for key, v := range post {
		if o, ok := outcomes[key]; ok {
			v.Status, v.Known = o.Status, o.Known
			delete(outcomes, key)
		}
		t := get(metricKey{v.App, v.Project})
		addMetricResult(t, v.Raw, v.View, v.Complete, v.Known, v.Status, v.Reason)
		if !v.Known && v.Reason == "host_failure" {
			t.failures++
		}
	}
	for _, o := range outcomes {
		t := get(metricKey{o.App, o.Project})
		t.incomplete++
		recordOpportunity(t, "orphan_outcome", 0, 0, false)
		if o.Status != 0 {
			t.failures++
		}
	}
	for _, v := range recalls {
		t := get(metricKey{v.App, v.Project})
		t.recalls++
		t.cost += v.Recall
		if v.Status != 0 {
			t.failures++
		}
	}
	return counts, coverage
}

func runSavings(args []string, out, errOut io.Writer) int {
	filter, app := "", ""
	project, opportunities := false, false
	usage := func() int {
		fmt.Fprintln(errOut, "usage: lodecut savings [--project] [--app NAME] [--opportunities]")
		return 2
	}
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--project":
			if project {
				return usage()
			}
			project = true
		case "--opportunities":
			if opportunities {
				return usage()
			}
			opportunities = true
		case "--app":
			if app != "" || i+1 >= len(args) || !validMetricsApp(args[i+1]) {
				return usage()
			}
			i++
			app = args[i]
		default:
			return usage()
		}
	}
	if project {
		cwd, _ := os.Getwd()
		filter = projectIdentity(cwd)
	}
	counts, coverage := collectSavings()
	fmt.Fprintf(out, "Lodecut local savings, last %d UTC days (bytes measured at adapter boundary; approx tokens = bytes / 4, not billing)\n", observationDays)
	fmt.Fprintf(out, "Sources: %d bounded receipt files; %d rejected/inaccessible; %d near daily cap. Unknown includes bypasses without byte counts. Missing, clipped or unsupported streams can be unmeasured. Host post-results can already be truncated.\n", coverage.files, coverage.rejected, coverage.clipped)
	if filter != "" {
		fmt.Fprintf(out, "Project in current directory: %s\n", filter)
	}
	if app != "" {
		fmt.Fprintf(out, "App filter: %s (shared/unattributed recall is not included; use unfiltered savings for total).\n", app)
	}
	if opportunities {
		writeOpportunities(out, counts, filter, app)
		return 0
	}
	fmt.Fprintln(out, "APP  PROJECT-ID  changed/raw/unknown  failures  recall-calls  original-bytes  view-bytes  recall-bytes  net-bytes  approx-net-tokens")
	keys := make([]metricKey, 0, len(counts))
	for k := range counts {
		if (filter == "" || k.Project == filter) && (app == "" || k.App == app) {
			keys = append(keys, k)
		}
	}
	sort.Slice(keys, func(i, j int) bool {
		if keys[i].App == keys[j].App {
			return keys[i].Project < keys[j].Project
		}
		return keys[i].App < keys[j].App
	})
	total := metricTotals{}
	for _, k := range keys {
		t := counts[k]
		writeMetricsTotal(out, k.App, k.Project, *t)
		total.measured += t.measured
		total.raw += t.raw
		total.incomplete += t.incomplete
		total.failures += t.failures
		total.recalls += t.recalls
		total.original += t.original
		total.shown += t.shown
		total.cost += t.cost
	}
	writeMetricsTotal(out, "TOTAL", "-", total)
	if total.measured+total.raw == 0 {
		fmt.Fprintf(out, "No completed output comparisons available; savings unmeasured (%d unknown results, %d known retrieval bytes).\n", total.incomplete, total.cost)
	} else if total.original == 0 {
		fmt.Fprintf(out, "%d completed comparisons with no original bytes; percentage unavailable, %d unknown results.\n", total.measured+total.raw, total.incomplete)
	} else {
		net := total.original - total.shown - total.cost
		fmt.Fprintf(out, "Measured net: %d B (%+.1f%% of observed original bytes), %d completed comparisons, %d unknown; includes known retrieval, not model cost.\n", net, 100*float64(net)/float64(total.original), total.measured+total.raw, total.incomplete)
	}
	fmt.Fprintln(out, "Project IDs are local hashes of the Git worktree root or command working directory. Shared recall calls remain 'shared' when the caller app is unknown; all known retrieval output and argument bytes are charged in the total.")
	return 0
}
func writeMetricsTotal(out io.Writer, app, project string, t metricTotals) {
	net := t.original - t.shown - t.cost
	fmt.Fprintf(out, "%s  %s  %d/%d/%d  %d  %d  %d  %d  %d  %d  %.1f\n", app, project, t.measured, t.raw, t.incomplete, t.failures, t.recalls, t.original, t.shown, t.cost, net, float64(net)/4)
}

// Aggregate only already reconciled rows by host/category; no extra file scan
// or path-bearing record is needed. Unknown results deliberately contribute
// zero to measured-byte totals, not an estimated savings claim.
func writeOpportunities(out io.Writer, counts map[metricKey]*metricTotals, project, app string) {
	type key struct{ app, reason string }
	type row struct {
		k key
		t opportunityTotals
	}
	groups := map[key]*opportunityTotals{}
	var retrieval int64
	for k, t := range counts {
		if project != "" && k.Project != project || app != "" && k.App != app {
			continue
		}
		retrieval += t.cost
		for reason, v := range t.opportunities {
			group := key{k.App, reason}
			g := groups[group]
			if g == nil {
				g = &opportunityTotals{}
				groups[group] = g
			}
			g.completed += v.completed
			g.raw += v.raw
			g.unknown += v.unknown
			g.original += v.original
			g.shown += v.shown
			g.rawBytes += v.rawBytes
		}
	}
	rows := make([]row, 0, len(groups))
	for k, t := range groups {
		rows = append(rows, row{k, *t})
	}
	sort.Slice(rows, func(i, j int) bool {
		a, b := rows[i], rows[j]
		if a.t.rawBytes != b.t.rawBytes {
			return a.t.rawBytes > b.t.rawBytes
		}
		if a.t.unknown != b.t.unknown {
			return a.t.unknown > b.t.unknown
		}
		if a.k.app != b.k.app {
			return a.k.app < b.k.app
		}
		return a.k.reason < b.k.reason
	})
	fmt.Fprintln(out, "Opportunity map (measured adapter bytes, not potential model savings)")
	fmt.Fprintln(out, "DSH *_context rows count finalized visible read/search text only; original=view means Lodecut did not transform it, not pre-Workbench or full-file bytes.")
	fmt.Fprintln(out, "APP  CATEGORY  completed  unchanged  unknown  original-B  view-B  unchanged-B")
	for _, r := range rows {
		t := r.t
		fmt.Fprintf(out, "%s  %s  %d  %d  %d  %d  %d  %d\n", r.k.app, r.k.reason, t.completed, t.raw, t.unknown, t.original, t.shown, t.rawBytes)
	}
	fmt.Fprintf(out, "Known retrieval bytes: %d. Unknown results are not measured; protected/private/failed results may intentionally remain raw. Expanded views may preserve access to evidence. Unchanged bytes are investigation targets, not promised savings.\n", retrieval)
}
