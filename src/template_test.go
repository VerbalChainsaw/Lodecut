package main

import (
	"bytes"
	"fmt"
	"strings"
	"testing"
)

func TestNumericProgressFactorRetainsEveryField(t *testing.T) {
	var raw bytes.Buffer
	for i := 0; i < 120; i++ {
		fmt.Fprintf(&raw, "Compiling package module-%04d from src/module-%04d.cc (object %04d)\r\n", i, i, i)
	}
	lines := bytes.SplitAfter(raw.Bytes(), []byte("\n"))
	view, end := factorNumeric(lines, 0)
	if end != 120 || len(view) == 0 {
		t.Fatalf("numeric factor failed, end %d", end)
	}
	text := strings.Split(string(view), "\n")
	if text[1] != "Compiling package module-{1} from src/module-{1}.cc (object {1})" {
		t.Fatal(text[1])
	}
	values := strings.Fields(strings.Join(text[3:len(text)-2], " "))
	if len(values) != 120 {
		t.Fatalf("lost values: %d", len(values))
	}
	var reconstructed strings.Builder
	for _, value := range values {
		reconstructed.WriteString(strings.ReplaceAll(text[1], "{1}", value) + "\r\n")
	}
	if reconstructed.String() != raw.String() {
		t.Fatal("template view does not reconstruct original")
	}
}

func TestNumericMultipleFieldsRetainVariedValuesAndStopAtWarning(t *testing.T) {
	var lines [][]byte
	for i := 0; i < 20; i++ {
		lines = append(lines, []byte(fmt.Sprintf("Building package %03d artifact %04d phase 7\n", i, i*3)))
	}
	lines = append(lines, []byte("Building package 020 WARNING: failed step\n"))
	view, end := factorNumeric(lines, 0)
	if end != 20 || len(view) == 0 {
		t.Fatalf("expected only progress group, end %d", end)
	}
	text := strings.Split(string(view), "\n")
	if text[1] != "Building package {1} artifact {2} phase 7" {
		t.Fatal(text[1])
	}
	for i, row := range text[3 : len(text)-2] {
		fields := strings.Fields(row)
		if len(fields) != 2 {
			t.Fatal(row)
		}
		got := strings.NewReplacer("{1}", fields[0], "{2}", fields[1]).Replace(text[1]) + "\n"
		if got != string(lines[i]) {
			t.Fatalf("row %d: %q", i, got)
		}
	}
	if v, n := factorNumeric(lines, 20); v != nil || n != 20 {
		t.Fatal("diagnostic should remain original")
	}
}

func TestNumericUnsupportedAndShort(t *testing.T) {
	for _, input := range []string{"WARN warning %d\n", "✅ 測試編號 %04d 測試成功\n", "Compiling {payload%d}\n"} {
		var rows [][]byte
		for i := 0; i < 30; i++ {
			rows = append(rows, []byte(fmt.Sprintf(input, i)))
		}
		if result, n := factorNumeric(rows, 0); result != nil || n != 0 {
			t.Fatalf("unsafe format: %q", input)
		}
	}
}

func TestSupplementPreservesBytesAndDirectRecall(t *testing.T) {
	t.Setenv("LODECUT_STATE_DIR", t.TempDir())
	var raw bytes.Buffer
	for i := 0; i < 1500; i++ {
		if i == 750 {
			raw.WriteString("WARNING: unique marker 27\r\nAssertion expected 12 actual 24\r\n")
		}
		fmt.Fprintf(&raw, "unique line no structural compression %04d data\r\n", i)
	}
	original := raw.Bytes()
	prefix := bytes.IndexByte(original, '\n') + 1
	expanded := supplementLong(original, prefix)
	if len(expanded) <= len(original) || !bytes.HasPrefix(expanded, original[:prefix]) || !bytes.HasSuffix(expanded, original[prefix:]) {
		t.Fatal("original stream corrupted")
	}
	id := nativeID(original)
	header := expanded[prefix : len(expanded)-len(original[prefix:])]
	if !bytes.Contains(header, []byte("WARNING: unique marker 27")) || !bytes.Contains(header, []byte(programName())) || !bytes.Contains(header, []byte(id)) {
		t.Fatal("recovery and diagnostics missing")
	}
	recalled, err := engine([]string{"recall", id, "--full"}, nil)
	if err != nil || !bytes.Equal(recalled, original) {
		t.Fatalf("recall failed %v", err)
	}
}
func TestFrontloadRecoveryMovesHintOnceAndKeepsPreview(t *testing.T) {
	t.Setenv("LODECUT_STATE_DIR", t.TempDir())
	var raw bytes.Buffer
	for i := 0; i < 3000; i++ {
		fmt.Fprintf(&raw, "different unique item %04d with independent text\n", i)
	}
	raw.WriteString(strings.Repeat("redundant repeated completion marker\n", 4000))
	original := raw.Bytes()
	previewed := bytes.IndexByte(original, '\n') + 1
	view := compactLive(original, previewed)
	if len(view) >= len(original) || len(view) < supplementMinimum {
		t.Fatal("expected large compact view")
	}
	result := frontloadRecovery(original, view, previewed)
	hint := []byte(recoveryHint(nativeID(original)))
	if bytes.Count(result, hint) != 1 || !bytes.HasPrefix(result, original[:previewed]) || bytes.Index(result, hint) > previewed+150 {
		t.Fatal("recovery should appear once near front with preview intact")
	}
	if !bytes.Contains(result, []byte("different unique item 1777")) {
		t.Fatal("distinct data changed")
	}
}

func TestSuccessfulSupplementKeepsRealLateDiagnosticsNotHistorySubjects(t *testing.T) {
	t.Setenv("LODECUT_STATE_DIR", t.TempDir())
	var raw bytes.Buffer
	for i := 0; i < 800; i++ {
		fmt.Fprintf(&raw, "%040x 2027-01-02 12:00:00 -0600 fix expected failure in a historical work item %04d\n", i, i)
	}
	for _, message := range []string{"WARNING late actual warning", "[worker] ERROR: late actual error", "2027-01-02T12:00:00Z WARN late timestamped warning", "src/main.go:71:2: warning: late compiler warning"} {
		raw.WriteString(message + "\n")
	}
	original := raw.Bytes()
	success := supplementLongForOutcome(original, 0, true)
	if !bytes.HasSuffix(success, original) {
		t.Fatal("successful raw stream changed")
	}
	header := success[:len(success)-len(original)]
	if bytes.Contains(header, []byte("historical work item")) {
		t.Fatal("ordinary historical words promoted to diagnostics")
	}
	for _, message := range []string{"late actual warning", "late actual error", "late timestamped warning", "late compiler warning"} {
		if !bytes.Contains(header, []byte(message)) {
			t.Fatalf("genuinely hidden diagnostic missing: %s", message)
		}
	}
	failure := supplementLongForOutcome(original, 0, false)
	if !bytes.Contains(failure[:len(failure)-len(original)], []byte("historical work item")) {
		t.Fatal("unknown/failure broad excerpt changed")
	}
	if len(success) >= len(failure) {
		t.Fatal("successful output did not reduce supplemental inflation")
	}
	restored, err := engine([]string{"recall", nativeID(original), "--full"}, nil)
	if err != nil || !bytes.Equal(restored, original) {
		t.Fatalf("exact recovery failed: %v", err)
	}
}
