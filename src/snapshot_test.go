package main

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

func snapshotFixture(stream string) []byte {
	var b strings.Builder
	for i := 0; i < 140; i++ {
		fmt.Fprintf(&b, "%s package-%04d status=ready elapsed=%dms\r\n", stream, i, 100+i)
	}
	return []byte(b.String())
}

func snapshotTestEnv(t *testing.T) {
	t.Helper()
	t.Setenv("CODEX_RTK_STATE_DIR", t.TempDir())
	t.Setenv("CODEX_RTK_RECALL_DISABLE", "")
	t.Setenv("CODEX_RTK_DISABLE", "")
	t.Setenv("RTK_RECALL", "")
	t.Setenv("RTK_TEE", "")
	t.Setenv("CODEX_RTK_RECALL_MAX_ENTRIES", "200")
	t.Setenv("CODEX_RTK_RECALL_MAX_MB", "256")
	t.Setenv("CODEX_RTK_RECALL_MAX_DAYS", "30")
}

func snapshotMustChanged(t *testing.T, view, original []byte) {
	t.Helper()
	body := view
	if bytes.Contains(view, []byte("retained; stderr;")) {
		footer := snapshotStderrFooter(snapshotID(original))
		if !bytes.HasSuffix(view, footer) {
			t.Fatal("stderr's exact snapshot handle is missing from the tail")
		}
		body = bytes.TrimSuffix(view, footer)
	}
	if !bytes.HasSuffix(body, original) || !bytes.Contains(view, []byte("RTK snapshot retained")) ||
		bytes.Contains(view, []byte("RTK snapshot UNCHANGED")) {
		t.Fatalf("expected retained complete original, got %.220s", view)
	}
}

func snapshotMustUnchanged(t *testing.T, view, original []byte) {
	t.Helper()
	if !bytes.Contains(view, []byte("RTK snapshot UNCHANGED")) ||
		!bytes.Contains(view, []byte(snapshotID(original))) ||
		len(view) >= len(original) {
		t.Fatalf("expected bounded exact reference, got %.220s", view)
	}
}

func TestSnapshotExactReferences(t *testing.T) {
	snapshotTestEnv(t)
	key := strings.Repeat("a", 64)
	stdout, stderr := snapshotFixture("stdout"), snapshotFixture("stderr")
	out, errs := snapshotPresent(key, stdout, stderr, 0)
	snapshotMustChanged(t, out, stdout)
	snapshotMustChanged(t, errs, stderr)

	out, errs = snapshotPresent(key, stdout, stderr, 0)
	snapshotMustUnchanged(t, out, stdout)
	snapshotMustUnchanged(t, errs, stderr)
	for _, original := range [][]byte{stdout, stderr} {
		got, err := runRecall([]string{"recall", snapshotID(original), "--full"})
		if err != nil || !bytes.Equal(got, original) {
			t.Fatalf("full recall: %v", err)
		}
		got, err = runRecall([]string{"recall", snapshotID(original), "--find", "package-0070"})
		if err != nil || !bytes.Contains(got, []byte("package-0070 status=ready elapsed=170ms")) {
			t.Fatalf("literal recall: %.200s %v", got, err)
		}
	}

	// Identical output with a different producer status is a new result.
	out, errs = snapshotPresent(key, stdout, stderr, 1)
	snapshotMustChanged(t, out, stdout)
	snapshotMustChanged(t, errs, stderr)
	out, errs = snapshotPresent(key, stdout, stderr, 1)
	snapshotMustUnchanged(t, out, stdout)
	snapshotMustUnchanged(t, errs, stderr)
	if !bytes.Contains(out, []byte("exit 1")) || !bytes.Contains(errs, []byte("exit 1")) {
		t.Fatal("failed producer status missing from unchanged receipt")
	}

	changed := append(bytes.Clone(stderr), []byte("different diagnostic\r\n")...)
	out, errs = snapshotPresent(key, stdout, changed, 1)
	snapshotMustChanged(t, out, stdout)
	snapshotMustChanged(t, errs, changed)

	// The small companion stream is never replaced by a costlier marker.
	small := []byte("short diagnostic\r\n")
	out, errs = snapshotPresent(key, stdout, small, 1)
	snapshotMustChanged(t, out, stdout)
	if !bytes.Equal(errs, small) {
		t.Fatalf("companion stderr changed: %q", errs)
	}
	out, errs = snapshotPresent(key, stdout, small, 1)
	snapshotMustUnchanged(t, out, stdout)
	if !bytes.Equal(errs, small) {
		t.Fatalf("companion stderr changed: %q", errs)
	}
}

func TestSnapshotMissingCorruptAndIntermediate(t *testing.T) {
	snapshotTestEnv(t)
	key := strings.Repeat("b", 64)
	original := snapshotFixture("stdout")
	out, _ := snapshotPresent(key, original, nil, 0)
	snapshotMustChanged(t, out, original)
	dir := filepath.Join(recallDir(), "entries")
	entry := filepath.Join(dir, snapshotID(original)+".gz")

	// A missing retained entry must not be declared unchanged merely because
	// the digest is the same. The newly executed observation repairs it.
	if err := os.Remove(entry); err != nil {
		t.Fatal(err)
	}
	out, _ = snapshotPresent(key, original, nil, 0)
	snapshotMustChanged(t, out, original)
	if err := os.WriteFile(entry, []byte("corrupt"), 0600); err != nil {
		t.Fatal(err)
	}
	out, _ = snapshotPresent(key, original, nil, 0)
	snapshotMustChanged(t, out, original)
	out, _ = snapshotPresent(key, original, nil, 0)
	snapshotMustUnchanged(t, out, original)
	if err := os.WriteFile(filepath.Join(dir, snapshotIndexName), []byte("bad metadata"), 0600); err != nil {
		t.Fatal(err)
	}
	out, _ = snapshotPresent(key, original, nil, 0)
	snapshotMustChanged(t, out, original)

	// An ineligible intermediate observation invalidates the previous
	// comparison even if the older content remains recoverable.
	tiny := []byte("short")
	out, _ = snapshotPresent(key, tiny, nil, 0)
	if !bytes.Equal(out, tiny) {
		t.Fatalf("small observation changed: %q", out)
	}
	out, _ = snapshotPresent(key, original, nil, 0)
	snapshotMustChanged(t, out, original)
}

func TestSnapshotScopeAndConcurrentObservations(t *testing.T) {
	snapshotTestEnv(t)
	for _, invalid := range []string{"", "space scope", "x\n", strings.Repeat("z", 129), "a/b"} {
		if validSnapshotSession(invalid) {
			t.Fatalf("accepted invalid scope %q", invalid)
		}
	}
	cwd := t.TempDir()
	command := exec.Command("example", "test")
	command.Dir = cwd
	alpha, err := snapshotKey("scope-a", command)
	if err != nil {
		t.Fatal(err)
	}
	beta, err := snapshotKey("scope-b", command)
	if err != nil || alpha == beta {
		t.Fatal("session keys overlap", err)
	}
	other := exec.Command("example", "build")
	other.Dir = cwd
	gamma, err := snapshotKey("scope-a", other)
	if err != nil || alpha == gamma {
		t.Fatal("argument keys overlap", err)
	}
	other.Dir = t.TempDir()
	delta, err := snapshotKey("scope-a", other)
	if err != nil || gamma == delta {
		t.Fatal("directory keys overlap", err)
	}

	original := snapshotFixture("stdout")
	out, _ := snapshotPresent(alpha, original, nil, 0)
	snapshotMustChanged(t, out, original)
	out, _ = snapshotPresent(beta, original, nil, 0)
	snapshotMustChanged(t, out, original)
	// Process-level state is serialized by the profile recall lock. Repeated
	// observations in either isolated session must not overwrite the other.
	var wg sync.WaitGroup
	for _, key := range []string{alpha, beta, alpha, beta} {
		wg.Add(1)
		go func(key string) {
			defer wg.Done()
			view, _ := snapshotPresent(key, original, nil, 0)
			if !bytes.Contains(view, []byte("RTK snapshot UNCHANGED")) {
				t.Errorf("concurrent observation lost exact scope: %.100s", view)
			}
		}(key)
	}
	wg.Wait()
}

func TestSnapshotFailOpen(t *testing.T) {
	original := snapshotFixture("stdout")
	for _, tc := range []struct {
		name     string
		body     []byte
		disabled bool
	}{
		{"small", []byte("short"), false},
		{"secret", append(bytes.Clone(original), []byte("\npassword=synthetic-secret\n")...), false},
		{"invalid-utf8", append(bytes.Clone(original), 0xff), false},
		{"binary", append(bytes.Clone(original), 0), false},
		{"ansi", append(bytes.Clone(original), []byte("\x1b[31m")...), false},
		{"existing-evidence-marker", append(bytes.Clone(original), []byte("\n@RTK-UNITTEST-1 existing presentation\n")...), false},
		{"disabled", original, true},
		{"oversize", bytes.Repeat([]byte("data"), filterLimit/4+1), false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			snapshotTestEnv(t)
			if tc.disabled {
				t.Setenv("CODEX_RTK_RECALL_DISABLE", "1")
			}
			out, errs := snapshotPresent(strings.Repeat("c", 64), tc.body, nil, 1)
			if !bytes.Equal(out, tc.body) || len(errs) != 0 {
				t.Fatal("ineligible stream changed")
			}
			if _, err := os.Stat(filepath.Join(recallDir(), "entries")); !os.IsNotExist(err) {
				t.Fatal("ineligible first result created recall state")
			}
		})
	}

	t.Run("insufficient-retention", func(t *testing.T) {
		snapshotTestEnv(t)
		t.Setenv("CODEX_RTK_RECALL_MAX_ENTRIES", "1")
		errBody := snapshotFixture("stderr")
		out, errs := snapshotPresent(strings.Repeat("d", 64), original, errBody, 1)
		if !bytes.Equal(out, original) || !bytes.Equal(errs, errBody) {
			t.Fatal("unrecoverable split streams were transformed")
		}
		if _, err := os.Stat(filepath.Join(recallDir(), "entries", snapshotIndexName)); !os.IsNotExist(err) {
			t.Fatal("partial retention created a snapshot reference")
		}
	})

	t.Run("store-unavailable", func(t *testing.T) {
		snapshotTestEnv(t)
		if err := os.WriteFile(recallDir(), []byte("not a directory"), 0600); err != nil {
			t.Fatal(err)
		}
		out, errs := snapshotPresent(strings.Repeat("e", 64), original, nil, 0)
		if !bytes.Equal(out, original) || len(errs) != 0 {
			t.Fatal("unavailable store was transformed")
		}
	})
}

func TestSnapshotCombinedCaptureOverflow(t *testing.T) {
	var stdout, stderr bytes.Buffer
	budget := &snapshotBudget{limit: 32}
	out := &snapshotCapture{target: &stdout, budget: budget}
	errs := &snapshotCapture{target: &stderr, budget: budget}
	a, b := bytes.Repeat([]byte("a"), 20), bytes.Repeat([]byte("b"), 20)
	if _, err := out.Write(a); err != nil {
		t.Fatal(err)
	}
	if _, err := errs.Write(b); err != nil {
		t.Fatal(err)
	}
	if _, err := out.Write([]byte("end")); err != nil {
		t.Fatal(err)
	}
	if err := out.flush(); err != nil {
		t.Fatal(err)
	}
	if err := errs.flush(); err != nil {
		t.Fatal(err)
	}
	if !budget.overflow.Load() || !bytes.Equal(stdout.Bytes(), append(a, []byte("end")...)) ||
		!bytes.Equal(stderr.Bytes(), b) {
		t.Fatal("overflow lost or duplicated buffered bytes")
	}
}

func TestSnapshotIndexBound(t *testing.T) {
	snapshotTestEnv(t)
	t.Setenv("CODEX_RTK_RECALL_MAX_ENTRIES", "10000")
	index := make(snapshotIndex)
	now := time.Now()
	for i := 0; i < snapshotIndexMax+20; i++ {
		key := fmt.Sprintf("%064x", i)
		index[key] = snapshotEntry{Time: now.Add(time.Duration(i-snapshotIndexMax-20) * time.Second).UnixNano()}
	}
	index["old"] = snapshotEntry{Time: now.Add(-snapshotAge - time.Hour).UnixNano()}
	index["future"] = snapshotEntry{Time: now.Add(time.Hour).UnixNano()}
	index["keep"] = snapshotEntry{Time: now.UnixNano()}
	snapshotTrim(index, now, "keep")
	if len(index) != snapshotIndexMax {
		t.Fatalf("snapshot index count %d", len(index))
	}
	for _, key := range []string{"old", "future"} {
		if _, exists := index[key]; exists {
			t.Fatalf("expired entry %q retained", key)
		}
	}
	if _, exists := index["keep"]; !exists {
		t.Fatal("current index entry removed")
	}
}

func TestSnapshotNativeChild(t *testing.T) {
	if os.Getenv("RTK_SNAPSHOT_TEST_CHILD") != "1" {
		return
	}
	marker, err := os.OpenFile(os.Getenv("RTK_SNAPSHOT_TEST_MARKER"), os.O_WRONLY|os.O_APPEND|os.O_CREATE, 0600)
	if err != nil {
		os.Exit(71)
	}
	_, err = marker.WriteString("ran\n")
	marker.Close()
	if err != nil {
		os.Exit(72)
	}
	body := snapshotFixture("stdout")
	if os.Getenv("RTK_SNAPSHOT_TEST_OVERFLOW") == "1" {
		body = bytes.Repeat([]byte("large\r\n"), filterLimit/7+1)
	}
	_, _ = os.Stdout.Write(body)
	_, _ = os.Stderr.WriteString(os.Getenv("RTK_SNAPSHOT_TEST_STDERR"))
	code, _ := strconv.Atoi(os.Getenv("RTK_SNAPSHOT_TEST_STATUS"))
	os.Exit(code)
}

func TestSnapshotNativeExecution(t *testing.T) {
	snapshotTestEnv(t)
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	marker := filepath.Join(t.TempDir(), "runs")
	body := snapshotFixture("stdout")
	for i, test := range []struct {
		status    int
		stderr    string
		unchanged bool
	}{
		{0, "separate diagnostic\r\n", false},
		{0, "separate diagnostic\r\n", true},
		{0, "changed diagnostic\r\n", false},
		{7, "changed diagnostic\r\n", false},
		{7, "changed diagnostic\r\n", true},
	} {
		cmd := exec.Command(exe, "-test.run=^TestSnapshotNativeChild$")
		cmd.Env = overrideEnv(os.Environ(), map[string]string{
			"RTK_SNAPSHOT_TEST_CHILD":  "1",
			"RTK_SNAPSHOT_TEST_MARKER": marker,
			"RTK_SNAPSHOT_TEST_STDERR": test.stderr,
			"RTK_SNAPSHOT_TEST_STATUS": strconv.Itoa(test.status),
		})
		var stdout, stderr bytes.Buffer
		code := runSnapshotCommand("isolated-native-test", cmd, &stdout, &stderr)
		if code != test.status || stderr.String() != test.stderr {
			t.Fatalf("run %d: status %d, stderr %q", i, code, stderr.String())
		}
		if test.unchanged {
			snapshotMustUnchanged(t, stdout.Bytes(), body)
		} else {
			snapshotMustChanged(t, stdout.Bytes(), body)
		}
		runs, err := os.ReadFile(marker)
		if err != nil || bytes.Count(runs, []byte("ran\n")) != i+1 {
			t.Fatalf("run %d: produced %q, %v", i, runs, err)
		}
	}
	// Native overflow executes once and returns all raw output and exact exit.
	cmd := exec.Command(exe, "-test.run=^TestSnapshotNativeChild$")
	cmd.Env = overrideEnv(os.Environ(), map[string]string{
		"RTK_SNAPSHOT_TEST_CHILD":    "1",
		"RTK_SNAPSHOT_TEST_MARKER":   marker,
		"RTK_SNAPSHOT_TEST_STDERR":   "overflow diagnostic\r\n",
		"RTK_SNAPSHOT_TEST_STATUS":   "9",
		"RTK_SNAPSHOT_TEST_OVERFLOW": "1",
	})
	var stdout, stderr bytes.Buffer
	code := runSnapshotCommand("isolated-native-test", cmd, &stdout, &stderr)
	expected := bytes.Repeat([]byte("large\r\n"), filterLimit/7+1)
	if code != 9 || stderr.String() != "overflow diagnostic\r\n" || !bytes.Equal(stdout.Bytes(), expected) {
		t.Fatal("native overflow changed producer output or status")
	}
	runs, err := os.ReadFile(marker)
	if err != nil || bytes.Count(runs, []byte("ran\n")) != 6 {
		t.Fatalf("native overflow producer count %q, %v", runs, err)
	}
}
