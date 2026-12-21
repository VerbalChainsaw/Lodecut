package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"strings"
	"testing"
	"time"
)

const testHash = "0123456789abcdef"
const testHint = "[full output: rtk recall " + testHash + "]"

func compressionReply(text string) []byte {
	result, _ := json.Marshal(map[string]any{
		"hookSpecificOutput": map[string]any{
			"hookEventName":     "PostToolUse",
			"updatedToolOutput": map[string]any{"stdout": text + "\n" + testHint, "stderr": "", "interrupted": false},
		},
	})
	return result
}

func fakeCompression(original []byte, text string) compressionEngine {
	return func(args []string, input []byte) ([]byte, error) {
		if args[0] == "hook" {
			var event struct {
				Response struct {
					Stdout string `json:"stdout"`
				} `json:"tool_response"`
			}
			if json.Unmarshal(input, &event) != nil || event.Response.Stdout != string(original) {
				return nil, errors.New("unexpected filter input")
			}
			return compressionReply(text), nil
		}
		if strings.Join(args, " ") != "recall "+testHash+" --full" {
			return nil, errors.New("unexpected recovery invocation")
		}
		return original, nil
	}
}

func TestFilterCompressionChecks(t *testing.T) {
	original := []byte(strings.Repeat("repeated test message\n", 250) + "ERROR unique failure\n")
	summary := "repeated test message\n[x250]\nERROR unique failure"
	if got := compactUsing(original, fakeCompression(original, summary)); string(got) != summary+"\n"+testHint+"\n" {
		t.Fatalf("unexpected compact result: %q", got)
	}
	for name, run := range map[string]compressionEngine{
		"engine failure":  func([]string, []byte) ([]byte, error) { return nil, errors.New("engine failed") },
		"malformed reply": func([]string, []byte) ([]byte, error) { return []byte("{"), nil },
		"lost failure":    fakeCompression(original, "repeated test message\n[x250]"),
		"corrupt recall": func(args []string, _ []byte) ([]byte, error) {
			if args[0] == "hook" {
				return compressionReply(summary), nil
			}
			return []byte("corrupt"), nil
		},
	} {
		t.Run(name, func(t *testing.T) {
			if !bytes.Equal(compactUsing(original, run), original) {
				t.Fatal("filter did not return the original")
			}
		})
	}
}

func TestFilterBypass(t *testing.T) {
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
			run := func([]string, []byte) ([]byte, error) {
				t.Fatal("bypassed content reached the engine")
				return nil, nil
			}
			if !bytes.Equal(compactUsing(raw, run), raw) {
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
				done <- filterUsing(r, previewWriter{out}, fakeCompression(original, reply), func() { pruned = true }, 10*time.Millisecond, 10*time.Millisecond)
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
	run := func([]string, []byte) ([]byte, error) {
		engineCalled = true
		return nil, errors.New("unexpected compression of oversized stream")
	}
	go func() {
		done <- filterUsing(r, previewWriter{out}, run, func() {}, time.Millisecond, time.Hour)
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
	t.Setenv("CODEX_RTK_STATE_DIR", t.TempDir())
	raw := []byte(strings.Repeat("repeat identical build message\n", 250) + "ERROR unique failure\n")
	var result bytes.Buffer
	if err := filter(bytes.NewReader(raw), &result); err != nil {
		t.Fatal(err)
	}
	text := result.String()
	if len(text) >= len(raw) || !strings.Contains(text, "[x250]") || !strings.Contains(text, "ERROR unique failure") {
		t.Fatalf("real engine did not compress and preserve the diagnostic: %q", text[:min(len(text), 500)])
	}
	start := strings.LastIndex(text, "[full output: rtk recall ")
	if start < 0 {
		t.Fatal("missing recovery hint")
	}
	hash := strings.TrimSuffix(strings.TrimSpace(text[start+len("[full output: rtk recall "):]), "]")
	recovered, err := engine([]string{"recall", hash, "--full"}, nil)
	if err != nil || !bytes.Equal(raw, recovered) {
		t.Fatalf("native recall returned %d of %d bytes: %v", len(recovered), len(raw), err)
	}
}

func TestFilterRealEngineWithPreview(t *testing.T) {
	t.Setenv("CODEX_RTK_STATE_DIR", t.TempDir())
	r, w := io.Pipe()
	defer r.Close()
	defer w.Close()
	out := make(chan []byte, 8)
	done := make(chan error, 1)
	go func() {
		done <- filterUsing(r, previewWriter{out}, engine, pruneRecall, 10*time.Millisecond, time.Hour)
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
	start := strings.LastIndex(all, "[full output: rtk recall ")
	if start < 0 {
		t.Fatal("missing recovery hint")
	}
	hash := strings.TrimSuffix(strings.TrimSpace(all[start+len("[full output: rtk recall "):]), "]")
	recovered, err := engine([]string{"recall", hash, "--full"}, nil)
	if err != nil || string(recovered) != prefix+rest {
		t.Fatalf("native recall lost preview bytes: %d, %v", len(recovered), err)
	}
}
