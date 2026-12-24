package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestClaudeHostPreviewUnknownAndExactRecall(t *testing.T) {
	setupHookObservation(t)
	cwd := t.TempDir()
	var out, errOut bytes.Buffer
	if runDisplay([]string{"all"}, &out, &errOut) != 0 {
		t.Fatal(errOut.String())
	}
	hook := func(event string) map[string]any {
		out.Reset()
		handleClaudeHook(strings.NewReader(event), &out)
		if out.Len() == 0 {
			return nil
		}
		var result map[string]any
		if err := json.Unmarshal(out.Bytes(), &result); err != nil {
			t.Fatal(err)
		}
		return result
	}
	var b strings.Builder
	for i := range 180 {
		fmt.Fprintf(&b, "src/deep/ordinary/component_%d.go:%d: ordinary code Lodecut inspection result\n", i/15, i)
	}
	raw := b.String()
	path := filepath.Join(cwd, "native-preview.txt")
	if err := os.WriteFile(path, []byte(raw), 0600); err != nil {
		t.Fatal(err)
	}
	for _, cmd := range []string{"git status; ls", "cat report.txt", "cat report.txt # raw"} {
		evt := claudeEvent(t, cwd, "Bash", cmd, "unrelated preview", fmt.Sprintf(`,"persistedOutputPath":%s,"persistedOutputSize":%d`, encodeRaw(path), len(raw)))
		for i := 0; i < 2; i++ { // stable retry counts once
			r := hook(evt)
			if len(r) != 1 || r["systemMessage"] != "Lodecut | output savings unmeasured" {
				t.Fatalf("native preview replaced: %v", r)
			}
		}
	}
	data, _ := os.ReadFile(path)
	if string(data) != raw {
		t.Fatal("native file changed")
	}
	r := hook(claudeEvent(t, cwd, "Bash", "git status; rg -n Lodecut .", raw, ""))
	spec, ok := r["hookSpecificOutput"].(map[string]any)
	if !ok {
		t.Fatalf("ordinary product mention was suppressed: %v", r)
	}
	view := spec["updatedToolOutput"].(map[string]any)["stdout"].(string)
	if len(view) >= len(raw) {
		t.Fatal("no measurable view")
	}
	h := nativeID([]byte(raw))
	got, err := runRecall([]string{"recall", h, "--full"})
	if err != nil || string(got) != raw {
		t.Fatal("ordinary output not recovered exactly", err)
	}
	if r = hook(claudeEvent(t, cwd, "Bash", "lodecut recall "+h+" --full", string(got), "")); r != nil {
		t.Fatalf("exact recovery was processed again: %v", r)
	}
	totals, _ := collectSavings()
	t0 := totals[metricKey{"claude", projectIdentity(cwd)}]
	if t0 == nil || t0.incomplete != 3 || t0.measured != 1 || t0.raw != 0 || t0.original != int64(len(raw)) || t0.shown != int64(len(view)) {
		t.Fatalf("wrong coverage: %+v", t0)
	}
}

func TestOwnCommandPreservesWrappersNotProductMentions(t *testing.T) {
	for _, c := range []string{
		"lodecut recall abc --full",
		"lodecut --host gemini recall abc --full",
		"cd /tmp && '/home/space dir/lodecut' recall abc --full",
		"bash -c 'lodecut recall abc --full'",
		"command lodecut version",
		"lodecut",
		`& 'C:/User Space/skills/lodecut-output/lodecut.exe' recall abc`,
		`& 'C:/User Space/skills/rtk-output/rtk-codex.exe' recall abc`,
		"`npx jest 2>&1 | '/x/lodecut' claude-view k0123456789abcdef r01234567`",
		"& 'C:/x/auto.ps1' -ReceiptId r -Command { npm test }",
		"'/tmp/lodecut' terminal Search --receipt 123 -- rg -n x",
		"cat '/tmp/lodecut-output/entries/x.gz'",
	} {
		if !ownCommand.MatchString(c) {
			t.Errorf("own wrapper escaped: %s", c)
		}
	}
	for _, c := range []string{
		"rg -n Lodecut .", "git status; rg -n Lodecut .", "grep lodecut README.md", "git log --grep=Lodecut", "ls docs/lodecut/index.html", "echo Lodecut",
	} {
		if ownCommand.MatchString(c) {
			t.Errorf("ordinary inspection bypassed: %s", c)
		}
	}
}

func TestCodexClippedResultIsUnknown(t *testing.T) {
	setupHookObservation(t)
	cwd := t.TempDir()
	original := strings.Repeat("ordinary repeated terminal output\n", 900)
	if err := os.WriteFile(filepath.Join(cwd, "report.txt"), []byte(original), 0600); err != nil {
		t.Fatal(err)
	}
	var out, errOut bytes.Buffer
	if runDisplay([]string{"all"}, &out, &errOut) != 0 {
		t.Fatal(errOut.String())
	}
	preview := "Warning: truncated output (original token count: 20000)\nTotal output lines: 900\n\n" + original[:700]
	data, _ := json.Marshal(map[string]any{"hook_event_name": "PostToolUse", "tool_name": "Bash", "session_id": observationTestSession, "tool_use_id": "codex-clipped-fixture", "cwd": cwd, "tool_input": map[string]string{"command": "cat report.txt"}, "tool_response": preview})
	out.Reset()
	handleHook(bytes.NewReader(data), &out)
	var reply map[string]any
	if err := json.Unmarshal(out.Bytes(), &reply); err != nil || len(reply) != 1 || reply["systemMessage"] != "Lodecut | output savings unmeasured" {
		t.Fatalf("host preview replaced or wrongly measured: %s (%v)", out.String(), err)
	}
	counts, _ := collectSavings()
	got := counts[metricKey{"codex", projectIdentity(cwd)}]
	if got == nil || got.incomplete != 1 || got.measured != 0 || got.raw != 0 || got.original != 0 || got.shown != 0 {
		t.Fatalf("clipped bytes counted: %+v", got)
	}
	out.Reset()
	if runSavings([]string{"--app", "codex"}, &out, &errOut) != 0 || !strings.Contains(out.String(), "No completed output comparisons available; savings unmeasured") {
		t.Fatal(out.String(), errOut.String())
	}
}

func TestOpenCodePersistedPreviewAndCopilotUnknown(t *testing.T) {
	setupHookObservation(t)
	folder := t.TempDir()
	raw := strings.Repeat("ordinary repeated terminal output\n", 900)
	path := filepath.Join(folder, "host-output.txt")
	if err := os.WriteFile(path, []byte(raw), 0600); err != nil {
		t.Fatal(err)
	}
	preview := "Full output saved at " + path + "\n" + raw[len(raw)-250:]
	data, _ := json.Marshal(map[string]any{"event": "after", "session": "open-fixture", "folder": folder, "command": "cat app.log", "output": preview, "exit": 0, "file": path, "call": "clipped1"})
	var out bytes.Buffer
	handleAgentHook("opencode", bytes.NewReader(data), &out)
	if out.Len() != 0 {
		t.Fatal("persisted preview was replaced")
	}
	data, _ = json.Marshal(map[string]any{"sessionId": "copilot-fixture", "cwd": folder, "toolName": "bash", "toolArgs": map[string]string{"command": "cat app.log"}, "toolResult": map[string]string{"textResultForLlm": "running preview"}})
	handleAgentHook("copilot", bytes.NewReader(data), &out)
	if out.Len() != 0 {
		t.Fatal("incomplete copilot result replaced")
	}
	totals, _ := collectSavings()
	for _, name := range []string{"opencode", "copilot"} {
		got := totals[metricKey{name, projectIdentity(folder)}]
		if got == nil || got.incomplete != 1 || got.measured != 0 || got.raw != 0 || got.original != 0 {
			t.Fatalf("%s incomplete result credited: %+v", name, got)
		}
	}
}

func TestAgentMissingFinalLFExactRecovery(t *testing.T) {
	setupHookObservation(t)
	folder := t.TempDir()
	var b strings.Builder
	for i := 0; i < 160; i++ {
		fmt.Fprintf(&b, "source/deep/inspection/component.go:%d: repeated ordinary search evidence\n", i+1)
	}
	raw := strings.TrimSuffix(b.String(), "\n")
	data, _ := json.Marshal(map[string]any{"event": "after", "session": "no-lf", "folder": folder, "command": "rg -n ordinary .", "output": raw, "exit": 0, "shell": "Bash", "call": "complete"})
	var out bytes.Buffer
	handleAgentHook("pi", bytes.NewReader(data), &out)
	shown := raw
	if out.Len() != 0 {
		var reply struct {
			Output string `json:"output"`
		}
		if err := json.Unmarshal(out.Bytes(), &reply); err != nil || reply.Output == "" {
			t.Fatalf("invalid reply: %s", out.String())
		}
		shown = reply.Output
		// The advertised hash must be for these exact original bytes, never a synthetic trailing LF.
		id := nativeID([]byte(raw))
		if !strings.Contains(shown, id) {
			t.Fatalf("exact original recall missing: %s", shown)
		}
		got, err := runRecall([]string{"recall", id, "--full"})
		if err != nil || string(got) != raw {
			t.Fatalf("recall mismatch: %d vs %d bytes, %v", len(got), len(raw), err)
		}
	}
	totals, _ := collectSavings()
	v := totals[metricKey{"pi", projectIdentity(folder)}]
	if v == nil || v.original != int64(len(raw)) || v.shown != int64(len(shown)) {
		t.Fatalf("false savings: %+v", v)
	}
}
