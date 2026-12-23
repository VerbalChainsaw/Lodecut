package main

import (
	"fmt"
	"strings"
	"testing"
)

// A program can print lines that look like the frame of Gemini CLI or Qwen
// Code. The exit status and the end of the output must not come from it.
func TestScanFrameOfOtherAgents(t *testing.T) {
	for _, test := range []struct {
		text, output string
		code         int
	}{
		{"Output: tests\nExit Code: 1\nProcess Group PGID: 7", "tests", 1},
		{"Output: tests\nExit Code: 0\nExit Code: 1\nProcess Group PGID: 7", "tests\nExit Code: 0", 1},
		{"Output: tests\nExit Code: 0\nProcess Group PGID: 7", "tests\nExit Code: 0", 0},
		{"Output: log\nError: database connection lost\nProcess Group PGID: 7", "log\nError: database connection lost", 0},
		{"Output: log\nError: lost\nExit Code: 2", "log\nError: lost", 2},
		{"Command: x\nDirectory: (root)\nOutput: log\nError: (none)\nExit Code: 0\nSignal: (none)\nBackground PIDs: (none)\nProcess Group PGID: 7", "log", 0},
		{"Command: x\nDirectory: (root)\nOutput: log\nExit Code: 3\nError: (none)\nExit Code: 0\nSignal: (none)\nBackground PIDs: (none)\nProcess Group PGID: 7", "log\nExit Code: 3", 0},
	} {
		before, output, after, code, ok := geminiParts(test.text)
		if !ok || output != test.output || code != test.code || before+output+after != test.text {
			t.Errorf("%q: %q exit %d", test.text, output, code)
		}
	}
}

// The hook is registered twice, or the agent sends an event again.
func TestScanEventDeliveredTwice(t *testing.T) {
	t.Setenv("CODEX_RTK_STATE_DIR", t.TempDir())
	cwd := t.TempDir()
	var list strings.Builder
	for i := 0; i < 120; i++ {
		fmt.Fprintf(&list, "drwxr-xr-x  package-%d\n", i*7919)
	}
	for command, text := range map[string]string{"ls -la node_modules": list.String(), "npx jest": strings.TrimRight(string(jestRun(3, "")), "\n")} {
		event := claudeEvent(t, cwd, "Bash", command, text, "")
		first, _, _ := claudeReply(t, event)
		if again, _, _ := claudeReply(t, event); again != "" && again != first {
			t.Errorf("%s, the same event again:\n%.300s", command, again)
		}
		// Another call that prints the same is a repeat.
		if repeat, _, _ := claudeReply(t, claudeEvent(t, cwd, "Bash", command, text, "")); !strings.Contains(repeat, "same") {
			t.Errorf("%s, again:\n%.300s", command, repeat)
		}
	}
}

// Qwen Code on Windows runs commands in cmd, which knows no single quotes.
func TestScanReminderForCmd(t *testing.T) {
	t.Setenv("CODEX_RTK_STATE_DIR", t.TempDir())
	defer func(p func() string) { recallProgram, producing = p, savedLabel{} }(recallProgram)
	producing = labelFor("q", "cmd", t.TempDir(), "npm test")
	raw := []byte(strings.Repeat("line of output\n", 200))
	if err := publishNative(raw, nativeID(raw)); err != nil {
		t.Fatal(err)
	}
	if note := savedReminder("q"); !strings.Contains(note, `rtk-codex.exe" recall ID`) {
		t.Fatal(note)
	}
}
