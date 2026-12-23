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
	t.Setenv("CODEX_RTK_STATE_DIR", t.TempDir())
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
	t.Setenv("CODEX_RTK_STATE_DIR", t.TempDir())
	folder, log := t.TempDir(), testLog(200)
	input := map[string]any{"command": "cat app.log"}
	gemini := map[string]any{"hook_event_name": "AfterTool", "session_id": "g", "cwd": folder, "tool_name": "run_shell_command", "tool_input": input,
		"tool_response": map[string]any{"llmContent": "<untrusted_context>\nOutput: " + log + "Exit Code: 3\nProcess Group PGID: 7\n</untrusted_context>"}}
	var denied struct{ Decision, Reason string }
	if err := json.Unmarshal([]byte(agentAnswer(t, "gemini", gemini)), &denied); err != nil || denied.Decision != "deny" ||
		!strings.HasPrefix(denied.Reason, "<untrusted_context>\nOutput: [RTK log view") || !strings.HasSuffix(denied.Reason, "\nExit Code: 3\nProcess Group PGID: 7\n</untrusted_context>") {
		t.Fatalf("gemini: %v %.300s", err, denied.Reason)
	}
	qwen := map[string]any{"hook_event_name": "PostToolUse", "session_id": "q", "cwd": folder, "tool_name": "run_shell_command", "tool_input": input,
		"tool_response": map[string]any{"llmContent": "Directory: (root)\nOutput (stdout and stderr combined): " + log + "Execution Error: (none)\nExit Code: 0\nSignal: (none)\nProcess Group PGID: (none)"}}
	if got := agentAnswer(t, "qwen", qwen); !strings.Contains(got, `"updatedToolOutput":{"llmContent":"Directory: (root)\nOutput (stdout and stderr combined): [RTK log view`) || !strings.Contains(got, `\nExit Code: 0\n`) {
		t.Fatalf("qwen: %.300s", got)
	}
	copilot := map[string]any{"sessionId": "c", "cwd": folder, "toolName": "bash", "toolArgs": input,
		"toolResult": map[string]any{"resultType": "success", "textResultForLlm": log + "<shellId: 0 completed with exit code 3>"}}
	if got := agentAnswer(t, "copilot", copilot); !strings.Contains(got, `"resultType":"success"`) || !strings.Contains(got, `\n<shellId: 0 completed with exit code 3>"`) {
		t.Fatalf("copilot: %.300s", got)
	}
	exit := 0
	if got := agentAnswer(t, "opencode", map[string]any{"event": "after", "session": "o", "folder": folder, "command": "cat app.log", "output": log, "exit": exit}); !strings.Contains(got, "RTK log view") {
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
		if got := ask(command); !strings.Contains(got, `"decision":"block"`) || !strings.Contains(got, "RTK log view: 1500 lines") {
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
	t.Setenv("CODEX_RTK_STATE_DIR", t.TempDir())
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
	t.Setenv("CODEX_RTK_STATE_DIR", t.TempDir())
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
	if view := string(everydayView("cat jobs.log", []byte(jobs.String()))); !strings.Contains(view, "RTK log view") || !strings.Contains(view, "job build-9 finished with exit code 1\n") {
		t.Fatalf("which job failed:\n%s", view)
	}
	if got := string(everydayView("type sales.csv", []byte(table.String()))); got != table.String() {
		t.Fatalf("a table is not a log:\n%.500s", got)
	}
	if got := logRange([]string{"2026-03-01", "2026-01-01", "2026-02-01"}); got != "<2026-01-01 to 2026-03-01>" {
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
