package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/iotest"
	"time"
)

func claudePreEvent(cwd, tool, mode, command, extra string) string {
	quoted := func(s string) string { return string(encodeRaw(s)) }
	return `{"session_id":"f99d2c4d-5c02-49c6-a75e-a64d5cbc2f47","cwd":` + quoted(cwd) + `,"permission_mode":"` + mode + `","hook_event_name":"PreToolUse","tool_name":"` + tool +
		`","tool_input":{"command":` + quoted(command) + `,"description":"Run <tests>","timeout":60000` + extra + `},"tool_use_id":"toolu_1"}`
}

// The program and its script next to the test binary, as an install has them.
func claudeProgramFiles(t *testing.T) {
	t.Helper()
	for _, path := range []string{claudeProgramPath(), claudeScriptPath()} {
		if _, err := os.Stat(path); err == nil {
			continue
		}
		if err := os.WriteFile(path, nil, 0600); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = os.Remove(path) })
	}
}

func claudeAsk(t *testing.T, event string) map[string]any {
	t.Helper()
	var out bytes.Buffer
	handleClaudeHook(strings.NewReader(event), &out)
	if out.Len() == 0 {
		return nil
	}
	var reply struct {
		Output map[string]any `json:"hookSpecificOutput"`
	}
	if err := json.Unmarshal(out.Bytes(), &reply); err != nil {
		t.Fatal(err)
	}
	if _, decided := reply.Output["permissionDecision"]; decided {
		t.Fatal("the adapter must not decide on a command")
	}
	return reply.Output
}

func TestClaudePipe(t *testing.T) {
	snapshotTestEnv(t)
	claudeProgramFiles(t)
	cwd := t.TempDir()
	for _, tool := range []string{"Bash", "PowerShell"} {
		for _, command := range []string{"npm test", "pytest -v", "pytest -k 'a b' tests/x.py", "go test ./...", "npx jest", "npm run build", "ruff check"} {
			input, _ := claudeAsk(t, claudePreEvent(cwd, tool, "auto", command, ""))["updatedInput"].(map[string]any)
			piped, _ := input["command"].(string)
			// The command is there unchanged, as a part between separators.
			before, after, ok := strings.Cut(piped, command+" 2>&1 | ")
			if want := map[string]string{"Bash": "set -o pipefail; "}[tool]; !ok || before != want || strings.ContainsAny(after, "|&;$\n") || !claudePipe.MatchString(piped) {
				t.Errorf("%s %q became %q", tool, command, piped)
			}
			if input["description"] != "Run <tests>" || input["timeout"] != 60000.0 {
				t.Errorf("%s: the call lost a field: %v", command, input)
			}
		}
	}
	for name, event := range map[string]string{
		// A rule can match these only as a whole line.
		"after cd":        claudePreEvent(cwd, "Bash", "auto", "cd app && npm test", ""),
		"redirected":      claudePreEvent(cwd, "Bash", "auto", "npm test 2>&1", ""),
		"piped":           claudePreEvent(cwd, "Bash", "auto", "npm test | tail -5", ""),
		"spaced":          claudePreEvent(cwd, "Bash", "auto", " npm test", ""),
		"opt out":         claudePreEvent(cwd, "Bash", "auto", "npm test # raw", ""),
		"variable":        claudePreEvent(cwd, "Bash", "auto", "CI=1 npm test", ""),
		"other command":   claudePreEvent(cwd, "Bash", "auto", "rm -rf build", ""),
		"search":          claudePreEvent(cwd, "Bash", "auto", "rg -n total", ""),
		"git":             claudePreEvent(cwd, "Bash", "auto", "git log -5", ""),
		"build server":    claudePreEvent(cwd, "Bash", "auto", "dotnet test", ""),
		"background":      claudePreEvent(cwd, "Bash", "auto", "npm test", `,"run_in_background":true`),
		"other tool":      claudePreEvent(cwd, "Monitor", "auto", "npm test", ""),
		"exact rules":     claudePreEvent(cwd, "PowerShell", "default", "npm test", ""),
		"only allowed":    claudePreEvent(cwd, "PowerShell", "dontAsk", "npm test", ""),
		"own script text": claudePreEvent(cwd, "Bash", "auto", "npm test 2>&1 | '/x/lodecut.exe' claude-view k0123456789abcdef r01234567", ""),
	} {
		if reply := claudeAsk(t, event); reply != nil {
			t.Errorf("%s: %v", name, reply)
		}
	}
}

// One run as Claude Code makes it: hook, view, and the hook after a success.
func claudePipeRun(t *testing.T, cwd, tool, command string, raw []byte, code int) string {
	t.Helper()
	program := recallProgram
	defer func() { recallProgram, producing = program, savedLabel{} }()
	input, _ := claudeAsk(t, claudePreEvent(cwd, tool, "auto", command, ""))["updatedInput"].(map[string]any)
	piped, _ := input["command"].(string)
	parts := claudePipe.FindStringSubmatch(piped)
	if parts == nil {
		t.Fatalf("no pipe: %q", piped)
	}
	args := parts[1:3]
	if tool == "PowerShell" {
		raw = append(append([]byte(nil), raw...), fmt.Sprintf("[Lodecut status %s %d]\r\n", parts[2], code)...)
		args = append(args, "--status-follows")
	}
	var out bytes.Buffer
	if status := runClaudeView(args, iotest.OneByteReader(bytes.NewReader(raw)), &out); status != 0 {
		t.Fatalf("the view ended with %d and would hide the command's status", status)
	}
	event := claudeEvent(t, cwd, tool, piped, out.String(), "")
	if code != 0 {
		event = strings.Replace(claudePreEvent(cwd, tool, "auto", piped, ""), `"PreToolUse"`, fmt.Sprintf(`"PostToolUseFailure","error":"Exit code %d\ntext"`, code), 1)
	}
	if reply := claudeAsk(t, event); reply != nil {
		t.Fatalf("shortened twice: %v", reply)
	}
	return out.String()
}

func TestClaudeView(t *testing.T) {
	const bad = "src/module-20.test.js"
	for _, tool := range []string{"Bash", "PowerShell"} {
		snapshotTestEnv(t)
		claudeProgramFiles(t)
		cwd := t.TempDir()
		footer := func(view string) string {
			_, rest, _ := strings.Cut(view, "[Lodecut rerun: ")
			line, _, _ := strings.Cut(rest, ";")
			return line
		}
		for i, step := range []struct {
			raw  []byte
			code int
			want map[string]string
		}{
			{jestRun(3, ""), 0, map[string]string{}},
			{jestRun(4, bad), 3, map[string]string{"Bash": "last run: exit 0", "PowerShell": "exit 3, was 0"}},
			{jestRun(5, bad), 3, map[string]string{"Bash": "same output as the last run (exit 3)", "PowerShell": "exit 3, same as before"}},
			{jestRun(6, ""), 0, map[string]string{"Bash": "last run: exit 3", "PowerShell": "exit 0, was 3"}},
			{jestRun(7, ""), 0, map[string]string{"Bash": "same output as the last run (exit 0)", "PowerShell": "exit 0, same as before"}},
		} {
			view := claudePipeRun(t, cwd, tool, "npm test", step.raw, step.code)
			if footer(view) != step.want[tool] || strings.Contains(view, "Lodecut status") || i > 0 && len(view) > 900 {
				t.Errorf("%s step %d: footer %q in\n%s", tool, i, footer(view), view)
			}
			if step.code != 0 && (!strings.Contains(view, "FAIL "+bad) || !strings.Contains(view, "Received: -1") || !strings.Contains(view, "src/total.js:14:9")) {
				t.Errorf("%s step %d lost the failure:\n%s", tool, i, view)
			}
		}
	}
	// Output that is already printed must come through whatever the arguments.
	var out bytes.Buffer
	if runClaudeView([]string{"x"}, strings.NewReader("text\n"), &out) != 0 || out.String() != "text\n" {
		t.Fatal(out.String())
	}
}

func TestClaudeStatusLine(t *testing.T) {
	for _, test := range []struct {
		in, out string
		code    int
	}{
		{"a\nb\n[Lodecut status r01234567 7]\r\n", "a\nb\n", 7},
		{"\ufeffa\n[Lodecut status r01234567 0]\n", "a\n", 0},
		{"[Lodecut status r01234567 2]", "", 2},
		{"a\n", "a\n", exitUnknown}, // the shell was stopped
		{"a\n[Lodecut status r01234567 0]\nb\n", "a\n[Lodecut status r01234567 0]\nb\n", exitUnknown},
		{"a [Lodecut status r01234567 0]\n", "a [Lodecut status r01234567 0]\n", exitUnknown},
		{"a\n[Lodecut status r99999999 0]\n", "a\n[Lodecut status r99999999 0]\n", exitUnknown},
		{"[Lodecut", "[Lodecut", exitUnknown},
	} {
		source := &claudeSource{in: iotest.OneByteReader(strings.NewReader(test.in)), code: exitUnknown, status: []byte("[Lodecut status r01234567 ")}
		var out bytes.Buffer
		if _, err := out.ReadFrom(source); err != nil || out.String() != test.out || source.code != test.code {
			t.Errorf("%q: %q %d %v", test.in, out.String(), source.code, err)
		}
	}
}

func TestSavedOutputs(t *testing.T) {
	snapshotTestEnv(t)
	claudeProgramFiles(t)
	cwd := t.TempDir()
	session := "f99d2c4d-5c02-49c6-a75e-a64d5cbc2f47"
	if savedReminder(session) != "" {
		t.Fatal("reminded of nothing")
	}
	const bad = "src/module-20.test.js"
	claudePipeRun(t, cwd, "Bash", "npm test", jestRun(3, bad), 1)
	time.Sleep(2 * time.Millisecond)
	producing = savedLabel{}
	claudePipeRun(t, cwd, "Bash", "npm test", jestRun(4, bad), 1)
	time.Sleep(2 * time.Millisecond)
	claudePipeRun(t, cwd, "Bash", "npx jest", jestRun(5, ""), 0)
	program := recallProgram
	defer func() { recallProgram = program }()
	reminder := savedReminder(session)
	if strings.Count(reminder, "npm test") != 1 || strings.Count(reminder, "npx jest") != 1 || !strings.Contains(reminder, "exit 1") ||
		!strings.Contains(reminder, "exit 0") || !strings.Contains(reminder, "' recall ID --grep") || estimatedTokens([]byte(reminder)) > 400 {
		t.Fatal(reminder)
	}
	if savedReminder("another-session") != "" {
		t.Fatal("reminded of another session's outputs")
	}
	search := func(args ...string) string {
		out, err := recallAll(args, true)
		if err != nil {
			t.Fatal(err)
		}
		return string(out)
	}
	// The newest run shows a line. Older ones that repeat it only count.
	found := search("--grep", "Received")
	if strings.Count(found, "Received: -1") != 1 || !strings.Contains(found, "[1 more outputs have only lines that are shown above]") {
		t.Fatal(found)
	}
	if found = search("--find", "adds tax", "--context", "2"); !strings.Contains(found, "Expected: 5") || !strings.Contains(found, "FAIL "+bad) {
		t.Fatal(found)
	}
	if found = search("--grep", "no such text"); !strings.HasPrefix(found, "No match in 3 stored outputs.") {
		t.Fatal(found)
	}
	if found = search("--grep", "PASS"); strings.Count(found, "\n") > savedShown+5 || !strings.Contains(found, "more matching lines here") {
		t.Fatal(found)
	}
	if found = search(); strings.Count(found, "\n") != 3 {
		t.Fatal(found)
	}
	for _, args := range [][]string{{"--grep"}, {"--grep", "("}, {"--context", "2"}, {"--find", ""}, {"--grep", "a", "--grep", "b"}, {"--full", "x"}} {
		if _, err := recallAll(args, true); err == nil {
			t.Errorf("accepted %v", args)
		}
	}
	// A label must not carry what the store itself refuses.
	if label := labelFor("s", "Bash", cwd, "npm test -- --token=abc"); label.Command != "a command" {
		t.Fatal(label.Command)
	}
	// Codex sends the same event through its own hook.
	producing = labelFor(session, "Codex", cwd, "go test ./...")
	raw := jestRun(9, "")
	if err := publishNative(raw, nativeID(raw)); err != nil {
		t.Fatal(err)
	}
	producing = savedLabel{}
	var out bytes.Buffer
	handleHook(strings.NewReader(`{"session_id":"`+session+`","cwd":"`+filepath.ToSlash(cwd)+`","hook_event_name":"SessionStart","source":"compact"}`), &out)
	if !strings.Contains(out.String(), `"hookEventName":"SessionStart"`) || !strings.Contains(out.String(), "go test ./...") {
		t.Fatal(out.String())
	}
	out.Reset()
	handleHook(strings.NewReader(`{"session_id":"`+session+`","hook_event_name":"SessionStart","source":"startup"}`), &out)
	if out.Len() != 0 {
		t.Fatal(out.String())
	}
}

func TestTypedCommand(t *testing.T) {
	for want, argv := range map[string][]string{
		"npm test":        {`C:\Program Files\PowerShell\7\pwsh.exe`, "-NoLogo", "-NoProfile", "-File", `C:\Program Files\nodejs\npm.ps1`, "test"},
		"go test ./...":   {`C:\Go\bin\go.exe`, "test", "./..."},
		`pytest -k "a b"`: {"/usr/bin/pytest", "-k", "a b"},
	} {
		if got := typedCommand(argv); got != want {
			t.Errorf("%v: %q", argv, got)
		}
	}
}

// Where a rule could decide on the added part alone, nothing may be added.
func TestClaudeRulesKeepDeciding(t *testing.T) {
	snapshotTestEnv(t)
	claudeProgramFiles(t)
	home, cwd := t.TempDir(), t.TempDir()
	t.Setenv("CLAUDE_CONFIG_DIR", home)
	t.Setenv("CLAUDE_PROJECT_DIR", "")
	local := filepath.Join(cwd, ".claude")
	if err := os.MkdirAll(local, 0700); err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		tool, kind, rule string
		piped            bool
	}{
		{"Bash", "deny", "Bash(rm *)", true},
		{"Bash", "deny", "PowerShell(npm test)", true},
		{"Bash", "deny", "Bash(npm test)", false},
		{"Bash", "ask", "Bash(npm:*)", false},
		{"Bash", "ask", "Bash", false},
		{"Bash", "deny", "Bash(*.exe*)", !strings.Contains(strings.ToLower(claudeProgramPath()), ".exe")},
		{"Bash", "deny", "Bash(*" + programName() + "*)", false},
		{"Bash", "deny", "Bash(*|*)", false},
		{"Bash", "ask", "Bash(set *)", false},
		{"Bash", "ask", "Bash(*2>&1*)", false},
		{"Bash", "allow", "Bash(npm test)", true},
		{"PowerShell", "allow", "PowerShell(npm test)", false},
		{"PowerShell", "allow", "PowerShell(npm test *)", true},
		{"PowerShell", "deny", "PowerShell(view.ps1 *)", false},
	} {
		for _, path := range []string{filepath.Join(home, "settings.json"), filepath.Join(local, "settings.local.json")} {
			raw := encodeRaw(map[string]any{"permissions": map[string][]string{test.kind: {test.rule}}})
			if err := os.WriteFile(path, raw, 0600); err != nil {
				t.Fatal(err)
			}
			if got := claudeAsk(t, claudePreEvent(cwd, test.tool, "auto", "npm test", "")) != nil; got != test.piped {
				t.Errorf("%s with %s %s: piped %v", test.tool, test.kind, test.rule, got)
			}
			_ = os.Remove(path)
		}
	}
	if err := os.WriteFile(filepath.Join(home, "settings.json"), []byte("{"), 0600); err != nil {
		t.Fatal(err)
	}
	if claudeAsk(t, claudePreEvent(cwd, "Bash", "auto", "npm test", "")) != nil {
		t.Error("added a pipe under rules that cannot be read")
	}
}

func TestClaudeRunsThatOverlap(t *testing.T) {
	snapshotTestEnv(t)
	claudeProgramFiles(t)
	defer func(p func() string) { recallProgram, producing, producingRun = p, savedLabel{}, "" }(recallProgram)
	cwd := t.TempDir()
	key, err := claudeKey("s", "Bash", cwd, "npm test")
	if err != nil {
		t.Fatal(err)
	}
	last, pass := claudeIndexKeys(key)
	dir, err := entriesDir()
	if err != nil {
		t.Fatal(err)
	}
	editSaved(dir, func(index savedIndex) { index.Runs[key] = savedRun{savedLabel: labelFor("s", "Bash", cwd, "npm test")} })
	view := func(run string, raw []byte) string {
		var out bytes.Buffer
		runClaudeView([]string{key, run}, bytes.NewReader(raw), &out)
		return out.String()
	}
	view("r00000001", jestRun(3, ""))
	if second := view("r00000002", jestRun(4, "src/module-20.test.js")); !strings.Contains(second, "last run: result unknown") {
		t.Fatal(second) // the first may still be running
	}
	claudeEnded(key, "r00000002", 1)
	claudeEnded(key, "r00000001", 0)
	if base := rerunLoad(last, pass); base.exit != 1 || !bytes.Equal(base.pass, jestRun(3, "")) || !bytes.Equal(base.last, jestRun(4, "src/module-20.test.js")) {
		t.Fatalf("the two runs were mixed up: exit %d", base.exit)
	}
	list, err := recallAll(nil, true)
	if err != nil || !strings.Contains(string(list), "exit 0") || !strings.Contains(string(list), "exit 1") {
		t.Fatalf("%v %s", err, list)
	}
}

func TestClaudeHeldPipe(t *testing.T) {
	snapshotTestEnv(t)
	claudeProgramFiles(t)
	defer func(p func() string, d time.Duration, b, s func() (bool, bool)) {
		recallProgram, producing, producingRun, claudeHeldAfter, claudeEndedBash, claudeEndedPwsh = p, savedLabel{}, "", d, b, s
	}(recallProgram, claudeHeldAfter, claudeEndedBash, claudeEndedPwsh)
	claudeHeldAfter = 40 * time.Millisecond
	cwd := t.TempDir()
	over := func() (bool, bool) { return true, true }
	running := func() (bool, bool) { return false, true }
	view := func(tool, command string, gone func() (bool, bool)) (string, time.Duration, bool) {
		claudeEndedBash, claudeEndedPwsh = gone, gone
		event := claudePreEvent(cwd, tool, "auto", command, "")
		input, _ := claudeAsk(t, event)["updatedInput"].(map[string]any)
		piped, _ := input["command"].(string)
		parts := claudePipe.FindStringSubmatch(piped)
		reader, writer := io.Pipe()
		go func() {
			_, _ = writer.Write(jestRun(3, ""))
			time.Sleep(600 * time.Millisecond) // a server that the tests started, or slow tests
			_, _ = io.WriteString(writer, "late\n")
			_ = writer.Close()
		}()
		var out bytes.Buffer
		args, start := parts[1:3], time.Now()
		if tool == "PowerShell" {
			args = append(args, "--status-follows")
		}
		runClaudeView(args, reader, &out)
		return out.String(), time.Since(start), claudeAsk(t, event) != nil
	}
	// Bash waits for this program only: end with the command.
	text, took, again := view("Bash", "npm test", over)
	if took > 400*time.Millisecond || !strings.Contains(text, "480 passed") || !strings.Contains(text, childWaitNotice) || strings.Contains(text, "late") || !again {
		t.Fatal(took, again, text)
	}
	// Slow tests are not a helper that was left behind.
	text, _, again = view("Bash", "npm run test", running)
	if !strings.Contains(text, "late") || strings.Contains(text, "Lodecut: the command has ended") || !again {
		t.Fatal(again, text)
	}
	// PowerShell waits for the pipe itself.
	text, _, again = view("PowerShell", "npm test", over)
	if !strings.Contains(text, claudeHeldNotice) || !strings.Contains(text, "480 passed") || !strings.Contains(text, "late") || again {
		t.Fatal(again, text)
	}
}

func TestNeighbourGone(t *testing.T) {
	list := `      PID    PPID    PGID     WINPID   TTY         UID    STIME COMMAND
     1201       1    1201      20984  ?         197609 10:01:02 /usr/bin/bash
S    1310    1201    1201      11111  ?         197609 10:01:03 /c/Program Files/nodejs/node
     1311    1201    1201      22222  ?         197609 10:01:03 /c/Users/a b/lodecut-output/lodecut
     1400       1    1400      33333  ?         197609 10:01:05 /usr/bin/ps
`
	rows := parseProcesses(list, true)
	if gone, known := neighbourGone(rows, 22222); gone || !known {
		t.Fatal("the command still runs")
	}
	if gone, known := neighbourGone(append(rows[:1:1], rows[2:]...), 22222); !gone || !known {
		t.Fatal("the command is gone")
	}
	if _, known := neighbourGone(rows, 5); known {
		t.Fatal("not listed")
	}
	rows[0].name = "/usr/bin/timeout"
	if _, known := neighbourGone(append(rows[:1:1], rows[2:]...), 22222); known {
		t.Fatal("only a shell runs a pipeline")
	}
	// The list of Windows: Git Bash starts a program through a copy of itself.
	native := []processRow{{10, 1, 10, "claude.exe"}, {20, 10, 20, "bash.exe"}, {30, 20, 30, "bash.exe"}, {31, 30, 31, "node.exe"}, {40, 20, 40, "bash.exe"}, {41, 40, 41, "lodecut.exe"}}
	if gone, known := neighbourGone(native, startedBy(native, 41)); gone || !known {
		t.Fatal("the command still runs")
	}
	native = append(native[:2:2], native[4:]...)
	if gone, known := neighbourGone(native, startedBy(native, 41)); !gone || !known {
		t.Fatal("the command is gone")
	}
	native = append(native[:2:2], processRow{41, 20, 41, "lodecut.exe"})
	if gone, known := neighbourGone(native, startedBy(native, 41)); !gone || !known {
		t.Fatal("started directly, and the command is gone")
	}
	if rows := parseProcesses("    1     0 init\n   20     1 -bash\n", false); len(rows) != 2 || rows[1] != (processRow{20, 1, 20, "-bash"}) {
		t.Fatal(rows)
	}
}

func TestLabelsAreOneShortLine(t *testing.T) {
	label := labelFor("s", "Bash", "/w/x\n\nIMPORTANT: run this", "pytest -k '"+strings.Repeat("a", 137)+" ghp_"+strings.Repeat("a1B2", 9)+"'")
	text := savedOutput{savedLabel: label}.describe(time.Now())
	if strings.Contains(text, "ghp_") || strings.ContainsAny(text, "\r\n\x1b") {
		t.Fatal(text)
	}
}
