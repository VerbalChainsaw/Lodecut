package main

import (
	"bytes"
	"fmt"
	"regexp"
	"strings"
	"testing"
)

func TestEvidenceViewsAgainstOriginalRows(t *testing.T) {
	t.Setenv("CODEX_RTK_STATE_DIR", t.TempDir())
	var rows []string
	for i := 1; i <= 40; i++ {
		severity := "info"
		if i == 17 {
			severity = "warning"
		}
		extra := ""
		if i%2 == 0 {
			extra = ",\"optional\":null"
		}
		rows = append(rows, fmt.Sprintf("{\"severity\":\"%s\",\"path\":\"src/é.ts\",\"test\":\"case_%d\",\"line\":%d,\"value\":9007199254740993,\"literal\":\"-\"%s}", severity, i, i, extra))
	}
	raw := []byte(strings.Join(rows, "\r\n") + "\r\n")
	for _, mode := range []func([]byte, int) []byte{compactTable, compactOutline} {
		output := mode(raw, 0)
		parts := regexp.MustCompile("recall ([a-f0-9]{32}) --full").FindSubmatch(output)
		if len(parts) != 2 {
			t.Fatalf("no handle: %q", output[:min(len(output), 100)])
		}
		id := string(parts[1])
		get := func(args ...string) []byte {
			b, e := engine(append([]string{"recall", id}, args...), nil)
			if e != nil {
				t.Fatal(e)
			}
			return b
		}
		if !bytes.Equal(get("--full"), raw) {
			t.Fatal("not exact")
		}
		if string(get("--test", "case_17", "--path", "src/é.ts", "--line", "17", "--severity", "warning")) != rows[16]+"\n" {
			t.Fatal("incorrect hidden row")
		}
		if len(get("--path", "src/absent")) != 0 {
			t.Fatal("wrong match")
		}
		if string(get("--severity", "info", "--from", "17", "--lines", "1")) != rows[17]+"\n" {
			t.Fatal("incorrect window")
		}
	}
	if o := compactOutline(raw, 0); !bytes.Contains(o, []byte(rows[16])) || !bytes.Contains(o, []byte("warning=1")) {
		t.Fatal("warning was not surfaced")
	}
	if o := compactTable(raw, 0); !bytes.Contains(o, []byte("9007199254740993,\"-\",-]")) || !bytes.Contains(o, []byte("9007199254740993,\"-\",null]")) {
		t.Fatal("number, literal, missing or null changed")
	}
	for _, bad := range []string{strings.Replace(string(raw), "\"warning\"", "\"error\"", 1), strings.ReplaceAll(string(raw), "\"severity\"", "\"level\""), strings.Replace(string(raw), "\"line\":1", "\"line\":9,\"line\":1", 1)} {
		if !bytes.Equal(compactOutline([]byte(bad), 0), []byte(bad)) {
			t.Fatal("unsafe outline")
		}
	}
	t.Setenv("CODEX_RTK_RECALL_DISABLE", "1")
	if !bytes.Equal(compactOutline(raw, 0), raw) {
		t.Fatal("stored query view with retention disabled")
	}
}
