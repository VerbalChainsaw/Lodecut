package main

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func unittestFixture() []byte {
	var raw bytes.Buffer
	for i := 0; i < 80; i++ {
		eol := "\r\n"
		if i >= 40 {
			eol = "\n"
		}
		fmt.Fprintf(&raw, "test_case_%03d (test.test_argparse.TestHelpUsageWithLongOptions.test_case_%03d) ... ok%s", i, i, eol)
	}
	raw.WriteString("test_specific_failure (test.test_argparse.TestFailure.test_specific_failure) ... FAIL\r\n")
	for i := 0; i < 4; i++ {
		fmt.Fprintf(&raw, "Traceback (most recent call last):\r\n  File \"C:\\Python\\Lib\\test\\test_argparse\\extra_long_path_to_the_actual_fixture.py\", line %d, in test_specific_failure\r\n    self.assertEqual(actual, expected)\r\nAssertionError: %d != 20\r\n", 170+i, i)
	}
	raw.WriteString("FAIL: test_specific_failure (test.test_argparse.TestFailure.test_specific_failure)\r\n")
	raw.WriteString("Ran 81 tests in 0.123s\r\n\r\nFAILED (failures=1)")
	return raw.Bytes()
}

func neutralStderrEnv(t *testing.T) {
	t.Helper()
	t.Setenv("CODEX_RTK_STATE_DIR", t.TempDir())
	t.Setenv("CODEX_RTK_RECALL_DISABLE", "")
	t.Setenv("RTK_RECALL", "")
	t.Setenv("RTK_TEE", "")
}

func checkStderrView(t *testing.T, original, view []byte, previewed int) {
	t.Helper()
	if bytes.Equal(view, original) || !bytes.HasPrefix(view, original[:previewed]) {
		t.Fatal("stderr view unavailable or preview changed")
	}
	preamble, body, ok := bytes.Cut(view[previewed:], []byte("\n"))
	if !ok || !bytes.HasPrefix(preamble, []byte(unittestMarker)) || !bytes.Contains(preamble, []byte(recoveryHint(nativeID(original)))) {
		t.Fatalf("missing recovery header: %.200s", preamble)
	}
	footer := stderrRecoveryFooter(nativeID(original))
	if !bytes.HasSuffix(body, footer) {
		t.Fatal("stderr's exact recall handle is missing from the clipped tail")
	}
	decoded, ok := decodeUnittest(bytes.TrimSuffix(body, footer))
	if !ok || !bytes.Equal(decoded, original[previewed:]) {
		t.Fatal("stderr view did not reconstruct exact original suffix")
	}
	got, err := runRecall([]string{"recall", nativeID(original), "--full"})
	if err != nil || !bytes.Equal(got, original) {
		t.Fatalf("stderr original recall mismatch: %v", err)
	}
}

func TestStderrUnittestExactView(t *testing.T) {
	neutralStderrEnv(t)
	raw := unittestFixture()
	preview := bytes.IndexByte(raw, '\n') + 1
	view := compactStderr(raw, preview)
	checkStderrView(t, raw, view, preview)
	for _, required := range []string{
		"@RTK-OK test.test_argparse.TestHelpUsageWithLongOptions 39 CRLF",
		"@RTK-OK test.test_argparse.TestHelpUsageWithLongOptions 40 LF",
		"@RTK-PATH 1 ",
		"@RTK-FILE 1 line 172, in test_specific_failure\r\n",
		"test_specific_failure (test.test_argparse.TestFailure.test_specific_failure) ... FAIL\r\n",
		"AssertionError: 2 != 20\r\n",
		"FAIL: test_specific_failure (test.test_argparse.TestFailure.test_specific_failure)\r\n",
		"Ran 81 tests in 0.123s\r\n\r\nFAILED (failures=1)",
	} {
		if !bytes.Contains(view, []byte(required)) {
			t.Fatalf("missing literal/dictionary evidence %q", required)
		}
	}
	// The middle test and exact byte hash survive a direct native lookup.
	match, err := runRecall([]string{"recall", nativeID(raw), "--find", "test_case_049"})
	if err != nil || !bytes.Contains(match, []byte("test_case_049")) {
		t.Fatalf("bounded original lookup failed: %v", err)
	}
}

func TestStderrUnittestFailOpen(t *testing.T) {
	raw := unittestFixture()
	for name, input := range map[string][]byte{
		"small":            []byte("Ran 1 test in 0.001s\nOK\n"),
		"unknown":          []byte(strings.Repeat("ordinary message\n", 100)),
		"missing footer":   bytes.ReplaceAll(raw, []byte("Ran 81 tests in 0.123s"), []byte("total 81")),
		"marker collision": append(bytes.Clone(raw), []byte("\n@RTK-PATH 2 \"existing\"\n")...),
		"binary":           append(bytes.Clone(raw), 0),
		"invalid utf8":     append(bytes.Clone(raw), 0xff),
		"ANSI":             append(bytes.Clone(raw), []byte("\x1b[31mred")...),
		"bare CR":          append(bytes.Clone(raw), '\r'),
		"sensitive":        append(bytes.Clone(raw), []byte("\nPassword: hidden\n")...),
		"no equal method":  bytes.ReplaceAll(raw, []byte(".test_case_"), []byte(".other_case_")),
		"unprofitable":     []byte(strings.Repeat("test_a (x.test_a) ... ok\nunique body\n", 30) + "Ran 30 tests in 1s\nOK\n"),
		"too large":        bytes.Repeat([]byte("x"), filterLimit+1),
	} {
		t.Run(name, func(t *testing.T) {
			neutralStderrEnv(t)
			if !bytes.Equal(compactStderr(input, 0), input) {
				t.Fatal("unsafe or unprofitable stderr changed")
			}
			entries, err := os.ReadDir(filepath.Join(recallDir(), "entries"))
			if err == nil && len(entries) > 0 || err != nil && !os.IsNotExist(err) {
				t.Fatal("passthrough unexpectedly retained data")
			}
		})
	}
	t.Run("disabled", func(t *testing.T) {
		neutralStderrEnv(t)
		t.Setenv("CODEX_RTK_RECALL_DISABLE", "1")
		if !bytes.Equal(compactStderr(raw, 0), raw) {
			t.Fatal("recall-disabled stderr changed")
		}
	})
	t.Run("store failure", func(t *testing.T) {
		neutralStderrEnv(t)
		file := filepath.Join(t.TempDir(), "file")
		if err := os.WriteFile(file, []byte("cannot create state beneath this"), 0600); err != nil {
			t.Fatal(err)
		}
		t.Setenv("CODEX_RTK_STATE_DIR", file)
		if !bytes.Equal(compactStderr(raw, 0), raw) {
			t.Fatal("stderr changed without a recoverable original")
		}
	})
}

func TestStderrUnittestDecoderRejectsInvalid(t *testing.T) {
	for _, malformed := range []string{
		"@RTK-OK class 3 CRLF\none\ntwo\n",
		"@RTK-OK class 2 OTHER\none\ntwo\n",
		"@RTK-OK class -2 LF\none\ntwo\n",
		"@RTK-OK class 2 LF\none\n@RTK-INVALID\n",
		"@RTK-FILE 2 line 3, in test\n",
		"@RTK-PATH 1 \"one\"\n@RTK-PATH 1 \"two\"\n",
		"@RTK-CUSTOM old\n",
	} {
		if _, ok := decodeUnittest([]byte(malformed)); ok {
			t.Fatalf("invalid view decoded: %q", malformed)
		}
	}
}

func TestStderrUnittestLivePrefix(t *testing.T) {
	neutralStderrEnv(t)
	raw := unittestFixture()
	r, w := io.Pipe()
	defer r.Close()
	defer w.Close()
	output := make(chan []byte, 20)
	done := make(chan error, 1)
	go func() {
		done <- filterCore(r, previewWriter{output}, compactStderr, pruneRecall, time.Millisecond, time.Hour)
	}()
	prefix := bytes.IndexByte(raw, '\n') + 1
	if _, err := w.Write(raw[:prefix]); err != nil {
		t.Fatal(err)
	}
	// Verify real visible feedback before EOF.
	early := nextWrite(t, output)
	if !bytes.Equal(early, raw[:prefix]) {
		t.Fatal("live stderr line changed")
	}
	if _, err := w.Write(raw[prefix:]); err != nil {
		t.Fatal(err)
	}
	w.Close()
	filterDone(t, done)
	final := append(early, nextWrite(t, output)...)
	checkStderrView(t, raw, final, prefix)
}

func TestStderrUnittestOverflow(t *testing.T) {
	neutralStderrEnv(t)
	raw := bytes.Repeat([]byte("same long stderr line\n"), filterLimit/16)
	var out bytes.Buffer
	if err := filterStderr(bytes.NewReader(raw), &out); err != nil || !bytes.Equal(out.Bytes(), raw) {
		t.Fatalf("overflow changed stderr: %v", err)
	}
}

func TestStderrProducer(t *testing.T) {
	marker := os.Getenv("RTK_STDERR_TEST_MARKER")
	if marker == "" {
		return
	}
	f, err := os.OpenFile(marker, os.O_WRONLY|os.O_APPEND|os.O_CREATE, 0600)
	if err != nil {
		os.Exit(111)
	}
	_, _ = f.WriteString("run\n")
	_ = f.Close()
	_, _ = os.Stdout.WriteString("literal stdout sentinel\r\n")
	_, _ = os.Stderr.Write(unittestFixture())
	if os.Getenv("RTK_STDERR_TEST_FAIL") == "1" {
		os.Exit(7)
	}
	os.Exit(0)
}

func TestStderrSeparateTerminal(t *testing.T) {
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, mode                 string
		failed, disabled, compress bool
	}{
		{"success", "Stderr", false, false, true},
		{"failure", "Stderr", true, false, true},
		{"ordinary mode", "Store", true, false, false},
		{"view mode", "View", false, false, false},
		{"recall disabled", "Stderr", true, true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			neutralStderrEnv(t)
			marker := filepath.Join(t.TempDir(), "count")
			t.Setenv("RTK_STDERR_TEST_MARKER", marker)
			expected := 0
			t.Setenv("RTK_STDERR_TEST_FAIL", "0")
			if tc.failed {
				t.Setenv("RTK_STDERR_TEST_FAIL", "1")
				expected = 7
			}
			if tc.disabled {
				t.Setenv("CODEX_RTK_RECALL_DISABLE", "1")
			}
			var stdout, stderr bytes.Buffer
			code := runTerminalStreams(tc.mode, []string{exe, "-test.run=^TestStderrProducer$"}, nil, &stdout, &stderr)
			if tc.mode == "Store" {
				// Ordinary commands keep both streams in one, in order.
				view, sentinel := stdout.String(), "literal stdout sentinel\r\n"
				original, err := engine([]string{"recall", nativeHintID(t, view), "--full"}, nil)
				if code != expected || stderr.Len() != 0 || err != nil || !strings.HasPrefix(view, sentinel) ||
					strings.Replace(string(original), sentinel, "", 1) != string(unittestFixture()) {
					t.Fatalf("exit %d, streams changed: %.300q", code, view)
				}
				return
			}
			if code != expected || stdout.String() != "literal stdout sentinel\r\n" {
				t.Fatalf("incorrect exit or stdout: %d, %q", code, stdout.Bytes())
			}
			if runs, err := os.ReadFile(marker); err != nil || string(runs) != "run\n" {
				t.Fatalf("producer rerun or missing: %q %v", runs, err)
			}
			if tc.compress {
				header := bytes.Index(stderr.Bytes(), []byte(unittestMarker))
				if header < 0 {
					t.Fatal("stderr view missing")
				}
				checkStderrView(t, unittestFixture(), stderr.Bytes(), header)
			} else if !bytes.Equal(stderr.Bytes(), unittestFixture()) {
				t.Fatal("stderr changed on ordinary path")
			}
		})
	}
}
