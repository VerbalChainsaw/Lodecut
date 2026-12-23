package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func testLog(lines int) string {
	var log strings.Builder
	for i := 0; i < lines; i++ {
		switch {
		case i == 70:
			log.WriteString("2026-12-23T04:01:10 ERROR checkout failed: provider timeout after 3000ms order=88213\n")
		case i%40 == 7:
			fmt.Fprintf(&log, "2026-12-23T04:%02d:%02d INFO GET /cart 500 %dms req=%08x\n", i/60, i%60, 7+i%50, 0xabc00000+i*7919)
		default:
			fmt.Fprintf(&log, "2026-12-23T04:%02d:%02d INFO GET /cart 200 %dms req=%08x\n", i/60, i%60, 7+i%50, 0xabc00000+i*7919)
		}
	}
	return log.String()
}

func TestEverydayViews(t *testing.T) {
	t.Setenv("LODECUT_STATE_DIR", t.TempDir())
	log := testLog(200)
	view := string(everydayView("cat app.log", []byte(log)))
	for _, want := range []string{"71: 2026-12-23T04:01:10 ERROR checkout failed: provider timeout after 3000ms order=88213", "/cart 500 <", "200: ", "recall "} {
		if !strings.Contains(view, want) {
			t.Fatalf("log view lacks %q:\n%s", want, view)
		}
	}
	if len(view)*8 > len(log) {
		t.Fatalf("log view is %d of %d bytes", len(view), len(log))
	}
	if got := string(everydayView("grep req app.log", []byte(log))); got != log {
		t.Fatal("lines that a search picked must stay")
	}

	rows := make([]map[string]any, 60)
	for i := range rows {
		rows[i] = map[string]any{"id": i, "name": fmt.Sprintf("User %d", i), "plan": "free", "note": []string{"-", "5", "a | b"}[i%3]}
	}
	raw, _ := json.MarshalIndent(rows, "", "  ")
	view = string(everydayView("cat users.json", raw))
	for _, want := range []string{`in every row: plan: free`, "\n 4 | User 4 | \"5\"\n", `| "a | b"`, `| "-"`} {
		if !strings.Contains(view, want) {
			t.Fatalf("JSON view lacks %q:\n%.600s", want, view)
		}
	}

	var search strings.Builder
	for i := 0; i < 60; i++ {
		fmt.Fprintf(&search, "src/deep/folder/file%d.go:%d:\tfunc name%d(a, b int) string {\n", i/20, i, i)
	}
	view = string(everydayView("grep -rn func src", []byte(search.String())))
	if strings.Count(view, "src/deep/folder/file1.go") != 1 || !strings.Contains(view, "\n25:\tfunc name25(a, b int) string {\n") {
		t.Fatalf("search view:\n%.600s", view)
	}

	source := []byte("package shop\n\n// Total adds tax.\n" + strings.Repeat("func total(a, b int) int {\n\tif a < b {\n\t\treturn b\n\t}\n\treturn a + b\n}\n\n", 20))
	if got := everyday("s", "source", "cat everyday.go", source); string(got) != string(source) {
		t.Fatal("source code must stay")
	}
	// An exact repeat is named once. Whoever asks again gets the text.
	if got := string(everyday("s", "source", "cat everyday.go", source)); !strings.Contains(got, "the same ") {
		t.Fatalf("a repeat:\n%.300s", got)
	}
	if got := everyday("s", "source", "cat everyday.go", source); string(got) != string(source) {
		t.Fatal("asked again after the note")
	}
	forgetShown("s")
	if got := everyday("s", "source", "cat everyday.go", source); string(got) != string(source) {
		t.Fatal("after a compaction nothing is on screen")
	}
	if got := everyday("", "source", "cat everyday.go", source); string(got) != string(source) {
		t.Fatal("a subagent never saw it")
	}
}

func agentAnswer(t *testing.T, name string, event any) string {
	t.Helper()
	data, _ := json.Marshal(event)
	var out strings.Builder
	handleAgentHook(name, strings.NewReader(string(data)), &out)
	return out.String()
}

func TestAgentHooks(t *testing.T) {
	t.Setenv("LODECUT_STATE_DIR", t.TempDir())
	folder, log := t.TempDir(), testLog(200)
	input := map[string]any{"command": "cat app.log"}
	gemini := map[string]any{"hook_event_name": "AfterTool", "session_id": "g", "cwd": folder, "tool_name": "run_shell_command", "tool_input": input,
		"tool_response": map[string]any{"llmContent": "<untrusted_context>\nOutput: " + log + "Exit Code: 3\nProcess Group PGID: 7\n</untrusted_context>"}}
	var denied struct{ Decision, Reason string }
	if err := json.Unmarshal([]byte(agentAnswer(t, "gemini", gemini)), &denied); err != nil || denied.Decision != "deny" ||
		!strings.HasPrefix(denied.Reason, "<untrusted_context>\nOutput: [Lodecut log view") || !strings.HasSuffix(denied.Reason, "\nExit Code: 3\nProcess Group PGID: 7\n</untrusted_context>") {
		t.Fatalf("gemini: %v %.300s", err, denied.Reason)
	}
	qwen := map[string]any{"hook_event_name": "PostToolUse", "session_id": "q", "cwd": folder, "tool_name": "run_shell_command", "tool_input": input,
		"tool_response": map[string]any{"llmContent": "Directory: (root)\nOutput (stdout and stderr combined): " + log + "Execution Error: (none)\nExit Code: 0\nSignal: (none)\nProcess Group PGID: (none)"}}
	if got := agentAnswer(t, "qwen", qwen); !strings.Contains(got, `"updatedToolOutput":{"llmContent":"Directory: (root)\nOutput (stdout and stderr combined): [Lodecut log view`) || !strings.Contains(got, `\nExit Code: 0\n`) {
		t.Fatalf("qwen: %.300s", got)
	}
	copilot := map[string]any{"sessionId": "c", "cwd": folder, "toolName": "bash", "toolArgs": input,
		"toolResult": map[string]any{"resultType": "success", "textResultForLlm": log + "<shellId: 0 completed with exit code 3>"}}
	if got := agentAnswer(t, "copilot", copilot); !strings.Contains(got, `"resultType":"success"`) || !strings.Contains(got, `\n<shellId: 0 completed with exit code 3>"`) {
		t.Fatalf("copilot: %.300s", got)
	}
	exit := 0
	if got := agentAnswer(t, "opencode", map[string]any{"event": "after", "session": "o", "folder": folder, "command": "cat app.log", "output": log, "exit": exit}); !strings.Contains(got, "Lodecut log view") {
		t.Fatalf("opencode: %.300s", got)
	}
	// Anything that does not look as expected stays.
	qwen["tool_response"] = map[string]any{"llmContent": log}
	delete(copilot, "toolResult")
	for name, event := range map[string]any{"qwen": qwen, "copilot": copilot, "opencode": 5, "other": qwen} {
		if got := agentAnswer(t, name, event); got != "" {
			t.Fatalf("%s answered %.200s", name, got)
		}
	}

	// Codex cuts a long result. The file behind it is read only when the
	// command did nothing but print it.
	log = testLog(1500)
	if err := os.WriteFile(filepath.Join(folder, "app.log"), []byte(log), 0600); err != nil {
		t.Fatal(err)
	}
	cut := "Warning: truncated output (original token count: 20000)\nTotal output lines: 1500\n\n" + log[:4000] + "…9 tokens truncated…" + log[len(log)-4000:]
	ask := func(command string) string {
		data, _ := json.Marshal(map[string]any{"hook_event_name": "PostToolUse", "session_id": "x", "cwd": folder, "tool_name": "Bash",
			"tool_input": map[string]any{"command": command}, "tool_response": cut})
		var out strings.Builder
		handleHook(strings.NewReader(string(data)), &out)
		return out.String()
	}
	for _, command := range []string{"Get-Content app.log", "Get-Content -Raw 'app.log'", "cat app.log"} {
		if got := ask(command); !strings.Contains(got, `"decision":"block"`) || !strings.Contains(got, "Lodecut log view: 1500 lines") {
			t.Fatalf("%s: %.300s", command, got)
		}
	}
	for _, command := range []string{"cat app.log; rm x", "cat *.log", "cat missing.log", "cat app.log | sort", "tail app.log"} {
		if got := ask(command); got != "" {
			t.Fatalf("%s: %.300s", command, got)
		}
	}
}

func TestOtherAgentKeepsItsCommand(t *testing.T) {
	if !otherAgent([]byte(`{"permission_mode":"default","cursor_version":"3"}`)) || !otherAgent([]byte(`{}`)) || otherAgent([]byte(`{"permission_mode":"auto"}`)) {
		t.Fatal("only Claude Code's own calls may be rewritten")
	}
	t.Setenv("CURSOR_PROJECT_DIR", "/x")
	if !otherAgent([]byte(`{"permission_mode":"auto"}`)) {
		t.Fatal("Cursor runs Claude Code's hooks too")
	}
}

func TestAboutAndExcerpt(t *testing.T) {
	t.Setenv("LODECUT_STATE_DIR", t.TempDir())
	var text strings.Builder
	for i := 0; i < 900; i++ {
		switch i {
		case 400:
			text.WriteString("the checkoutError handler retries an order twice\n")
		case 500:
			text.WriteString("warning: disk almost full\n")
		default:
			fmt.Fprintf(&text, "entry %d of that list, where nothing in particular happens\n", i)
		}
	}
	raw := []byte(text.String())
	if got := string(aboutLines(raw, "where are errors in the checkouts of orders")); !strings.Contains(got, "401: the checkoutError handler") || strings.Count(got, "\n") != 4 {
		t.Fatalf("closest lines:\n%s", got)
	}
	if got := string(aboutLines(raw, "the zebra")); got != "(no line has any of these words)\n" {
		t.Fatal(got)
	}
	view := string(oversized("make-report", raw))
	for _, want := range []string{"900 lines", "\n1: entry 0", "\n900: entry 899", "501: warning: disk almost full", "--about", "recall "} {
		if !strings.Contains(view, want) {
			t.Fatalf("excerpt lacks %q:\n%s", want, view)
		}
	}
	if len(view) > 2500 {
		t.Fatalf("excerpt has %d bytes", len(view))
	}
	if oversized("cat my.password.txt", raw) != nil {
		t.Fatal("a command that names a secret is left alone")
	}
}

// What an independent review found.
func TestEverydayDoesNotMislead(t *testing.T) {
	t.Setenv("LODECUT_STATE_DIR", t.TempDir())
	var jobs, table, variables strings.Builder
	table.WriteString("date,region,amount,status\n")
	for i := 0; i < 90; i++ {
		fmt.Fprintf(&jobs, "2026-12-01 10:%02d:%02d INFO worker heartbeat ok seq %d\n", i/60, i%60, i)
		if i%20 == 9 {
			fmt.Fprintf(&jobs, "2026-12-01 10:%02d:%02d INFO job build-%d finished with exit code %d\n", i/60, i%60, i/20, i/89)
		}
		fmt.Fprintf(&table, "2026-%02d-11 10:00:00,US,%d.15,ok\n", 1+i*7%12, i*3)
		fmt.Fprintf(&variables, "NAME_%d                 value%d\n", i, i)
	}
	jobs.WriteString("2026-12-01 10:09:00 INFO job build-9 finished with exit code 1\n")
	for i := 0; i < 5; i++ {
		jobs.WriteString("2026-12-01 10:10:00 INFO worker heartbeat ok seq 7\n")
	}
	if view := string(everydayView("cat jobs.log", []byte(jobs.String()))); !strings.Contains(view, "Lodecut log view") || !strings.Contains(view, "job build-9 finished with exit code 1\n") {
		t.Fatalf("which job failed:\n%s", view)
	}
	if got := string(everydayView("type sales.csv", []byte(table.String()))); got != table.String() {
		t.Fatalf("a table is not a log:\n%.500s", got)
	}
	if got := logRange("", []string{"2026-03-01", "2026-01-01", "2026-02-01"}); got != "<2026-01-01 to 2026-03-01>" {
		t.Fatal(got)
	}
	secret := []byte(variables.String() + "DB_PASSWORD             hunter2-Tr0ub4dor\n")
	for range 2 {
		for _, command := range []string{"gci env:", "node dump.js"} {
			if got := everyday("s", command, command, secret); string(got) != string(secret) {
				t.Fatalf("%s:\n%.300s", command, got)
			}
		}
	}
	if saved, err := recallAll(nil, true); err != nil || strings.Contains(string(saved), "91 lines") {
		t.Fatalf("variables were stored: %s %v", saved, err)
	}
	folder := t.TempDir()
	ask := func(exit int) string {
		return agentAnswer(t, "opencode", map[string]any{"event": "after", "session": "o", "folder": folder, "command": "make-list", "output": variables.String(), "exit": exit})
	}
	if ask(0) != "" || ask(1) != "" || !strings.Contains(ask(1), "the same 90 lines") {
		t.Fatal("another exit status is not the same result")
	}
}

// What the adversarial scan found in views of logs, searches and tables.
func TestScanEverydayViews(t *testing.T) {
	t.Setenv("LODECUT_STATE_DIR", t.TempDir())
	make := func(n int, line func(i int) string) string {
		var out strings.Builder
		for i := 0; i < n; i++ {
			out.WriteString(line(i) + "\n")
		}
		return out.String()
	}
	clock := func(i int) string { return fmt.Sprintf("%02d:%02d", i/60, i%60) }
	view := func(raw string) string { return string(everydayView("cat file", []byte(raw))) }
	want := func(name, raw string, lines ...string) string {
		t.Helper()
		got := view(raw)
		for _, line := range lines {
			if !strings.Contains(got, line) {
				t.Errorf("%s lacks %q:\n%.3000s", name, line, got)
			}
		}
		return got
	}
	// A rare status must not disappear in a range.
	want("jobs", make(60, func(i int) string {
		if i%9 == 8 && i < 45 {
			return fmt.Sprintf("2026-05-01 09:%s INFO job backup-db exited with %d", clock(i), map[bool]int{true: 137}[i == 26])
		}
		return fmt.Sprintf("2026-05-01 09:%s INFO worker heartbeat seq=%d", clock(i), i)
	}), "Lodecut log view", "27: 2026-05-01 09:00:26 INFO job backup-db exited with 137")
	codes := []int{200, 201, 204, 301, 302, 304, 307, 400, 401, 403, 404, 409, 410, 422, 429, 500, 502, 503}
	want("access log", make(300, func(i int) string {
		code := 200
		if i%7 == 0 {
			code = codes[i/7%len(codes)]
		}
		return fmt.Sprintf(`10.1.2.3 - - [01/May/2026:09:%s +0000] "GET /api/orders/%d HTTP/1.1" %d %d`, clock(i), i*37%9999, code, 100+i*91%8000)
	}), "Lodecut log view", `HTTP/1.1" 500 `, `HTTP/1.1" 503 `, `HTTP/1.1" 410 `)
	// One line that differs from all others in a number.
	want("shards", make(100, func(i int) string {
		return fmt.Sprintf("2026-05-01 09:%s INFO shard ready replicas=%d", clock(i), map[bool]int{true: 0, false: 3}[i == 41])
	}), "Lodecut log view", "42: 2026-05-01 09:00:41 INFO shard ready replicas=0")
	// Addresses and releases are not decimals.
	got := want("hosts", make(90, func(i int) string {
		return fmt.Sprintf("2026-05-01 10:%s INFO accepted connection from 10.0.0.%d", clock(i), 1+i*7%200)
	}), "Lodecut log view", "connection from <id>")
	got += want("releases", make(90, func(i int) string {
		return fmt.Sprintf("2026-05-01 10:%s INFO node-%d upgraded to release 1.%d", clock(i), i, 2+i%14)
	}), "Lodecut log view", "release <id>")
	if strings.Contains(got, "0.1 to") || strings.Contains(got, "<1.") {
		t.Error(got)
	}
	// Tables, statements, differences and listings are not logs.
	for name, raw := range map[string]string{
		"psql": make(120, func(i int) string { return fmt.Sprintf("%5d | 2026-05-%02d 19:%s | %d.82", i, 1+i%28, clock(i), i*31) }),
		"csv": make(150, func(i int) string {
			return fmt.Sprintf("2026-05-01T15:%s,%s,%d", clock(i), []string{"al smith", "bob"}[i%2], i*31)
		}),
		"csv2": make(150, func(i int) string { return fmt.Sprintf("%d,2026-05-01 15:%s,%d", i, clock(i), i*31) }),
		"tabs": make(150, func(i int) string { return fmt.Sprintf("2026-05-01T15:%s\tbob\t%d", clock(i), i*31) }),
		"sql": make(100, func(i int) string {
			return fmt.Sprintf("INSERT INTO orders (id, placed_at, cents) VALUES (%d, '2026-05-02 00:%s', %d);", i, clock(i), i*31)
		}),
		"values": make(100, func(i int) string { return fmt.Sprintf("  ('2026-05-02 00:%s', %d),", clock(i), i*31) }),
		"diff": "--- a/run.log\n+++ b/run.log\n@@ -1,71 +1,71 @@\n" + make(70, func(i int) string {
			return fmt.Sprintf("%s2026-05-01 09:%s INFO done in %d ms", []string{" ", "+", "-"}[i%3], clock(i), 1000+i)
		}),
		"listing": make(60, func(i int) string {
			return fmt.Sprintf("-rw-r--r-- 1 root root %5d 2026-12-23 10:%s.752264633 +0000 chunk-%d.bin", i*37, clock(i), i)
		}),
	} {
		if got := view(raw); got != raw {
			t.Errorf("%s changed:\n%.600s", name, got)
		}
	}
	// Common kinds of logs still are.
	for name, line := range map[string]string{
		"python":  "2026-05-01 10:%s,123 - app.worker - INFO - handled request %d in time",
		"loguru":  "2026-05-01 10:%s.123 | INFO     | app.worker:run:12 - handled request %d in time",
		"docker":  "web-1  | 2026-05-01T10:%s.123Z handled request %d in time",
		"syslog":  "May  1 10:%s host app[311]: handled request %d in time",
		"logfmt":  `time="2026-05-01T10:%sZ" level=info msg="handled request %d in time"`,
		"level":   "INFO 2026-05-01 10:%s handled request %d in time",
		"bracket": "[2026-05-01 10:%s +0000] [12] [INFO] handled request %d in time",
		"clock":   "10:%s [vite] handled request %d in time",
		"zap":     "2026-05-01T10:%s.123Z\tINFO\tworker/run.go:12\thandled request %d in time",
		"go":      "2026/05/01 10:%s handled request %d in time",
	} {
		if got := view(make(90, func(i int) string { return fmt.Sprintf(line, clock(i), i*31) })); !strings.Contains(got, "Lodecut log view") || strings.Contains(got, "Lodecut-RG") {
			t.Errorf("%s is a log:\n%.600s", name, got)
		}
	}
	// A match that reads like this view's own marks.
	for _, odd := range []string{"== setup.adoc", "-12-this is a match", "--"} {
		raw := make(40, func(i int) string {
			return "docs/pages/guide.adoc:" + map[bool]string{true: odd, false: fmt.Sprintf("the quick brown fox %d", i)}[i == 4]
		})
		if got := view(raw); strings.Contains(got, "search results by file") {
			t.Errorf("%q:\n%s", odd, got)
		}
	}
	// One JSON object per line is a list too.
	rows := make(80, func(i int) string {
		return fmt.Sprintf(`{"id":%d,"name":"User %d","plan":"free","region":"eu-west"}`, i, i)
	})
	if got := view(rows); len(got)*2 > len(rows) || !strings.Contains(got, "\n 7 | User 7\n") {
		t.Errorf("one object per line:\n%.500s", got)
	}
}
