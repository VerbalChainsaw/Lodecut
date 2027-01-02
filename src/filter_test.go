package main

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"
)

const testHint = "[mock exact recovery hint]"

func TestFilterPublicationFailureReturnsOriginal(t *testing.T) {
	// Invalid state path cannot publish the exact original, so folding must
	// fail open even when it would reduce thousands of tokens.
	path := filepath.Join(t.TempDir(), "not-a-directory")
	if err := os.WriteFile(path, []byte("file"), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("LODECUT_STATE_DIR", path)
	raw := []byte(strings.Repeat("repeated build message\n", 400))
	if !bytes.Equal(compactLive(raw, 0), raw) {
		t.Fatal("folded without recoverable original")
	}
}
func TestFilterBypass(t *testing.T) {
	t.Setenv("LODECUT_STATE_DIR", t.TempDir())
	repeated := strings.Repeat("repeated line\n", 400)
	for name, raw := range map[string][]byte{
		"small":        []byte("ok"),
		"binary":       make([]byte, 4096),
		"invalid UTF8": bytes.Repeat([]byte{0xff}, 4096),
		"sensitive":    []byte("Authorization: Bearer hidden\n" + repeated),
		"private key":  []byte("-----BEGIN TEST PRIVATE KEY-----\n" + repeated),
		"JSON":         []byte("{\"value\":\"" + strings.Repeat("x", 4096) + "\"}"),
		"JSON lines":   []byte(strings.Repeat("{\"count\":1}\n", 400)),
		"oversize":     make([]byte, filterLimit+1),
	} {
		t.Run(name, func(t *testing.T) {

			if !bytes.Equal(compactLive(raw, 0), raw) {
				t.Fatal("bypassed content changed")
			}
		})
	}
}

// A channel writer lets the test observe the actual arrival of output while
// the producer is still open, without depending on sleeps or polling a buffer.
type previewWriter struct{ writes chan []byte }

func (w previewWriter) Write(p []byte) (int, error) {
	w.writes <- bytes.Clone(p)
	return len(p), nil
}

func nextWrite(t *testing.T, output chan []byte) []byte {
	t.Helper()
	select {
	case chunk := <-output:
		return chunk
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for early output")
		return nil
	}
}
func filterDone(t *testing.T, done chan error) {
	t.Helper()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("filter did not finish")
	}
}

func TestFilterLivePreviewAndExactFullRecall(t *testing.T) {
	prefix := "first build step\nsecond build step\n"
	original := []byte(prefix + strings.Repeat("repeat message\n", 250) + "ERROR unique failure\n")
	summary := prefix + "repeat message\n[x250]\nERROR unique failure"
	for _, mismatch := range []bool{false, true} {
		t.Run(map[bool]string{false: "matching", true: "transformed prefix"}[mismatch], func(t *testing.T) {
			r, w := io.Pipe()
			defer r.Close()
			defer w.Close()
			out := make(chan []byte, 8)
			done := make(chan error, 1)
			pruned := false
			reply := summary
			if mismatch {
				reply = strings.Replace(summary, "first build step", "changed first step", 1)
			}
			go func() {
				done <- filterCore(r, previewWriter{out}, func(buf []byte, _ int) []byte { return []byte(reply + "\n" + testHint + "\n") }, func() { pruned = true }, 10*time.Millisecond, 10*time.Millisecond)
			}()
			// Leave the input open and wait for the live prefix.
			if _, err := io.WriteString(w, prefix); err != nil {
				t.Fatal(err)
			}
			first := nextWrite(t, out)
			second := nextWrite(t, out)
			if string(first) != "first build step\n" || string(second) != "second build step\n" {
				t.Fatalf("unexpected previews: %q, %q", first, second)
			}
			if _, err := w.Write(original[len(prefix):]); err != nil {
				t.Fatal(err)
			}
			w.Close()
			filterDone(t, done)
			rest := nextWrite(t, out)
			all := append(append(first, second...), rest...)
			if mismatch {
				if !bytes.Equal(all, original) || pruned {
					t.Fatal("transformed preview should fall back to exact raw output")
				}
			} else if string(all) != summary+"\n"+testHint+"\n" || !pruned {
				t.Fatalf("combined output duplicated or lost bytes: %q", all)
			}
		})
	}
}

func TestFilterLateFirstLineAndOversize(t *testing.T) {
	r, w := io.Pipe()
	defer r.Close()
	defer w.Close()
	out := make(chan []byte, 512)
	done := make(chan error, 1)
	engineCalled := false
	run := func(buf []byte, _ int) []byte {
		engineCalled = true
		return buf
	}
	go func() {
		done <- filterCore(r, previewWriter{out}, run, func() {}, time.Millisecond, time.Hour)
	}()
	// Let the initial timer expire before any producer output is available.
	time.Sleep(50 * time.Millisecond)
	first := "late first line\n"
	if _, err := io.WriteString(w, first); err != nil {
		t.Fatal(err)
	}
	if string(nextWrite(t, out)) != first {
		t.Fatal("late preview missing")
	}
	data := bytes.Repeat([]byte("a"), filterLimit+1)
	if _, err := w.Write(data); err != nil {
		t.Fatal(err)
	}
	w.Close()
	filterDone(t, done)
	if engineCalled {
		t.Fatal("oversize should bypass the engine")
	}
	var recovered bytes.Buffer
	for len(out) > 0 {
		recovered.Write(<-out)
	}
	if !bytes.Equal(recovered.Bytes(), data) {
		t.Fatalf("oversize after preview returned %d of %d bytes", recovered.Len(), len(data))
	}
}

func TestFilterPreviewCRLFNormalization(t *testing.T) {
	tail, ok := previewSuffix([]byte("first\nsecond\nsummary\n"), []byte("first\r\nsecond\r\n"))
	if !ok || string(tail) != "summary\n" {
		t.Fatalf("CRLF preview lost or duplicated: %q", tail)
	}
	if _, ok := previewSuffix([]byte("first\nchanged\nsummary\n"), []byte("first\r\nsecond\r\n")); ok {
		t.Fatal("a changed prefix must bypass compression")
	}
}

func TestFilterRealEngine(t *testing.T) {
	t.Setenv("LODECUT_STATE_DIR", t.TempDir())
	raw := []byte(strings.Repeat("repeat identical build message\n", 250) + "ERROR unique failure\n")
	var result bytes.Buffer
	if err := filter(bytes.NewReader(raw), &result); err != nil {
		t.Fatal(err)
	}
	text := result.String()
	if len(text) >= len(raw) || !strings.Contains(text, "[x250]") || !strings.Contains(text, "ERROR unique failure") {
		t.Fatalf("real engine did not compress and preserve the diagnostic: %q", text[:min(len(text), 500)])
	}
	hash := nativeHintID(t, text)
	recovered, err := engine([]string{"recall", hash, "--full"}, nil)
	if err != nil || !bytes.Equal(raw, recovered) {
		t.Fatalf("native recall returned %d of %d bytes: %v", len(recovered), len(raw), err)
	}
}

func TestFilterRealEngineWithPreview(t *testing.T) {
	t.Setenv("LODECUT_STATE_DIR", t.TempDir())
	r, w := io.Pipe()
	defer r.Close()
	defer w.Close()
	out := make(chan []byte, 8)
	done := make(chan error, 1)
	go func() {
		done <- filterCore(r, previewWriter{out}, compactLive, pruneRecall, 10*time.Millisecond, time.Hour)
	}()
	prefix := "FIRST_PROGRESS\r\n"
	if _, err := io.WriteString(w, prefix); err != nil {
		t.Fatal(err)
	}
	first := nextWrite(t, out)
	if string(first) != prefix {
		t.Fatalf("unexpected early output %q", first)
	}
	rest := strings.Repeat("repeat identical build message\r\n", 250) + "ERROR unique failure\r\n"
	if _, err := io.WriteString(w, rest); err != nil {
		t.Fatal(err)
	}
	w.Close()
	filterDone(t, done)
	all := string(first) + string(nextWrite(t, out))
	if strings.Count(all, "FIRST_PROGRESS") != 1 || !strings.Contains(all, "[x250]") || !strings.Contains(all, "ERROR unique failure") {
		t.Fatalf("live native filter lost or duplicated progress: %q", all[:min(len(all), 500)])
	}
	hash := nativeHintID(t, all)
	recovered, err := engine([]string{"recall", hash, "--full"}, nil)
	if err != nil || string(recovered) != prefix+rest {
		t.Fatalf("native recall lost preview bytes: %d, %v", len(recovered), err)
	}
}

func nativeHintID(t *testing.T, text string) string {
	t.Helper()
	parts := regexp.MustCompile(`recall ([a-f0-9]{12,32}) --full\]`).FindStringSubmatch(text)
	if len(parts) != 2 || !strings.Contains(text, recoveryHint(parts[1])) {
		t.Fatalf("missing executable recovery hint: %q", text[:min(len(text), 200)])
	}
	return parts[1]
}

func TestAutomaticFailurePreservesDistinctDiagnostics(t *testing.T) {
	t.Setenv("LODECUT_STATE_DIR", t.TempDir())
	t.Setenv("LODECUT_UPSTREAM_FILTER", "1")
	head := "WARNING src/module.cc:12: narrowing conversion\r\n"
	tail := "\u6e2c\u8a66 FAIL: expected 12 got 24\r\n    at function(src/module.cc:341:17)\r\nselected count: 41\r\n"
	raw := []byte(head + strings.Repeat("RUN foo\r\nRUN bar\r\n", 220) + tail)
	var result bytes.Buffer
	if err := filterAutomatic(bytes.NewReader(raw), &result); err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(result.Bytes(), []byte(head)) || !bytes.Contains(result.Bytes(), []byte(tail)) ||
		!strings.Contains(result.String(), "[previous 2 lines x220 total]") {
		t.Fatalf("diagnostic or exact repeated block missing: %s", result.Bytes()[:min(result.Len(), 500)])
	}
	hash := nativeHintID(t, result.String())
	exact, err := engine([]string{"recall", hash, "--full"}, nil)
	if err != nil || !bytes.Equal(exact, raw) {
		t.Fatalf("recall not exact: %v", err)
	}
}

func TestStructuredAndNoProfitPassthrough(t *testing.T) {
	t.Setenv("LODECUT_STATE_DIR", t.TempDir())
	t.Setenv("LODECUT_UPSTREAM_FILTER", "1")
	prefix := "\n> test\n> node emit.cjs\n\n" + strings.Repeat("ordinary preamble line\n", 90)
	for name, text := range map[string]string{
		"XML":            prefix + "<testsuites>\n" + strings.Repeat("<testcase name=\"test\">ok</testcase>\n", 400) + "</testsuites>\n",
		"CSV":            prefix + "id,kind,result\n" + strings.Repeat("id-0001,test,ok\n", 400),
		"NDJSON":         prefix + strings.Repeat("{\"count\":1}\n", 400),
		"JSON":           prefix + "[\n" + strings.Repeat("{\"count\":1},\n", 400) + "{}\n]\n",
		"spoofed marker": strings.Repeat("test normal message\n", 220) + "[x99]\n",
		"marginal":       strings.Repeat("short line\n", 3) + strings.Repeat(" ", 1024),
		"low entropy":    strings.Repeat(strings.Repeat(" ", 100)+"\n", 3) + strings.Repeat(" ", 600),
	} {
		t.Run(name, func(t *testing.T) {
			var result bytes.Buffer
			if err := filter(bytes.NewReader([]byte(text)), &result); err != nil {
				t.Fatal(err)
			}
			if result.String() != text {
				t.Fatal("unsafe or unprofitable output changed")
			}
		})
	}
}

func TestSuccessFactoringKeepsAllNamesAndValues(t *testing.T) {
	t.Setenv("LODECUT_STATE_DIR", t.TempDir())
	var raw bytes.Buffer
	for i := 0; i < 96; i++ {
		fmt.Fprintf(&raw, "test queue_%03d ... ok\r\n", i)
	}
	raw.WriteString("test result: ok. 96 passed; 0 failed\r\n")
	result := compactLive(raw.Bytes(), 0)
	if !bytes.Contains(result, []byte("[96 passing, each as: test NAME ... ok]")) || !bytes.Contains(result, []byte("96 passed; 0 failed")) {
		t.Fatalf("missing success framing/final status: %q", result[:min(len(result), 120)])
	}
	for i := 0; i < 96; i++ {
		if !bytes.Contains(result, []byte(fmt.Sprintf("queue_%03d", i))) {
			t.Fatalf("lost success case %d", i)
		}
	}
	hash := nativeHintID(t, string(result))
	restored, err := engine([]string{"recall", hash, "--full"}, nil)
	if err != nil || !bytes.Equal(restored, raw.Bytes()) {
		t.Fatal("cargo rows not exactly recoverable")
	}
}

func TestRecallContextOverlapsAndBounds(t *testing.T) {
	t.Setenv("LODECUT_STATE_DIR", t.TempDir())
	raw := []byte("a\ncontext one\nWARNING alpha\ncontext two\nERROR beta\ncontext three\nend\nignored\n")
	id := nativeID(raw)
	if err := publishNative(raw, id); err != nil {
		t.Fatal(err)
	}
	get := func(args ...string) ([]byte, error) {
		return engine(append([]string{"recall", id}, args...), nil)
	}
	got, err := get("--grep", "WARNING|ERROR", "--context", "1")
	if err != nil || string(got) != "context one\nWARNING alpha\ncontext two\nERROR beta\ncontext three\n" {
		t.Fatalf("context mismatch: %q, %v", got, err)
	}
	got, err = get("--grep", "WARNING|ERROR", "--context", "1", "--lines", "1")
	if err != nil || string(got) != "context one\nWARNING alpha\ncontext two\n" {
		t.Fatalf("limited context mismatch: %q, %v", got, err)
	}
	if got, err = get("--grep", "^(ERROR beta|end)$"); err != nil || string(got) != "ERROR beta\nend\n" {
		t.Fatalf("$ must match at the end of a line: %q, %v", got, err)
	}
	for _, opts := range [][]string{{"--context", "2"}, {"--grep", ".", "--context", "21"}, {"--grep", ".", "--context", "-1"}} {
		if _, err := get(opts...); err == nil {
			t.Fatal("invalid context arguments accepted")
		}
	}
}

func TestUnprofitableLongSuccessGroupStillFoldsRepeats(t *testing.T) {
	var raw bytes.Buffer
	row := func(i int) string {
		return fmt.Sprintf("ok  \texample.org/project-with-long-path/subsystem/integration/large/module_%04d\t0.001s\n", i)
	}
	for i := 0; i < 5000; i++ {
		raw.WriteString(row(i))
		if i == 2500 {
			raw.WriteString(strings.Repeat(row(i), 9))
		}
	}
	result := foldLog(raw.Bytes())
	// The newest name stays a literal line after the range.
	if !bytes.Contains(result, []byte("module_2500\t0.001s\n[x10]")) || !bytes.Contains(result, []byte("module_{2501..4998}")) || !bytes.Contains(result, []byte("module_4999")) {
		t.Fatal("unprofitable factored group lost a later repetition or unique line")
	}
}

func TestNodeAssertionTrailerIsNotCSV(t *testing.T) {
	t.Setenv("LODECUT_STATE_DIR", t.TempDir())
	assertion := "AssertionError [ERR_ASSERTION]: expected 4 jobs, received 3\n  at startSubtestAfterBootstrap (node:internal/test_runner/harness:385:17) {\n    generatedMessage: false,\n    code: 'ERR_ASSERTION',\n    actual: 3,\n    expected: 4,\n    operator: 'strictEqual',\n    diff: 'simple'\n  }\n"
	raw := []byte(strings.Repeat("INFO worker initialized and queue available\n", 600) + assertion)
	result := compactLive(raw, 0)
	if !bytes.Contains(result, []byte(assertion)) || !bytes.Contains(result, []byte("[x600]")) || len(result) >= len(raw)/4 {
		t.Fatalf("assertion properties blocked profitable fold: %d => %d", len(raw), len(result))
	}
	hash := nativeHintID(t, string(result))
	restored, err := engine([]string{"recall", hash, "--full"}, nil)
	if err != nil || !bytes.Equal(restored, raw) {
		t.Fatal("node assertion stream did not restore exactly")
	}
	// Keep real CSV exact, including ambiguous property-shaped fields following
	// a CSV header, trailing empty cells, and internal empty cells.
	for _, data := range []string{
		"id,kind,result\n" + strings.Repeat("id-001,,\n", 250),
		"label,value\n" + strings.Repeat("actual: 3,\n", 250),
		strings.Repeat("id-001,\n", 250),
		strings.Repeat("actual: 3,\n", 250),
	} {
		csv := []byte(strings.Repeat("ordinary preamble line\n", 100) + data)
		if !bytes.Equal(compactLive(csv, 0), csv) {
			t.Fatal("genuine CSV with empty cells must stay byte exact")
		}
	}
}

// The review's case: 50 results, then a test that hangs until it is stopped.
func TestFilterShowsHeldOutputWhenQuiet(t *testing.T) {
	snapshotTestEnv(t)
	quiet, hold := filterQuiet, filterHold
	defer func() { filterQuiet, filterHold = quiet, hold }()
	for _, steady := range []bool{false, true} {
		filterQuiet, filterHold = 60*time.Millisecond, time.Hour
		if steady {
			filterQuiet, filterHold = time.Hour, 60*time.Millisecond
		}
		r, w := io.Pipe()
		out := make(chan []byte, 200)
		done := make(chan error, 1)
		go func() { done <- filterAutomatic(r, previewWriter{out}) }()
		var hung strings.Builder
		for i := range 50 {
			fmt.Fprintf(&hung, "PASS case-%d with its own name\n", i)
		}
		hung.WriteString(strings.Repeat("waiting for the lock to be released\n", 100) + "RUNNING deadlock.test\n")
		io.WriteString(w, hung.String())
		seen := ""
		for !strings.HasSuffix(seen, "RUNNING deadlock.test\n") {
			seen += string(nextWrite(t, out))
		}
		// The newest completed verdict stays a literal identity, as required
		// by factorPasses; the reversible range covers all earlier names.
		if !strings.Contains(seen, "[50 passing, each as: PASS NAME]\ncase-{0..48} with its own name\ncase-49 with its own name\n") ||
			!strings.Contains(seen, "[x100]\n") {
			t.Fatalf("steady=%t, held output shown wrongly:\n%s", steady, seen)
		}
		// Had it finished, the original is still recoverable exactly.
		io.WriteString(w, "done\n")
		w.Close()
		filterDone(t, done)
		for len(out) > 0 {
			seen += string(<-out)
		}
		restored, err := engine([]string{"recall", nativeHintID(t, seen), "--full"}, nil)
		if err != nil || string(restored) != hung.String()+"done\n" {
			t.Fatalf("recall after an early view: %v", err)
		}
	}
}

func TestStructuredOutputIsNotKeptQuietly(t *testing.T) {
	snapshotTestEnv(t)
	raw := "[" + strings.Repeat("{\"email\":\"a@example.com\"},", 600) + "{}]"
	var out bytes.Buffer
	if err := filterPresentation(strings.NewReader(raw), &out, "--terminal-store", nil); err != nil || out.String() != raw {
		t.Fatal("JSON changed")
	}
	if list, err := runRecall([]string{"recall", "--list"}); err != nil || !bytes.Contains(list, []byte("no recall entries")) {
		t.Fatalf("a copy was kept: %s %v", list, err)
	}
}

func TestSecretFormats(t *testing.T) {
	long := strings.Repeat("a1B2", 12)
	for _, secret := range []string{
		"postgres://admin:hunter2@db.example.com/shop", "redis://:hunter2@cache:6379", "DB_PASS=hunter2", "\"MYSQL_PWD\": \"hunter2\"",
		"AKIAIOSFODNN7EXAMPLE", "npm_" + long[:36], "glpat-" + long[:20], "xoxb-" + long[:24], "AIza" + long[:35],
		"sk_live_" + long[:24], "hf_" + long[:34], "eyJhbGciOiJIUzI1NiJ9.eyJzdWIiOiIxMjM0In0.sig", "AccountKey = abc", "password: hunter2",
		"sk_test_" + long[:24], "-----BEGIN PGP PRIVATE KEY BLOCK-----", "mysql --password hunter2", "PASS=hunter2", "db_pass: hunter2", "\"token\": \"abc\"", "Unexpected token: 'x', password=abc",
	} {
		if eligibleNative([]byte("line\n" + secret + "\n")) {
			t.Errorf("not recognized: %s", secret)
		}
	}
	for _, plain := range []string{
		"--- PASS: TestLogin (0.00s)", "# pass 319", "http://localhost:4873/@scope/pkg", "test_pass PASSED", "https://example.com/a:b", "at Object.<anonymous> (src/a.js:3:1)",
		"npm_config_cache is set", "user@example.com: 3 mails", "bypass: 3", "xbox-controller",
		"tests_pass=12", "num_pass: 12", "first_pass: true", "PWD=/home/u/app", "PWD=C:\\work", "test parser::token::next ... ok", "test secret::tests::roundtrip ... ok",
		"SyntaxError: Unexpected token: 'x'", "task-manager-integration-tests.spec.ts",
	} {
		if !eligibleNative([]byte("line\n" + plain + "\n")) {
			t.Errorf("wrongly treated as a secret: %s", plain)
		}
	}
}

func TestSecretScanIsFast(t *testing.T) {
	raw := []byte(strings.Repeat("PASS src/api/access/token/session-secrets.test.ts passes https://localhost/a (12 ms)\n", 8<<20/86))
	start := time.Now()
	if hasSecret(raw) {
		t.Fatal("false positive")
	}
	if took := time.Since(start); took > 3*time.Second {
		t.Fatalf("scan of 8 MiB took %v", took)
	} else {
		t.Log(took)
	}
}

// A slow producer can write a human progress line in separate chunks. A
// recovery header or folded marker must not split that actual line.
func TestSlowPartialProgressLineStaysIntact(t *testing.T) {
	snapshotTestEnv(t)
	r, w := io.Pipe()
	defer r.Close()
	defer w.Close()
	out := make(chan []byte, 32)
	done := make(chan error, 1)
	go func() {
		done <- filterHeld(r, previewWriter{out}, "--terminal-store", nil, 40*time.Millisecond, time.Hour)
	}()
	prefix := "Preparing database migration: "
	if _, err := io.WriteString(w, prefix); err != nil {
		t.Fatal(err)
	}
	seen := string(nextWrite(t, out))
	if seen != prefix {
		t.Fatalf("unexpected live prefix %q", seen)
	}
	var tail strings.Builder
	tail.WriteString("completed successfully\n")
	for i := 0; i < 700; i++ {
		fmt.Fprintf(&tail, "distinct ordinary diagnostic record %04d: %s\n", i, []string{"ready", "checked", "observed"}[i%3])
	}
	if _, err := io.WriteString(w, tail.String()); err != nil {
		t.Fatal(err)
	}
	w.Close()
	filterDone(t, done)
	for len(out) > 0 {
		seen += string(<-out)
	}
	if !strings.Contains(seen, prefix+"completed successfully\n") {
		t.Fatalf("progress line was split: %.250s", seen)
	}
	restored, err := engine([]string{"recall", nativeHintID(t, seen), "--full"}, nil)
	if err != nil || string(restored) != prefix+tail.String() {
		t.Fatalf("exact recovery failed: %v", err)
	}
}

// An incomplete trailing progress line must not disable compression of all
// the completed repeated lines that preceded it.
func TestQuietFlushFoldsOnlyCompleteRecords(t *testing.T) {
	snapshotTestEnv(t)
	r, w := io.Pipe()
	defer r.Close()
	defer w.Close()
	out := make(chan []byte, 32)
	done := make(chan error, 1)
	go func() {
		done <- filterHeld(r, previewWriter{out}, "--terminal-store", nil, 40*time.Millisecond, time.Hour)
	}()
	prefix := strings.Repeat("waiting for migration lock\n", 250) + "Migration: "
	if _, err := io.WriteString(w, prefix); err != nil {
		t.Fatal(err)
	}
	seen := string(nextWrite(t, out))
	if !strings.Contains(seen, "[x250]") || !strings.HasSuffix(seen, "Migration: ") {
		t.Fatalf("complete records or literal suffix lost: %.250s", seen)
	}
	if _, err := io.WriteString(w, "ready\n"); err != nil {
		t.Fatal(err)
	}
	w.Close()
	filterDone(t, done)
	for len(out) > 0 {
		seen += string(<-out)
	}
	if !strings.Contains(seen, "Migration: ready\n") {
		t.Fatalf("partial line split: %.250s", seen)
	}
	restored, err := engine([]string{"recall", nativeHintID(t, seen), "--full"}, nil)
	if err != nil || string(restored) != prefix+"ready\n" {
		t.Fatalf("exact recovery failed: %v", err)
	}
}
