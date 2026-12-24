package main

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func putFile(t *testing.T, path, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0600); err != nil {
		t.Fatal(err)
	}
}

func readText(path string) string { data, _ := os.ReadFile(path); return string(data) }

// What the installer of RTK-Codex 1.3.0 left for Claude Code, next to settings
// of the user.
func rtkForClaude(t *testing.T, home, before string) (folder string) {
	t.Helper()
	folder = filepath.Join(home, rtkFolder)
	exe := filepath.Join(folder, rtkProgram)
	settings, added, err := editClaudeSettings([]byte(before), exe, claudeRulesOf(folder, rtkProgram), true)
	if err != nil {
		t.Fatal(err)
	}
	putFile(t, filepath.Join(home, "settings.json"), string(settings))
	putFile(t, exe, "old program")
	putFile(t, filepath.Join(folder, claudeViewName), "old script")
	hash := func(text string) string { return fmt.Sprintf("%x", sha256.Sum256([]byte(text))) }
	putFile(t, filepath.Join(folder, rtkRecord), string(encodeRaw(rtkInstall{Version: 1, SHA256: hash("old program"), Script: hash("old script"), Rules: added})))
	putFile(t, filepath.Join(folder, "."+rtkState, "entries", strings.Repeat("a", 32)+".gz"), "kept")
	return folder
}

func TestSetupReplacesRTKForClaude(t *testing.T) {
	t.Setenv("LODECUT_STATE_DIR", "")
	home := filepath.Join(t.TempDir(), "claude")
	settings := filepath.Join(home, "settings.json")
	before := `{"permissions":{"allow":["Bash(git status)"]},"hooks":{"PreToolUse":[{"matcher":"Bash","hooks":[{"type":"command","command":"theirs"}]}]},"model":"opus"}`
	old := rtkForClaude(t, home, before)
	message, err := claudeSetupIn(home, true)
	if err != nil || !strings.Contains(message, "It replaces RTK-Codex.") {
		t.Fatalf("%q %v", message, err)
	}
	text := readText(settings)
	if strings.Contains(text, "rtk") || strings.Count(text, `"claude-hook"`) != len(claudeEvents) || strings.Count(text, "set -o pipefail") != 1 ||
		!strings.Contains(text, "theirs") || !strings.Contains(text, "Bash(git status)") || !strings.Contains(text, `"model": "opus"`) {
		t.Fatalf("settings after the upgrade:\n%s", text)
	}
	if _, err := os.Stat(old); err == nil {
		t.Fatal("the folder of RTK-Codex is still there")
	}
	if readText(filepath.Join(home, ourFolder, "."+ourState, "entries", strings.Repeat("a", 32)+".gz")) != "kept" {
		t.Fatal("a kept output did not move along")
	}
	if _, err := claudeSetupIn(home, false); err != nil {
		t.Fatal(err)
	}
	text = readText(settings)
	if strings.Contains(text, "lodecut") || strings.Contains(text, "pipefail") || !strings.Contains(text, "theirs") {
		t.Fatalf("settings after the uninstall:\n%s", text)
	}

	// A program that someone changed stays, but nothing uses it any more.
	old = rtkForClaude(t, home, before)
	putFile(t, filepath.Join(old, rtkProgram), "changed")
	message, err = claudeSetupIn(home, true)
	if err != nil || !strings.Contains(message, "no longer used") || readText(filepath.Join(old, rtkProgram)) != "changed" || strings.Contains(readText(settings), "rtk") {
		t.Fatalf("%q %v", message, err)
	}
}

func TestSetupReplacesRTKForAgents(t *testing.T) {
	t.Setenv("GEMINI_CLI_HOME", "")
	t.Setenv("PI_CODING_AGENT_DIR", "")
	t.Setenv("LODECUT_STATE_DIR", "")
	t.Setenv("COPILOT_HOME", "")
	t.Setenv("XDG_CONFIG_HOME", "")
	user := t.TempDir()
	folder := filepath.Join(user, rtkAgentFolder)
	exe := filepath.Join(folder, rtkProgram)
	gemini, err := agentTargets["gemini"].edit([]byte(`{"theme":"dark"}`), "", exe, true)
	if err != nil {
		t.Fatal(err)
	}
	putFile(t, filepath.Join(user, ".gemini", "settings.json"), string(gemini))
	putFile(t, filepath.Join(user, ".copilot", "hooks", "rtk-codex.json"), string(legacyAgentConfig("copilot", exe)))
	putFile(t, filepath.Join(user, ".config", "opencode", "plugins", "rtk-codex.js"), string(legacyAgentConfig("opencode", exe)))
	putFile(t, exe, "old program")
	putFile(t, filepath.Join(folder, rtkRecord), string(encodeRaw(rtkInstall{Version: 1, SHA256: fmt.Sprintf("%x", sha256.Sum256([]byte("old program"))), Agents: []string{"gemini", "copilot", "opencode"}})))
	putFile(t, filepath.Join(folder, "."+rtkState, "entries", strings.Repeat("b", 32)+".gz"), "kept")
	for i, name := range []string{"gemini", "copilot", "opencode"} {
		message, err := agentSetupIn(user, name, true)
		if err != nil || strings.Contains(message, "replaces") != (i == 2) {
			t.Fatalf("%s: %q %v", name, message, err)
		}
		// The others go on with the old program until they are installed anew.
		if _, err := os.Stat(exe); (err == nil) != (i < 2) {
			t.Fatalf("after %s the old program: %v", name, err)
		}
	}
	if text := readText(filepath.Join(user, ".gemini", "settings.json")); strings.Contains(text, "rtk") || !strings.Contains(text, "lodecut") || !strings.Contains(text, "dark") {
		t.Fatalf("gemini: %s", text)
	}
	for _, file := range []string{".copilot/hooks/", ".config/opencode/plugins/"} {
		found, _ := filepath.Glob(filepath.Join(user, filepath.FromSlash(file), "*"))
		if len(found) != 1 || !strings.Contains(found[0], "lodecut") {
			t.Fatalf("%s holds %v", file, found)
		}
	}
	if readText(filepath.Join(user, agentFolder, "."+ourState, "entries", strings.Repeat("b", 32)+".gz")) != "kept" {
		t.Fatal("a kept output did not move along")
	}
	if _, err := os.Stat(folder); err == nil {
		t.Fatal("the folder of RTK-Codex is still there")
	}
}

func TestRecallAfterRTK(t *testing.T) {
	// The Codex layout: the store is next to the folder with the skills.
	profile := t.TempDir()
	t.Setenv("LODECUT_STATE_DIR", "")
	app := filepath.Join(profile, "skills", ourFolder)
	one, two := strings.Repeat("c", 32)+".gz", strings.Repeat("d", 32)+".gz"
	putFile(t, filepath.Join(profile, rtkState, "entries", one), "one")
	sandboxed := temporaryStoreOf(rtkState, filepath.Join(profile, rtkState))
	t.Cleanup(func() { _ = os.RemoveAll(sandboxed) })
	putFile(t, filepath.Join(sandboxed, "entries", two), "two")
	if err := adoptOutputs(app); err != nil {
		t.Fatal(err)
	}
	usual := filepath.Join(profile, ourState)
	moved := temporaryStoreOf(ourState, usual)
	t.Cleanup(func() { _ = os.RemoveAll(moved) })
	if recallDirOf(app) != usual || readText(filepath.Join(usual, "entries", one)) != "one" || readText(filepath.Join(moved, "entries", two)) != "two" {
		t.Fatal("the outputs did not move along")
	}
	// Outputs that came later are added, and nothing is overwritten.
	putFile(t, filepath.Join(profile, rtkState, "entries", one), "other")
	putFile(t, filepath.Join(profile, rtkState, "entries", two), "later")
	if err := adoptOutputs(app); err != nil || readText(filepath.Join(usual, "entries", one)) != "one" || readText(filepath.Join(usual, "entries", two)) != "later" {
		t.Fatalf("the second time: %v", err)
	}
}

func TestOldNamesStillCount(t *testing.T) {
	t.Setenv("CODEX_RTK_DISABLE", "1")
	t.Setenv("CODEX_RTK_RECALL_MAX_MB", "7")
	t.Setenv("LODECUT_RECALL_MAX_MB", "9")
	t.Setenv("LODECUT_DISABLE", "")
	os.Unsetenv("LODECUT_DISABLE")
	adoptEnvironment()
	if os.Getenv("LODECUT_DISABLE") != "1" || os.Getenv("LODECUT_RECALL_MAX_MB") != "9" {
		t.Fatal("settings under the old name")
	}
	for _, name := range []string{"auto.ps1", "lodecut.exe"} { // rewriting needs them next to the program
		if path := filepath.Join(appDir(), name); readText(path) == "" {
			putFile(t, path, "stand-in")
			t.Cleanup(func() { _ = os.Remove(path) })
		}
	}
	if now, before := rewrite("python emit.py # lodecut-pages", ""), rewrite("python emit.py # rtk-pages", ""); now == "" || now != before {
		t.Fatalf("%q and %q", now, before)
	}
	if !ownCommand.MatchString(`& 'C:/x/skills/rtk-output/rtk-codex.exe' recall abc`) || !ownCommand.MatchString(`& 'C:/x/skills/lodecut-output/lodecut.exe' recall abc`) {
		t.Fatal("a recall command counts as an ordinary one")
	}
	if bytes.Contains(claudeViewScript, []byte("rtk")) {
		t.Fatal("the view script has the old name")
	}
}
