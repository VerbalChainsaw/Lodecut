package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
)

// The event Claude Code 2.1.356 sends, recorded from a real session.
func claudeEvent(t *testing.T, cwd, tool, command, stdout, extra string) string {
	t.Helper()
	quoted := func(s string) string { return string(encodeRaw(s)) }
	return `{"session_id":"f99d2c4d-5c02-49c6-a75e-a64d5cbc2f47","cwd":` + quoted(cwd) + `,"permission_mode":"default","hook_event_name":"PostToolUse","tool_name":"` + tool +
		`","tool_input":{"command":` + quoted(command) + `,"description":"Run tests","timeout":60000},"tool_response":{"stdout":` + quoted(stdout) +
		`,"stderr":"","interrupted":false,"isImage":false,"noOutputExpected":false` + extra + `},"tool_use_id":"toolu_` + strconv.Itoa(int(claudeCalls.Add(1))) + `","duration_ms":29}`
}

var claudeCalls atomic.Int32

func claudeReply(t *testing.T, event string) (stdout, context string, response map[string]any) {
	t.Helper()
	program := recallProgram
	defer func() { recallProgram = program }()
	var out bytes.Buffer
	handleClaudeHook(strings.NewReader(event), &out)
	if out.Len() == 0 {
		return "", "", nil
	}
	var reply struct {
		Output struct {
			Event    string         `json:"hookEventName"`
			Decision any            `json:"permissionDecision"`
			Input    any            `json:"updatedInput"`
			Context  string         `json:"additionalContext"`
			Updated  map[string]any `json:"updatedToolOutput"`
		} `json:"hookSpecificOutput"`
	}
	if err := json.Unmarshal(out.Bytes(), &reply); err != nil || reply.Output.Event != "PostToolUse" {
		t.Fatalf("%v: %s", err, out.String())
	}
	if reply.Output.Decision != nil || reply.Output.Input != nil {
		t.Fatal("the adapter must not decide on or change a command")
	}
	stdout, _ = reply.Output.Updated["stdout"].(string)
	return stdout, reply.Output.Context, reply.Output.Updated
}

func TestClaudeHook(t *testing.T) {
	snapshotTestEnv(t)
	cwd := t.TempDir()
	first, second := string(jestRun(3, "")), string(jestRun(9, ""))
	view, context, _ := claudeReply(t, claudeEvent(t, cwd, "Bash", "npm test", first, ""))
	if !strings.Contains(view, "[10 passing, each as: PASS NAME]") || !strings.Contains(view, "'/") && !strings.Contains(view, ":/") ||
		strings.Contains(view, "& '") || context != "" {
		t.Fatalf("first run: view %q, notice %q", view, context)
	}
	view, _, response := claudeReply(t, claudeEvent(t, cwd, "Bash", "npm test", second, ""))
	if !strings.Contains(view, "unchanged lines]") || !strings.Contains(view, "480 passed") || len(view) > 700 {
		t.Fatalf("second run: %s", view)
	}
	for _, field := range []string{"stderr", "interrupted", "isImage", "noOutputExpected"} {
		if _, ok := response[field]; !ok {
			t.Fatalf("result lost its %s field", field)
		}
	}
	// Only the same command, tool and folder may be compared.
	for _, event := range []string{
		claudeEvent(t, cwd, "Bash", "npm test -- src/a.test.js", second, ""),
		claudeEvent(t, cwd, "PowerShell", "npm test", second, ""),
		claudeEvent(t, t.TempDir(), "Bash", "npm test", second, ""),
	} {
		if view, _, _ := claudeReply(t, event); strings.Contains(view, "unchanged lines]") {
			t.Fatalf("compared different commands: %s", view)
		}
	}
	// After "cd FOLDER && ..." the shell stays there, so the folder changes.
	inside := t.TempDir()
	move := "cd " + filepath.ToSlash(inside) + " && npm test"
	claudeReply(t, claudeEvent(t, cwd, "Bash", move, first, ""))
	for _, command := range []string{move, "npm test"} {
		if view, _, _ := claudeReply(t, claudeEvent(t, inside, "Bash", command, second, "")); !strings.Contains(view, "unchanged lines]") {
			t.Fatalf("%s was not compared: %s", command, view)
		}
	}
	// Tests that vanished are named even if that makes the result longer.
	var many, few strings.Builder
	for i := range 20 {
		line := fmt.Sprintf("tests/test_a_rather_long_module_name.py::test_with_a_long_descriptive_name_%d PASSED [ 50%%]\n", i)
		many.WriteString(line)
		if i < 9 {
			few.WriteString(line)
		}
	}
	claudeReply(t, claudeEvent(t, cwd, "Bash", "pytest -v", many.String()+strings.Repeat("x", 600), ""))
	view, context, _ = claudeReply(t, claudeEvent(t, cwd, "Bash", "pytest -v", few.String()+strings.Repeat("x", 600), ""))
	if !strings.Contains(view, "11 of the 20 passing lines") || !strings.Contains(view, "[full output: ") {
		t.Fatalf("vanished tests or a stored copy went unmentioned: %q %q", view, context)
	}
	// Leave everything else exactly as Claude Code delivered it.
	for name, event := range map[string]string{
		"opt out":        claudeEvent(t, cwd, "Bash", "npm test # raw", second, ""),
		"hidden status":  claudeEvent(t, cwd, "Bash", "npm test | tail -50", second, ""),
		"forced success": claudeEvent(t, cwd, "Bash", "npm test || true", second, ""),
		"two commands":   claudeEvent(t, cwd, "Bash", "npm test; ls", second, ""),
		"substitution":   claudeEvent(t, cwd, "Bash", "cd \"$(pwd)\" && npm test", second, ""),
		"escaped quote":  claudeEvent(t, cwd, "Bash", `pytest "a\" "|| true #"`, second, ""),
		"exit code":      claudeEvent(t, cwd, "Bash", "npm test", second, `,"exitCode":1`),
		"cut short":      claudeEvent(t, cwd, "Bash", "npm test", second, `,"persistedOutputPath":"/tmp/x.txt"`),
		"background":     claudeEvent(t, cwd, "Bash", "npm test", second, `,"backgroundTaskId":"b1"`),
		"other tool":     claudeEvent(t, cwd, "Read", "npm test", second, ""),
		"failure":        strings.Replace(claudeEvent(t, cwd, "Bash", "npm test", second, ""), `"PostToolUse"`, `"PostToolUseFailure"`, 1),
		"unknown shape":  strings.Replace(claudeEvent(t, cwd, "Bash", "npm test", second, ""), `"stdout":`, `"text":`, 1),
	} {
		if view, context, _ := claudeReply(t, event); view != "" || context != "" {
			t.Errorf("%s: answered with %q %q", name, view, context)
		}
	}
}

func TestClaudeSetup(t *testing.T) {
	home := t.TempDir()
	settings := filepath.Join(home, "settings.json")
	original := "{\n  \"z\": 1.50,\n  \"permissions\": {\"deny\": [\"Bash(npm test *)\"]},\n  \"hooks\": {\"PostToolUse\": [{\"matcher\": \"Write\", \"hooks\": [{\"type\": \"command\", \"command\": \"a && b <c>\"}]}], \"Stop\": []}\n}\n"
	compact := func(raw []byte) string {
		var out bytes.Buffer
		if err := json.Compact(&out, raw); err != nil {
			t.Fatal(err)
		}
		return out.String()
	}
	read := func() []byte {
		raw, err := os.ReadFile(settings)
		if err != nil {
			t.Fatal(err)
		}
		return raw
	}
	if err := os.WriteFile(settings, []byte(original), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := claudeSetupIn(home, true); err != nil {
		t.Fatal(err)
	}
	installed := read()
	wantFolder := len(claudeEvents)
	for _, rule := range claudeRules(filepath.Join(home, ourFolder)) {
		if strings.Contains(rule, ourFolder) {
			wantFolder++
		}
	}
	if _, err := claudeSetupIn(home, true); err != nil || !bytes.Equal(read(), installed) || bytes.Count(installed, []byte("claude-hook")) != len(claudeEvents) || bytes.Count(installed, []byte("lodecut-output")) != wantFolder {
		t.Fatalf("second install changed the settings: %v\n%s", err, read())
	}
	if _, err := claudeSetupIn(home, false); err != nil || compact(read()) != compact([]byte(original)) {
		t.Fatalf("uninstall did not restore the settings: %v\n%s", err, read())
	}
	if _, err := os.Stat(filepath.Join(home, "lodecut-output")); !os.IsNotExist(err) {
		t.Fatal("empty folder left behind")
	}
	// Refuse settings it does not understand and a program it does not own.
	for _, broken := range []string{"{", "[]", "{\"hooks\":[]}", "{\"hooks\":{\"PostToolUse\":{}}}", "{} {}"} {
		if err := os.WriteFile(settings, []byte(broken), 0600); err != nil {
			t.Fatal(err)
		}
		if _, err := claudeSetupIn(home, true); err == nil || string(read()) != broken {
			t.Fatalf("accepted or changed %q", broken)
		}
		if _, err := os.Stat(filepath.Join(home, "lodecut-output")); !os.IsNotExist(err) {
			t.Fatal("partial installation")
		}
	}
	if err := os.Remove(settings); err != nil {
		t.Fatal(err)
	}
	if _, err := claudeSetupIn(home, true); err != nil {
		t.Fatal(err)
	}
	program := filepath.Join(home, "lodecut-output", "lodecut.exe")
	if err := os.WriteFile(program, []byte("edited"), 0700); err != nil {
		t.Fatal(err)
	}
	for _, install := range []bool{true, false} {
		if _, err := claudeSetupIn(home, install); err == nil {
			t.Fatal("replaced or removed a changed program")
		}
	}
	if raw, _ := os.ReadFile(program); string(raw) != "edited" || !bytes.Contains(read(), []byte("claude-hook")) {
		t.Fatal("a refused step still changed something")
	}
}

// Two installations that run at once, as two terminals or two agents do.
func TestScanInstallAtOnce(t *testing.T) {
	t.Setenv("GEMINI_CLI_HOME", "")
	t.Setenv("PI_CODING_AGENT_DIR", "")
	t.Setenv("COPILOT_HOME", "")
	t.Setenv("XDG_CONFIG_HOME", "")
	exists := func(path ...string) bool { _, err := os.Stat(filepath.Join(path...)); return err == nil }
	together := func(actions ...func() error) {
		t.Helper()
		start, done := make(chan struct{}), make(chan error, len(actions))
		for _, action := range actions {
			go func() { <-start; done <- action() }()
		}
		close(start)
		for range actions {
			if err := <-done; err != nil {
				t.Error(err)
			}
		}
	}
	for range 5 {
		user := t.TempDir()
		home := filepath.Join(user, ".claude")
		claude := func() error { _, err := claudeSetupIn(home, true); return err }
		together(claude, claude)
		settings, _ := os.ReadFile(filepath.Join(home, "settings.json"))
		if !exists(home, "lodecut-output", programName()) || bytes.Count(settings, []byte("claude-hook")) != len(claudeEvents) {
			t.Fatalf("hooks without a program, or twice:\n%s", settings)
		}
		agent := func(name string, install bool) func() error {
			_ = os.MkdirAll(filepath.Join(user, "."+name), 0700)
			return func() error { _, err := agentSetupIn(user, name, install); return err }
		}
		together(agent("gemini", true), agent("qwen", true))
		if err := agent("qwen", false)(); err != nil || !exists(user, ".lodecut", programName()) {
			t.Fatal("the program that Gemini still needs is gone", err)
		}
		if err := agent("gemini", false)(); err != nil || exists(user, ".lodecut") {
			t.Fatal("left behind", err)
		}
	}
}

func TestScanUninstall(t *testing.T) {
	t.Setenv("GEMINI_CLI_HOME", "")
	t.Setenv("PI_CODING_AGENT_DIR", "")
	// The user deleted the folder first. The rules for our path must go too.
	home := t.TempDir()
	if _, err := claudeSetupIn(home, true); err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(filepath.Join(home, "lodecut-output")); err != nil {
		t.Fatal(err)
	}
	if _, err := claudeSetupIn(home, false); err != nil {
		t.Fatal(err)
	}
	if left, _ := os.ReadFile(filepath.Join(home, "settings.json")); bytes.Contains(left, []byte("lodecut-output")) {
		t.Fatalf("left behind:\n%s", left)
	}
	// The user wrote the timeout in another way.
	user := t.TempDir()
	settings := filepath.Join(user, ".gemini", "settings.json")
	_ = os.MkdirAll(filepath.Dir(settings), 0700)
	if _, err := agentSetupIn(user, "gemini", true); err != nil {
		t.Fatal(err)
	}
	raw, _ := os.ReadFile(settings)
	if err := os.WriteFile(settings, bytes.Replace(raw, []byte("10000"), []byte("10000.0"), 1), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := agentSetupIn(user, "gemini", false); err != nil {
		t.Fatal(err)
	}
	if left, _ := os.ReadFile(settings); bytes.Contains(left, []byte("agent-hook")) {
		t.Fatalf("a hook without a program:\n%s", left)
	}
}

// Windows refuses to delete or overwrite a program that runs.
func TestSetupWhileTheInstalledProgramRuns(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("Windows executable-sharing lock behavior")
	}
	home, temp := t.TempDir(), t.TempDir()
	t.Setenv("TMPDIR", temp)
	t.Setenv("TMP", temp)
	folder := filepath.Join(home, "lodecut-output")
	target := filepath.Join(folder, "lodecut.exe")
	running := map[string]bool{}
	deleteFile = func(path string) error {
		if running[filepath.Dir(path)] && filepath.Ext(path) == ".exe" {
			return fs.ErrPermission
		}
		return os.Remove(path)
	}
	renameFile = func(from, to string) error {
		if _, err := os.Stat(to); err == nil && running[filepath.Dir(to)] && filepath.Ext(to) == ".exe" {
			return fs.ErrPermission
		}
		return os.Rename(from, to)
	}
	defer func() { deleteFile, renameFile = os.Remove, os.Rename }()
	aside := func() int {
		found, _ := filepath.Glob(filepath.Join(temp, oldProgram+"*"))
		return len(found)
	}
	if _, err := claudeSetupIn(home, true); err != nil {
		t.Fatal(err)
	}
	// An upgrade: another program, which this installer put there.
	record := filepath.Join(folder, ".lodecut-install.json")
	old := []byte("old version")
	if err := errors.Join(os.WriteFile(target, old, 0700), os.WriteFile(record, []byte(fmt.Sprintf(`{"version":1,"sha256":"%x"}`, sha256.Sum256(old))), 0600)); err != nil {
		t.Fatal(err)
	}
	running[folder], running[temp] = true, true
	if _, err := claudeSetupIn(home, true); err != nil {
		t.Fatal("upgrade:", err)
	}
	if now, _ := os.ReadFile(target); len(now) < 1000 || aside() != 1 {
		t.Fatalf("the new program is not in place: %d bytes, %d aside", len(now), aside())
	}
	if _, err := claudeSetupIn(home, false); err != nil {
		t.Fatal("uninstall:", err)
	}
	if _, err := os.Stat(folder); !errors.Is(err, fs.ErrNotExist) || aside() != 2 {
		t.Fatalf("left behind: %v, %d aside", err, aside())
	}
	delete(running, temp)
	if _, err := claudeSetupIn(home, true); err != nil || aside() != 0 {
		t.Fatalf("the old programs stay: %v, %d", err, aside())
	}
}
