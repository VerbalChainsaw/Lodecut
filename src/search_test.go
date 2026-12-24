package main

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func searchFixture() []byte {
	paths := []string{
		"C:\\Development\\repo\\src\\feature path\\status-validation-module.ts",
		"src\\nested folder\\service-validation-café.ts",
		"C:/Development/repo/src/feature path/status-validation-module.ts",
		"\\\\server\\share\\very-long-project-path\\src\\status-validation-module.ts",
		"src\\nested folder\\service-validation-café.ts",
	}
	var raw bytes.Buffer
	for i, path := range paths {
		for n := 1; n <= 40; n++ {
			eol := "\n"
			if n%2 == 1 {
				eol = "\r\n"
			}
			text := fmt.Sprintf("\tneedle unique_%d_%03d:12: verified café — exact", i, n)
			if n == 7 {
				text = ""
			}
			if n == 8 {
				text = "  leading and trailing spaces  "
			}
			fmt.Fprintf(&raw, "%s:%d:%s%s", path, n, text, eol)
		}
	}
	return raw.Bytes()
}

func searchTestEnv(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("LODECUT_STATE_DIR", dir)
	t.Setenv("LODECUT_RECALL_DISABLE", "")
	t.Setenv("RTK_RECALL", "")
	t.Setenv("RTK_TEE", "")
	return dir
}

func checkSearchExactView(t *testing.T, original, view []byte) {
	t.Helper()
	if bytes.Equal(view, original) {
		t.Fatal("expected profitable reversible search view")
	}
	head, rest, ok := bytes.Cut(view, []byte("\n"))
	if !ok || (string(head) != searchViewMarker && string(head) != searchRootViewMarker) {
		t.Fatalf("invalid marker: %.200s", head)
	}
	handle, body, ok := bytes.Cut(rest, []byte("\n"))
	if !ok || string(handle) != recoveryHint(nativeID(original)) {
		t.Fatalf("missing standalone exact handle: %.200s", handle)
	}
	decoded, ok := decodeSearch(body)
	if !ok || !bytes.Equal(decoded, original) {
		t.Fatal("grouped rows did not independently reconstruct the exact original")
	}
	matched, err := runRecall([]string{"recall", nativeID(original), "--full"})
	if err != nil || !bytes.Equal(matched, original) {
		t.Fatalf("full recall differed: %v", err)
	}
	middle, err := runRecall([]string{"recall", nativeID(original), "--find", "unique_2_025"})
	if err != nil || !bytes.Contains(middle, []byte("unique_2_025")) {
		t.Fatalf("narrow original recall failed: %v", err)
	}
}

func TestSearchExactView(t *testing.T) {
	searchTestEnv(t)
	raw := searchFixture()
	view := compactSearch(raw, 0)
	checkSearchExactView(t, raw, view)
	if bytes.Count(view, []byte("\n"+searchFileMarker)) != 5 {
		t.Fatal("noncontiguous repeated paths changed group order")
	}
	if bytes.Count(view, []byte("[full output:")) != 1 ||
		estimatedTokens(raw)-estimatedTokens(view) < 64 ||
		estimatedTokens(view)*100 > estimatedTokens(raw)*80 {
		t.Fatal("view did not meet the conservative all-inclusive cost gate")
	}
	if !bytes.Contains(view, []byte("25:\tneedle unique_2_025:12: verified")) ||
		!bytes.Contains(view, []byte("7:\r\n")) ||
		!bytes.Contains(view, []byte("8:  leading and trailing spaces  \n")) {
		t.Fatal("varying row values or original EOL bytes changed")
	}
}

func TestSearchSharedDirectoryExact(t *testing.T) {
	searchTestEnv(t)
	var original bytes.Buffer
	const root = `C:\work\research\comparative long investigation\composed apps\`
	for i := range 80 {
		fmt.Fprintf(&original, "%scomponent-%03d\\verify.py:%d:\tunique_2_025 repeated finding %03d\r\n", root, i, i+1, i)
	}
	raw := original.Bytes()
	view := compactSearch(raw, 0)
	checkSearchExactView(t, raw, view)
	if !bytes.HasPrefix(view, []byte(searchRootViewMarker)) ||
		bytes.Count(view, []byte("\n"+searchRootMarker)) != 1 ||
		bytes.Count(view, []byte("\n"+searchShortMarker)) != 80 {
		t.Fatal("expected the common directory exactly once and all 80 files")
	}
}

func TestSearchViewFailOpen(t *testing.T) {
	raw := searchFixture()
	var diverse bytes.Buffer
	for i := 0; i < 100; i++ {
		fmt.Fprintf(&diverse, "src\\component-%03d\\feature-long-status.ts:%d:needle\n", i, i+1)
	}
	missingFilename := bytes.Repeat([]byte("123:456:needle without filename\n"), 200)
	for name, input := range map[string][]byte{
		"empty":             nil,
		"small":             []byte("src/file.ts:1:needle\nsrc/file.ts:2:needle\n"),
		"diverse":           diverse.Bytes(),
		"no filename":       missingFilename,
		"context":           append(bytes.Clone(raw), []byte("src/file.ts-99-context\n")...),
		"heading":           append(bytes.Clone(raw), []byte("\nsrc/file.ts\n99:needle\n")...),
		"zero line":         append(bytes.Clone(raw), []byte("src/file.ts:0:needle\n")...),
		"leading zero":      append(bytes.Clone(raw), []byte("src/file.ts:001:needle\n")...),
		"invalid filename":  append(bytes.Clone(raw), []byte("bad\"file.ts:1:needle\n")...),
		"path control":      append(bytes.Clone(raw), []byte("src/\tbad.ts:1:needle\n")...),
		"no final newline":  raw[:len(raw)-1],
		"raw carriage":      append(bytes.Clone(raw), []byte("src/file.ts:1:bad\rneedle\n")...),
		"invalid UTF8":      append(bytes.Clone(raw), 0xff, '\n'),
		"binary":            append(bytes.Clone(raw), 0, '\n'),
		"ANSI":              append(bytes.Clone(raw), []byte("src/file.ts:1:\x1b[31mred\n")...),
		"C1 control":        append(bytes.Clone(raw), []byte("src/file.ts:1:a\u0085b\n")...),
		"format control":    append(bytes.Clone(raw), []byte("src/file.ts:1:a\u202eb\n")...),
		"sensitive":         append(bytes.Clone(raw), []byte("src/file.ts:1:password = 'example'\n")...),
		"marker":            append(bytes.Clone(raw), []byte("src/file.ts:1:@LDC-RG-1 embedded\n")...),
		"other fold":        append(bytes.Clone(raw), []byte("src/file.ts:1:[full output: collision]\n")...),
		"JSON machine data": []byte(strings.Repeat("{\"type\":\"match\",\"data\":{}}\n", 50)),
		"over limit":        bytes.Repeat([]byte("a"), filterLimit+1),
	} {
		t.Run(name, func(t *testing.T) {
			dir := searchTestEnv(t)
			got := compactSearch(input, 0)
			if !bytes.Equal(got, input) {
				t.Fatal("ineligible search changed original text")
			}
			entries, _ := filepath.Glob(filepath.Join(dir, "lodecut-output-state", "entries", "*.gz"))
			if len(entries) != 0 {
				t.Fatal("ineligible search retained an entry")
			}
		})
	}
}

func TestSearchRecallFailureAndPreview(t *testing.T) {
	raw := searchFixture()
	t.Run("disabled", func(t *testing.T) {
		searchTestEnv(t)
		t.Setenv("LODECUT_RECALL_DISABLE", "1")
		if !bytes.Equal(compactSearch(raw, 0), raw) {
			t.Fatal("disabled retention changed search output")
		}
	})
	t.Run("preview", func(t *testing.T) {
		searchTestEnv(t)
		if !bytes.Equal(compactSearch(raw, bytes.IndexByte(raw, '\n')+1), raw) {
			t.Fatal("partially streamed search changed output")
		}
	})
	t.Run("failed retention", func(t *testing.T) {
		dir := searchTestEnv(t)
		blockingFile := filepath.Join(dir, "lodecut-output-state")
		if err := os.WriteFile(blockingFile, []byte("not a directory"), 0600); err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(compactSearch(raw, 0), raw) {
			t.Fatal("unverified original was compacted")
		}
	})
}

func TestSearchDecoderRejectsMalformedMetadata(t *testing.T) {
	for _, malformed := range []string{
		"", "1:needle\n", "@LDC-FILE not-json\n1:match\n", "@LDC-FILE 3\n1:match\n",
		"@LDC-FILE \"src/a.ts\"\n", "@LDC-FILE \"src/a.ts\"\n@LDC-FILE \"src/b.ts\"\n1:match\n",
		"@LDC-FILE \"123\"\n1:match\n", "@LDC-FILE \"src/a.ts\"\n0:match\n",
		"@LDC-FILE \"src/a.ts\"\n1:match", "@LDC-FILE \"src/a.ts\"\n@UNKNOWN marker\n",
	} {
		if _, ok := decodeSearch([]byte(malformed)); ok {
			t.Fatalf("accepted malformed group: %q", malformed)
		}
	}
}
