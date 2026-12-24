package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// A junction is not a symbolic link to Go, and anyone can make one without
// administrator rights, so it is the usual way to move ~/.claude on Windows.
func TestClaudeSetupInJunctionProfile(t *testing.T) {
	base := t.TempDir()
	real, home := filepath.Join(base, "dotfiles"), filepath.Join(base, ".claude")
	if err := os.Mkdir(real, 0700); err != nil {
		t.Fatal(err)
	}
	junction := func(link, target string) {
		t.Helper()
		if out, err := exec.Command("cmd", "/c", "mklink", "/J", link, target).CombinedOutput(); err != nil {
			t.Fatalf("mklink: %v: %s", err, out)
		}
		if info, err := os.Lstat(link); err != nil || info.Mode()&os.ModeSymlink != 0 || info.IsDir() {
			t.Fatalf("not a junction as Go reports it: %v %v", info, err)
		}
	}
	junction(home, real)
	t.Setenv("CLAUDE_CONFIG_DIR", home)
	program := filepath.Join(real, ourFolder, programName())
	for range 2 { // install, then upgrade
		if _, err := claudeSetupIn(home, true); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := os.Stat(program); err != nil {
		t.Fatal(err)
	}
	settings, err := os.ReadFile(filepath.Join(real, "settings.json"))
	if err != nil {
		t.Fatal(err)
	}
	if text := string(settings); !strings.Contains(text, ".claude/"+ourFolder) || strings.Contains(text, "dotfiles") {
		t.Fatalf("hooks and rules must keep the user's own path: %s", text)
	}
	// Outputs kept below the profile use the same check on every command.
	if err := validateNativeStatePath(filepath.Join(home, ourFolder, "."+ourState)); err != nil {
		t.Fatal(err)
	}
	// Both names of the profile must share one lock.
	throughLink, err := physicalPath(home)
	if err != nil {
		t.Fatal(err)
	}
	direct, err := physicalPath(real)
	if err != nil || !strings.EqualFold(throughLink, direct) {
		t.Fatalf("%q and %q: %v", throughLink, direct, err)
	}
	var doctor strings.Builder
	runDoctor(nil, &doctor, &doctor)
	if !strings.Contains(doctor.String(), "claude: Lodecut marker and native executable match") {
		t.Fatal(doctor.String())
	}
	if _, err := claudeSetupIn(home, false); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(program); !os.IsNotExist(err) {
		t.Fatalf("the program is still there: %v", err)
	}
	// A junction below the profile is still refused.
	junction(filepath.Join(real, ourFolder), base)
	if _, err := claudeSetupIn(home, true); err == nil {
		t.Fatal("a junction as the program folder was accepted")
	}
}

func TestFinalPathShares(t *testing.T) {
	for in, want := range map[string]string{
		`\\?\C:\Users\me`:             `C:\Users\me`,
		`\\?\UNC\server\share\claude`: `\\server\share\claude`,
	} {
		if got := plainFinalPath(in); got != want {
			t.Fatalf("%q: %q", in, got)
		}
	}
	if nativeFilesystem(plainFinalPath(`\\?\UNC\server\share\claude`)) == nil {
		t.Fatal("a network folder was accepted")
	}
}
