package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

func isolatedRecall(t *testing.T) string {
	t.Helper()
	base := t.TempDir()
	t.Setenv("CODEX_RTK_STATE_DIR", base)
	t.Setenv("RTK_RECALL", "1")
	t.Setenv("RTK_TEE", "1")
	t.Setenv("CODEX_RTK_RECALL_DISABLE", "")
	t.Setenv("CODEX_RTK_RECALL_MAX_ENTRIES", "200")
	t.Setenv("CODEX_RTK_RECALL_MAX_MB", "256")
	t.Setenv("CODEX_RTK_RECALL_MAX_DAYS", "30")
	return base
}

func storeForTest(label string) (hash string, raw []byte, err error) {
	raw = []byte(strings.Repeat("redundant diagnostic line for "+label+"\n", 250))
	body, _ := json.Marshal(map[string]any{
		"hook_event_name": "PostToolUse",
		"tool_name":       "Bash",
		"tool_input":      map[string]string{"command": "codex-terminal"},
		"tool_response":   map[string]any{"stdout": string(raw), "stderr": "", "interrupted": false},
	})
	reply, err := engine([]string{"hook", "claude"}, body)
	if err != nil {
		return "", raw, err
	}
	var parsed struct {
		Hook struct {
			Updated struct {
				Stdout string `json:"stdout"`
			} `json:"updatedToolOutput"`
		} `json:"hookSpecificOutput"`
	}
	if err := json.Unmarshal(reply, &parsed); err != nil {
		return "", raw, err
	}
	match := recallHint.FindStringSubmatch(parsed.Hook.Updated.Stdout)
	if len(match) != 2 {
		return "", raw, fmt.Errorf("expected RTK recovery hash")
	}
	return match[1], raw, nil
}

func TestRecallIsolationAndRecovery(t *testing.T) {
	base := isolatedRecall(t)
	t.Setenv("RTK_RECALL_DB", filepath.Join(base, "must-not-touch.db"))
	t.Setenv("RTK_DB_PATH", filepath.Join(base, "must-not-track.db"))
	t.Setenv("RTK_TEE_DIR", filepath.Join(base, "must-not-tee"))
	hash, raw, err := storeForTest("one")
	if err != nil {
		t.Fatal(err)
	}
	out, err := engine([]string{"recall", hash[:10], "--full"}, nil)
	if err != nil || !bytes.Equal(raw, out) {
		t.Fatalf("recall not exact: %v", err)
	}
	list, err := engine([]string{"recall", "--list"}, nil)
	if err != nil || !bytes.Contains(list, []byte(hash)) {
		t.Fatalf("list missing hash: %v", err)
	}
	lines, err := engine([]string{"recall", hash, "--lines", "2"}, nil)
	if err != nil || bytes.Count(bytes.TrimRight(lines, "\r\n"), []byte("\n")) != 1 {
		t.Fatalf("native --lines did not work: %v (%d output bytes)", err, len(lines))
	}
	for _, name := range []string{"must-not-touch.db", "must-not-track.db", "must-not-tee"} {
		if _, err := os.Stat(filepath.Join(base, name)); !os.IsNotExist(err) {
			t.Fatalf("inherited location touched: %s", name)
		}
	}
	t.Setenv("CODEX_RTK_STATE_DIR", t.TempDir())
	if _, err := engine([]string{"recall", hash, "--full"}, nil); err == nil {
		t.Fatal("entry visible across profiles")
	}
}

func TestRecallRetentionProtectsFreshAndEvictsOld(t *testing.T) {
	isolatedRecall(t)
	t.Setenv("CODEX_RTK_RECALL_MAX_ENTRIES", "1")
	first, raw, err := storeForTest("first")
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := storeForTest("second"); err == nil {
		t.Fatal("accepted new entry past cap")
	}
	out, err := engine([]string{"recall", first, "--full"}, nil)
	if err != nil || !bytes.Equal(raw, out) {
		t.Fatalf("fresh entry pruned: %v", err)
	}
	dir, err := entriesDir()
	if err != nil {
		t.Fatal(err)
	}
	old := time.Now().Add(-time.Hour)
	if err := os.Chtimes(filepath.Join(dir, first+".db"), old, old); err != nil {
		t.Fatal(err)
	}
	second, _, err := storeForTest("third")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := engine([]string{"recall", first, "--full"}, nil); err == nil {
		t.Fatal("old entry retained above cap")
	}
	if _, err := engine([]string{"recall", second, "--full"}, nil); err != nil {
		t.Fatal(err)
	}
	t.Setenv("CODEX_RTK_RECALL_MAX_DAYS", "1")
	old = time.Now().Add(-48 * time.Hour)
	if err := os.Chtimes(filepath.Join(dir, second+".db"), old, old); err != nil {
		t.Fatal(err)
	}
	if err := pruneNow(); err != nil {
		t.Fatal(err)
	}
	if _, err := engine([]string{"recall", second, "--full"}, nil); err == nil {
		t.Fatal("expired entry retained")
	}
}

func TestRecallConcurrentAndCleanup(t *testing.T) {
	isolatedRecall(t)
	const workers = 3
	var group sync.WaitGroup
	errs := make(chan error, workers)
	for i := 0; i < workers; i++ {
		group.Add(1)
		go func(i int) {
			defer group.Done()
			hash, raw, err := storeForTest(fmt.Sprintf("worker-%d", i))
			if err == nil {
				out, readErr := engine([]string{"recall", hash, "--full"}, nil)
				if readErr != nil || !bytes.Equal(raw, out) {
					err = fmt.Errorf("concurrent recall mismatch: %v", readErr)
				}
			}
			errs <- err
		}(i)
	}
	group.Wait()
	for i := 0; i < workers; i++ {
		if err := <-errs; err != nil {
			t.Fatal(err)
		}
	}
	dir, err := entriesDir()
	if err != nil {
		t.Fatal(err)
	}
	entries, err := listEntries(dir)
	if err != nil || len(entries) != workers {
		t.Fatalf("expected %d entries: %v", workers, err)
	}
	for _, name := range []string{"pending-1234", "pending-user-data", "pending-5678"} {
		if err := os.Mkdir(filepath.Join(dir, name), 0700); err != nil {
			t.Fatal(err)
		}
	}
	old := time.Now().Add(-48 * time.Hour)
	for _, name := range []string{"pending-1234", "pending-user-data"} {
		if err := os.Chtimes(filepath.Join(dir, name), old, old); err != nil {
			t.Fatal(err)
		}
	}
	if err := pruneNow(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "pending-1234")); !os.IsNotExist(err) {
		t.Fatal("stale pending attempt survived")
	}
	for _, name := range []string{"pending-user-data", "pending-5678"} {
		if _, err := os.Stat(filepath.Join(dir, name)); err != nil {
			t.Fatal(err)
		}
	}
}

func TestRecallByteBudget(t *testing.T) {
	isolatedRecall(t)
	t.Setenv("CODEX_RTK_RECALL_MAX_MB", "1")
	dir, err := entriesDir()
	if err != nil {
		t.Fatal(err)
	}
	// The byte cap uses the real SQLite file sizes, so synthetic files let us
	// exercise the policy without an expensive multi-megabyte RTK invocation.
	old := time.Now().Add(-time.Hour)
	for _, name := range []string{"1111111111111111.db", "2222222222222222.db"} {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, make([]byte, 700*1024), 0600); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(path, old, old); err != nil {
			t.Fatal(err)
		}
	}
	if err := pruneNow(); err != nil {
		t.Fatal(err)
	}
	entries, err := listEntries(dir)
	if err != nil || len(entries) != 1 || entries[0].size != 700*1024 {
		t.Fatalf("byte cap failed: %v", err)
	}
	if err := makeRoom(dir, "", 2*1024*1024, 1); err == nil {
		t.Fatal("oversized reservation accepted")
	}
}

func TestRecallUnownedAndDisabled(t *testing.T) {
	base := isolatedRecall(t)
	foreign := filepath.Join(base, "rtk-output-state", "entries")
	if err := os.MkdirAll(foreign, 0700); err != nil {
		t.Fatal(err)
	}
	sentinel := filepath.Join(foreign, "0000000000000000.db")
	if err := os.WriteFile(sentinel, []byte("foreign"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := pruneNow(); err == nil {
		t.Fatal("adopted foreign directory")
	}
	got, err := os.ReadFile(sentinel)
	if err != nil || string(got) != "foreign" {
		t.Fatal("foreign file changed")
	}
	t.Setenv("CODEX_RTK_STATE_DIR", t.TempDir())
	t.Setenv("CODEX_RTK_RECALL_DISABLE", "1")
	if _, _, err := storeForTest("disabled"); err == nil {
		t.Fatal("stored with recall disabled")
	}
	if _, err := os.Stat(recallDir()); !os.IsNotExist(err) {
		t.Fatal("disabled recall created storage")
	}
}
