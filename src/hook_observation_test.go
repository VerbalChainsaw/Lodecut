package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

const observationTestSession = "B72A85EB-9C26-4636-9A21-4AA00C114BCD"

func setupHookObservation(t testing.TB) {
	t.Helper()
	t.Setenv("CODEX_RTK_STATE_DIR", t.TempDir())
	t.Setenv("CODEX_RTK_OBSERVE_DISABLE", "")
	t.Setenv("CODEX_RTK_DISABLE", "")
}

func observationFile() string {
	return filepath.Join(recallDir(), "hook-observations", time.Now().UTC().Format("2006-01-02")+".jsonl")
}

func readObservationLines(t *testing.T) ([]byte, []map[string]any) {
	t.Helper()
	data, err := os.ReadFile(observationFile())
	if err != nil {
		t.Fatal(err)
	}
	if len(data) == 0 || data[len(data)-1] != '\n' {
		t.Fatal("observations must be complete lines")
	}
	var rows []map[string]any
	for _, line := range strings.Split(strings.TrimSuffix(string(data), "\n"), "\n") {
		var row map[string]any
		if err := json.Unmarshal([]byte(line), &row); err != nil {
			t.Fatalf("malformed observation: %v", err)
		}
		if _, err := time.Parse(time.RFC3339Nano, row["at"].(string)); err != nil {
			t.Fatalf("malformed observation time: %v", err)
		}
		rows = append(rows, row)
	}
	return data, rows
}

func TestHookObservationDecisionAndCompletion(t *testing.T) {
	setupHookObservation(t)
	// No path is accessed by classification. Keep this ordinary-work
	// example independent of the test runner's possibly audit-scoped TEMP.
	cwd := `C:\projects\never-save-this-project`
	cmd := "python -B -m unittest -v never-save-this-argument"
	rewritten := "& 'private-adapter-path\\auto.ps1' -Structured Stderr -Command { " + cmd + " }"
	id := observeHook(observationTestSession, "never-save-this-turn", "never-save-this-use", cwd, cmd, rewritten)
	if !hookObservationID.MatchString(id) {
		t.Fatalf("unexpected receipt ID %q", id)
	}
	if duplicate := observeHook(observationTestSession, "different-turn", "never-save-this-use", cwd, cmd, rewritten); duplicate != id {
		t.Fatalf("retry receipt changed: %q != %q", duplicate, id)
	}
	observeCompletion(id, "Stderr", 0, 12, 8000, 12, 3000, true)
	raw, rows := readObservationLines(t)
	if len(rows) != 3 {
		t.Fatalf("got %d rows", len(rows))
	}
	for _, secret := range []string{"never-save-this-project", "never-save-this-argument", "never-save-this-turn", "never-save-this-use", "private-adapter-path"} {
		if strings.Contains(string(raw), secret) {
			t.Fatalf("observation leaked fixture marker %q", secret)
		}
	}
	decision := rows[0]
	if len(decision) != 9 || decision["id"] != id || decision["kind"] != "decision" ||
		decision["session"] != strings.ToLower(observationTestSession) || decision["scope"] != "day_to_day" ||
		decision["family"] != "build-test" || decision["mode"] != "Stderr" || decision["decision"] != "rewrite" || decision["reason"] != "rewritten" {
		t.Fatalf("unexpected decision metadata: %#v", decision)
	}
	complete := rows[2]
	if len(complete) != 10 || complete["kind"] != "completion" || complete["id"] != id || complete["mode"] != "Stderr" ||
		complete["raw_err_bytes"] != float64(8000) || complete["view_err_bytes"] != float64(3000) ||
		complete["status"] != float64(0) || complete["complete"] != true {
		t.Fatalf("unexpected completion metadata: %#v", complete)
	}
}

func TestHookObservationClassification(t *testing.T) {
	tests := []struct {
		command, rewritten, session, family, mode, reason string
	}{
		{"rg -n -H example .", "& 'adapter\\auto.ps1' -Structured Search -Command { rg -n -H example . }", observationTestSession, "search", "Search", "rewritten"},
		{"Get-Content file.txt", "", observationTestSession, "read", "raw", "unsupported"},
		{"git status", "& 'adapter\\rtk-codex.exe' git status; exit $LASTEXITCODE", observationTestSession, "git", "Git", "rewritten"},
		{"git status # rtk-repeat", "& 'adapter\\auto.ps1' -Structured Repeat -SnapshotSession 'abc' -Command { git status }", observationTestSession, "git", "Repeat", "rewritten"},
		{"go test ./...", "& 'adapter\\auto.ps1' -Structured Store -Command { go test ./... }", observationTestSession, "build-test", "Store", "rewritten"},
		{"npm test | Tee-Object -FilePath trace.txt", "& 'adapter\\auto.ps1' -Command { npm test | Tee-Object -FilePath trace.txt }", observationTestSession, "build-test", "Legacy", "rewritten"},
		{"npm test # raw", "", observationTestSession, "private", "raw", "raw_optout"},
		{"Get-Content credential-file", "", observationTestSession, "private", "raw", "other"},
		{"rg -n foo . | Select-Object -First 10", "", observationTestSession, "search", "raw", "compound"},
		{"git status # rtk-repeat", "", "", "git", "raw", "missing_scope"},
	}
	for _, tt := range tests {
		if got := hookObservationFamily(tt.command); got != tt.family {
			t.Errorf("%q family: got %q want %q", tt.command, got, tt.family)
		}
		if got := hookObservationMode(tt.rewritten); got != tt.mode {
			t.Errorf("%q mode: got %q want %q", tt.command, got, tt.mode)
		}
		if got := hookObservationReason(tt.command, tt.session, tt.rewritten); got != tt.reason {
			t.Errorf("%q reason: got %q want %q", tt.command, got, tt.reason)
		}
	}
	if got := hookObservationScope(strings.ToLower(observationTestSession), filepath.Join(t.TempDir(), "session-audit", "nested")); got != "rtk_audit" {
		t.Fatalf("nested audit scope: %q", got)
	}
	if got := hookObservationScope(knownAuditSession, t.TempDir()); got != "rtk_audit" {
		t.Fatalf("known audit scope: %q", got)
	}
}

func TestHookObservationInvalidIdentityAndDisable(t *testing.T) {
	setupHookObservation(t)
	cwd := t.TempDir()
	id1 := observeHook("invalid-secret-session", "", "safe-use", cwd, "Get-Item a", "")
	id2 := observeHook(observationTestSession, "", "invalid tool use", cwd, "Get-Item a", "")
	id3 := observeHook(observationTestSession, "", "invalid tool use", cwd, "Get-Item a", "")
	if !hookObservationID.MatchString(id1) || !hookObservationID.MatchString(id2) ||
		!hookObservationID.MatchString(id3) || id2 == id3 {
		t.Fatal("fallback IDs not independent opaque receipt identities")
	}
	observeCompletion("invalid-receipt", "Store", 0, 1, 0, 1, 0, true)
	observeCompletion(id2, "private-mode-string", 0, 1, 0, 1, 0, true)
	observeCompletion(id2, "Store", 0, -1, 0, 1, 0, true)
	observeCompletion(id2, "Store", 7, 0, 0, 0, 0, false)
	t.Setenv("CODEX_RTK_OBSERVE_DISABLE", "1")
	if got := observeHook(observationTestSession, "", "disabled", cwd, "git status", "abc"); got != "" {
		t.Fatal("disabled hook wrote telemetry")
	}
	observeCompletion(id2, "Store", 0, 1, 0, 1, 0, true)
	t.Setenv("CODEX_RTK_OBSERVE_DISABLE", "")
	t.Setenv("CODEX_RTK_DISABLE", "1")
	if got := observeHook(observationTestSession, "", "disabled2", cwd, "git status", "abc"); got != "" {
		t.Fatal("disabled adapter wrote telemetry")
	}
	observeCompletion(id2, "Store", 0, 1, 0, 1, 0, true)
	raw, rows := readObservationLines(t)
	if len(rows) != 4 || rows[0]["session"] != "" || rows[0]["scope"] != "unknown" ||
		rows[1]["scope"] != "unknown" || rows[3]["complete"] != false ||
		rows[3]["status"] != float64(7) || rows[3]["raw_out_bytes"] != float64(0) ||
		strings.Contains(string(raw), "invalid-secret-session") || strings.Contains(string(raw), "private-mode-string") {
		t.Fatalf("invalid identity or disabled guard failed: %#v", rows)
	}
}

func TestHookObservationBoundAndFailedState(t *testing.T) {
	setupHookObservation(t)
	path := observationFile()
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	// A full day drops observations without additional byte growth.
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		t.Fatal(err)
	}
	if err := f.Truncate(hookObservationMaxBytes - 10); err != nil {
		t.Fatal(err)
	}
	f.Close()
	if id := observeHook(observationTestSession, "", "capped", t.TempDir(), "git status", "abc"); id != "" {
		t.Fatal("daily cap accepted a new record")
	}
	info, err := os.Stat(path)
	if err != nil || info.Size() != hookObservationMaxBytes-10 {
		t.Fatalf("capped file changed: %v %v", info, err)
	}
	t.Setenv("CODEX_RTK_STATE_DIR", t.TempDir())
	if err := os.WriteFile(recallDir(), []byte("foreign state"), 0600); err != nil {
		t.Fatal(err)
	}
	if id := observeHook(observationTestSession, "", "blocked", t.TempDir(), "go test", "abc"); id != "" {
		t.Fatal("failed state accepted telemetry")
	}
	data, err := os.ReadFile(recallDir())
	if err != nil || string(data) != "foreign state" {
		t.Fatal("failed state was modified")
	}
}

func TestHookObservationConcurrentAppend(t *testing.T) {
	setupHookObservation(t)
	cwd := t.TempDir()
	var wg sync.WaitGroup
	ids := make(chan string, 40)
	for i := 0; i < 40; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			ids <- observeHook(observationTestSession, "", fmt.Sprintf("call-%d", i), cwd, "git status", "abc")
		}(i)
	}
	wg.Wait()
	close(ids)
	written := make(map[string]bool)
	for id := range ids {
		if id != "" {
			written[id] = true
		}
	}
	if len(written) == 0 {
		t.Fatal("no observation made progress")
	}
	_, rows := readObservationLines(t)
	if len(rows) != len(written) {
		t.Fatalf("record count %d does not match successful appends %d", len(rows), len(written))
	}
	for _, row := range rows {
		if !written[row["id"].(string)] {
			t.Fatal("unexpected receipt in concurrent output")
		}
	}
}

func BenchmarkHookObservation(b *testing.B) {
	setupHookObservation(b)
	cwd := b.TempDir()
	if id := observeHook(observationTestSession, "", "warmup", cwd, "git status", "abc"); id == "" {
		b.Fatal("warmup observation failed")
	}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if id := observeHook(observationTestSession, "", fmt.Sprintf("bench-%d", i), cwd, "git status", "abc"); id == "" {
			b.Fatal("observation dropped")
		}
	}
}
