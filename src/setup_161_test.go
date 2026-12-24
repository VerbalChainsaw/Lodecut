package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

// Without rules for Lodecut's own parts, Claude Code asks for, or denies, a
// test command that the user already allowed.
func TestClaudeSetupAddsItsOwnRules(t *testing.T) {
	home := t.TempDir()
	path := filepath.Join(home, "settings.json")
	before := `{"permissions":{"allow":["Bash(npm test)"],"deny":["Bash(rm *)"]}}`
	if err := os.WriteFile(path, []byte(before), 0600); err != nil {
		t.Fatal(err)
	}
	lists := func() (allow, deny []string) {
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		var settings claudeSettings
		if err := json.Unmarshal(raw, &settings); err != nil {
			t.Fatal(err)
		}
		return settings.Permissions.Allow, settings.Permissions.Deny
	}
	want := append([]string{"Bash(npm test)"}, claudeRules(filepath.Join(home, ourFolder))...)
	for range 2 { // a second installation adds nothing
		if _, err := claudeSetupIn(home, true); err != nil {
			t.Fatal(err)
		}
		if allow, deny := lists(); len(want) < 4 || !slices.Equal(allow, want) || !slices.Equal(deny, []string{"Bash(rm *)"}) {
			t.Fatalf("allow %q, deny %q", allow, deny)
		}
	}
	if _, err := claudeSetupIn(home, false); err != nil {
		t.Fatal(err)
	}
	if allow, _ := lists(); !slices.Equal(allow, want[:1]) {
		t.Fatalf("after the removal: %q", allow)
	}
}

func TestClaudeSetupInLinkedProfile(t *testing.T) {
	base := t.TempDir()
	real, home := filepath.Join(base, "dotfiles"), filepath.Join(base, ".claude")
	if err := os.Mkdir(real, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(real, home); err != nil {
		t.Skip("this system can't make a link: ", err)
	}
	program := filepath.Join(real, ourFolder, programName())
	if _, err := claudeSetupIn(home, true); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(program); err != nil {
		t.Fatal(err)
	}
	if _, err := claudeSetupIn(home, false); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(program); !os.IsNotExist(err) {
		t.Fatalf("the program is still there: %v", err)
	}
	// A link below the profile is still refused.
	if err := os.Symlink(base, filepath.Join(real, ourFolder)); err != nil {
		t.Fatal(err)
	}
	if _, err := claudeSetupIn(home, true); err == nil {
		t.Fatal("a linked program folder was accepted")
	}
}

func TestSetupAcceptsEmptySettings(t *testing.T) {
	home := t.TempDir()
	path := filepath.Join(home, "settings.json")
	for _, before := range []string{"", " \n", "\ufeff"} {
		if err := os.WriteFile(path, []byte(before), 0600); err != nil {
			t.Fatal(err)
		}
		if _, err := claudeSetupIn(home, true); err != nil {
			t.Fatalf("%q: %v", before, err)
		}
		if _, err := claudeSetupIn(home, false); err != nil {
			t.Fatal(err)
		}
	}
	gemini := agentTargets["gemini"]
	if after, err := gemini.edit([]byte{}, path, filepath.Join(home, programName()), true); err != nil || len(after) == 0 {
		t.Fatalf("gemini: %q %v", after, err)
	}
	if _, _, err := editClaudeSettings([]byte("{"), "x", nil, true); err == nil {
		t.Fatal("broken settings were accepted")
	}
}
