package main

import (
	"bytes"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestUnifiedSetupConfigSafety(t *testing.T) {
	t.Setenv("GEMINI_CLI_HOME", "")
	t.Setenv("PI_CODING_AGENT_DIR", "")
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("CLAUDE_CONFIG_DIR", filepath.Join(home, ".claude"))
	t.Setenv("PATH", "")
	t.Setenv("COPILOT_HOME", "")
	t.Setenv("XDG_CONFIG_HOME", "")
	claude := filepath.Join(home, ".claude")
	gemini := filepath.Join(home, ".gemini")
	for _, dir := range []string{claude, gemini} {
		if err := os.MkdirAll(dir, 0700); err != nil {
			t.Fatal(err)
		}
	}
	cp, gp := filepath.Join(claude, "settings.json"), filepath.Join(gemini, "settings.json")
	cbefore := []byte(`{"permissions":{"allow":["Bash(echo hi)"],"ask":["Bash(rm *)"],"deny":["Bash(npm test *)"]},"theme":"mine"}`)
	gbefore := []byte(`{"theme":"mine","hooks":{},"permissions":{"allow":["mine"],"deny":["theirs"]}}`)
	put := func(path string, data []byte) {
		t.Helper()
		if err := os.WriteFile(path, data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	get := func(path string) []byte {
		t.Helper()
		b, e := os.ReadFile(path)
		if e != nil {
			t.Fatal(e)
		}
		return b
	}
	absent := func(path string) {
		t.Helper()
		if _, e := os.Stat(path); !os.IsNotExist(e) {
			t.Fatalf("%s exists or inaccessible: %v", path, e)
		}
	}
	call := func(code int, args ...string) {
		t.Helper()
		var out, errs bytes.Buffer
		if got := setupCommand(args, &out, &errs); got != code {
			t.Fatalf("%v got %d want %d: %s %s", args, got, code, &out, &errs)
		}
		t.Log(out.String(), errs.String())
	}
	put(cp, cbefore)
	put(gp, gbefore)
	call(0, "plan", "install", "claude", "gemini")
	absent(filepath.Join(claude, ourFolder))
	absent(filepath.Join(home, agentFolder))
	absent(filepath.Join(claude, ".lodecut-backups"))
	if !bytes.Equal(get(cp), cbefore) || !bytes.Equal(get(gp), gbefore) {
		t.Fatal("preview changed config")
	}
	// Invalid second host aborts the entire plan before first host writes.
	for _, bad := range [][]byte{[]byte("{"), []byte(`{"hooks":{},"hooks":[]}`)} {
		put(gp, bad)
		call(1, "install", "claude", "gemini")
		absent(filepath.Join(claude, ourFolder))
		absent(filepath.Join(home, agentFolder))
		if !bytes.Equal(get(cp), cbefore) || !bytes.Equal(get(gp), bad) {
			t.Fatal("failed preflight changed config")
		}
	}
	put(gp, gbefore)
	call(0, "install", "claude", "gemini")
	cafter, gafter := get(cp), get(gp)
	cbackup, gbackup := filepath.Join(claude, ".lodecut-backups", "settings.json"), filepath.Join(gemini, ".lodecut-backups", "settings.json")
	if !bytes.Equal(get(cbackup), cbefore) || !bytes.Equal(get(gbackup), gbefore) {
		t.Fatal("backup not exact preimage")
	}
	members := func(b []byte) []jsonMember {
		m, e := readMembers(b)
		if e != nil {
			t.Fatal(e)
		}
		return m
	}
	for i, pair := range [][2][]byte{{cbefore, cafter}, {gbefore, gafter}} {
		o, n := members(pair[0]), members(pair[1])
		compare := func(a, b []byte) bool {
			return bytes.Equal(bytes.Join(bytes.Fields(a), nil), bytes.Join(bytes.Fields(b), nil))
		}
		want := getMember(o, "permissions")
		if i == 0 {
			allowed := append([]string{"Bash(echo hi)"}, claudeRules(filepath.Join(claude, ourFolder))...)
			want = writeMembers(setMember(members(want), "allow", encodeRaw(allowed)))
		}
		if !compare(want, getMember(n, "permissions")) {
			t.Fatal("host permissions changed beyond Lodecut's own allowance")
		}
	}
	call(0, "install", "claude", "gemini")
	if !bytes.Equal(get(cp), cafter) || !bytes.Equal(get(gp), gafter) || !bytes.Equal(get(cbackup), cbefore) || !bytes.Equal(get(gbackup), gbefore) {
		t.Fatal("second install changed configuration or backups")
	}
	call(0, "remove", "claude", "gemini")
	if !bytes.Equal(get(cbackup), cafter) || !bytes.Equal(get(gbackup), gafter) {
		t.Fatal("uninstall backup not exact preimage")
	}
	absent(filepath.Join(claude, ourFolder, programName()))
	absent(filepath.Join(home, agentFolder, programName()))
	for _, p := range []string{cp, gp} {
		if bytes.Contains(get(p), []byte("agent-hook")) || bytes.Contains(get(p), []byte("claude-hook")) {
			t.Fatal("owned hook remained")
		}
	}
}

func TestNativeCodexSetupSafety(t *testing.T) {
	t.Setenv("GEMINI_CLI_HOME", "")
	t.Setenv("PI_CODING_AGENT_DIR", "")
	if runtime.GOOS == "windows" {
		t.Skip("Windows Codex uses the separately verified PowerShell installer")
	}
	profile := t.TempDir()
	path := filepath.Join(profile, "hooks.json")
	original := []byte(`{"hooks":{"Stop":[{"hooks":[{"type":"command","command":"other"}]}]},"permissions":{"allow":["x"],"deny":["y"]}}`)
	if err := os.WriteFile(path, original, 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("CODEX_HOME", profile)
	t.Setenv("HOME", profile)
	t.Setenv("PATH", "")
	var out, errs bytes.Buffer
	apply := func(args ...string) {
		t.Helper()
		out.Reset()
		errs.Reset()
		if code := setupCommand(args, &out, &errs); code != 0 {
			t.Fatalf("%v failed: %s", args, errs.String())
		}
	}
	get := func(path string) []byte {
		t.Helper()
		b, e := os.ReadFile(path)
		if e != nil {
			t.Fatal(e)
		}
		return b
	}
	apply("plan", "install", "codex")
	if _, err := os.Stat(filepath.Join(profile, "skills")); !os.IsNotExist(err) {
		t.Fatal("plan created runtime files")
	}
	if !bytes.Equal(get(path), original) {
		t.Fatal("plan changed config")
	}
	apply("install", "codex")
	installed := get(path)
	backup := filepath.Join(profile, ".lodecut-backups", "hooks.json")
	receipt := filepath.Join(profile, "skills", "lodecut-output", ".lodecut-linux-install.json")
	receiptBytes := get(receipt)
	if !bytes.Equal(get(backup), original) {
		t.Fatal("missing exact previous settings")
	}
	apply("install", "codex")
	if !bytes.Equal(get(path), installed) || !bytes.Equal(get(backup), original) || !bytes.Equal(get(receipt), receiptBytes) {
		t.Fatal("second run changed state")
	}
	apply("remove", "codex")
	if !bytes.Equal(get(backup), installed) {
		t.Fatal("missing uninstall backup")
	}
	left := get(path)
	if !bytes.Contains(left, []byte("other")) || !bytes.Contains(left, []byte("permissions")) || bytes.Contains(left, []byte("lodecut-output")) {
		t.Fatal("uninstall damaged unrelated settings or left hook")
	}
}
func TestCopilotOldConfigUpgrade(t *testing.T) {
	exe := filepath.Join(t.TempDir(), programName())
	a := agentTargets["copilot"]
	old := copilotConfig(exe, false)
	up, err := a.edit(old, "fixture", exe, true)
	if err != nil || !bytes.Contains(up, []byte("postToolUseFailure")) {
		t.Fatalf("1.4 config did not upgrade: %v", err)
	}
	if after, err := a.edit(up, "fixture", exe, true); err != nil || after != nil {
		t.Fatal("non-idempotent upgrade", err)
	}
	if _, err := a.edit(append(old, []byte("user edit")...), "fixture", exe, true); err == nil {
		t.Fatal("locally modified file accepted")
	}
}

func TestOpenCodeOldConfigUpgrade(t *testing.T) {
	exe := filepath.Join(t.TempDir(), programName())
	a := agentTargets["opencode"]
	got := a.text(exe)
	if !bytes.Contains(got, []byte("call: input.callID,")) {
		t.Fatal("new plugin missing call accounting")
	}
	// Reconstruct previously shipped template independently of ownership helper.
	old := bytes.ReplaceAll(bytes.ReplaceAll(got, []byte("\r\n"), []byte("\n")), []byte("      call: input.callID,\n"), nil)
	for _, variant := range [][]byte{old, bytes.ReplaceAll(old, []byte("\n"), []byte("\r\n"))} {
		up, err := a.edit(variant, "fixture", exe, true)
		if err != nil || !bytes.Equal(up, got) {
			t.Fatalf("old plugin did not upgrade: %v", err)
		}
		drop, err := a.edit(variant, "fixture", exe, false)
		if err != nil || drop == nil || len(drop) != 0 {
			t.Fatalf("old plugin did not uninstall: %v", err)
		}
		if _, err := a.edit(append(variant, []byte("// user edit")...), "fixture", exe, true); err == nil {
			t.Fatal("modified plugin accepted")
		}
	}
}
