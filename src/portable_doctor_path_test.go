package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestDoctorDetectsInheritedCLIPathDrift(t *testing.T) {
	home := t.TempDir()
	t.Chdir(home)
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("CODEX_HOME", filepath.Join(home, ".codex"))
	t.Setenv("CLAUDE_CONFIG_DIR", filepath.Join(home, ".claude"))
	t.Setenv("PATH", filepath.Join(home, "bin"))
	managed := []byte("verified managed payload")
	digest := fmt.Sprintf("%x", sha256.Sum256(managed))
	dir := filepath.Join(home, ".claude", "lodecut-output")
	bin := filepath.Join(home, "bin")
	for _, p := range []string{dir, bin} {
		if err := os.MkdirAll(p, 0700); err != nil {
			t.Fatal(err)
		}
	}
	receipt, _ := json.Marshal(map[string]any{"version": 1, "sha256": digest})
	if err := os.WriteFile(filepath.Join(dir, ".lodecut-install.json"), receipt, 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, programName()), managed, 0700); err != nil {
		t.Fatal(err)
	}
	alias := filepath.Join(bin, programName())
	if runtime.GOOS == "windows" {
		t.Setenv("PATHEXT", ".EXE")
	}
	if err := os.WriteFile(alias, []byte("stale CLI payload"), 0700); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if doctorCLIPath(&out) || !strings.Contains(out.String(), "differs from managed") {
		t.Fatal("stale executable not detected:", out.String())
	}
	out.Reset()
	if err := os.WriteFile(alias, managed, 0700); err != nil {
		t.Fatal(err)
	}
	if !doctorCLIPath(&out) || !strings.Contains(out.String(), "matches verified") {
		t.Fatal("matching executable refused:", out.String())
	}
}
