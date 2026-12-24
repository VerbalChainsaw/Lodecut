package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestGuidedHostDiscoveryAndCustomHomes(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("PATH", "")
	t.Setenv("CODEX_HOME", "")
	t.Setenv("CLAUDE_CONFIG_DIR", "")
	t.Setenv("COPILOT_HOME", "")
	t.Setenv("XDG_CONFIG_HOME", "")
	t.Setenv("DSH_HOME", "")
	t.Setenv("HERMES_HOME", "")
	gemini, pi := filepath.Join(home, "gemini-root"), filepath.Join(home, "pi-custom")
	t.Setenv("GEMINI_CLI_HOME", gemini)
	t.Setenv("PI_CODING_AGENT_DIR", pi)
	for _, dir := range []string{filepath.Join(gemini, ".gemini"), pi, filepath.Join(home, ".config", "opencode")} {
		if err := os.MkdirAll(dir, 0700); err != nil {
			t.Fatal(err)
		}
	}
	call := func(want int, args ...string) string {
		t.Helper()
		var out, errOut bytes.Buffer
		if got := setupCommand(args, &out, &errOut); got != want {
			t.Fatalf("%v: got %d want %d %s %s", args, got, want, out.String(), errOut.String())
		}
		return out.String() + errOut.String()
	}
	report := call(0, "hosts")
	for _, s := range []string{"gemini: profile present; CLI not on native PATH; observe-only", "pi: profile present; CLI not on native PATH", "opencode: profile present; CLI not on native PATH", "DeepSeek Harness", "Hermes Agent"} {
		if !strings.Contains(report, s) {
			t.Fatalf("missing %q in %s", s, report)
		}
	}
	call(1, "install") // folders alone do not mean active native clients
	call(1, "install", "gemini", "deepseek")
	pathGemini := filepath.Join(gemini, ".gemini", "settings.json")
	pathPi := filepath.Join(pi, "extensions", "lodecut.ts")
	if _, err := os.Stat(pathGemini); !os.IsNotExist(err) {
		t.Fatal("automatic or unsupported plan changed config")
	}
	// The Director can explicitly select a custom Desktop profile without a
	// command on PATH, but it is not advertised as a verified CLI session.
	call(0, "plan", "install", "gemini", "pi")
	call(0, "install", "gemini", "pi")
	for _, p := range []string{pathGemini, pathPi} {
		if _, err := os.Stat(p); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := os.Stat(filepath.Join(home, ".pi")); !os.IsNotExist(err) {
		t.Fatal("default Pi profile was changed")
	}
	if _, err := os.Stat(filepath.Join(home, ".gemini")); !os.IsNotExist(err) {
		t.Fatal("default Gemini profile was changed")
	}
	call(0, "remove", "gemini", "pi")
	if _, err := os.Stat(pathPi); !os.IsNotExist(err) {
		t.Fatal("Pi extension not removed")
	}
	t.Setenv("PI_CODING_AGENT_DIR", filepath.Join(gemini, ".gemini"))
	if text := call(1, "install", "gemini", "pi"); !strings.Contains(text, "same profile") {
		t.Fatal(text)
	}
}

func TestPassiveHostUnknownCoverage(t *testing.T) {
	setupHookObservation(t)
	cwd := t.TempDir()
	evt := map[string]any{"hook_event_name": "AfterTool", "session_id": "s", "tool_use_id": "g", "cwd": cwd, "tool_name": "run_shell_command", "tool_input": map[string]string{"command": "cat fixture.log"}, "tool_response": map[string]string{"llmContent": "Output: ... [Tool output truncated to conserve memory. For full output see: /a/file]"}}
	b, _ := json.Marshal(evt)
	var out bytes.Buffer
	handleAgentHook("gemini", bytes.NewReader(b), &out)
	if out.Len() != 0 {
		t.Fatal("clipped Gemini result modified")
	}
	evt = map[string]any{"event": "raw", "session": "s", "call": "pi", "folder": cwd, "command": "cat fixture.log", "output": "partial text", "shell": "Bash", "exit": 0}
	b, _ = json.Marshal(evt)
	handleAgentHook("pi", bytes.NewReader(b), &out)
	if out.Len() != 0 {
		t.Fatal("ambiguous Pi raw result modified")
	}
	counts, _ := collectSavings()
	for _, name := range []string{"gemini", "pi"} {
		t0 := counts[metricKey{name, projectIdentity(cwd)}]
		if t0 == nil || t0.incomplete != 1 || t0.original != 0 || t0.shown != 0 || t0.raw != 0 {
			t.Fatalf("%s false complete result: %+v", name, t0)
		}
	}
}
