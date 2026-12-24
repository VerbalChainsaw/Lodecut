package main

import (
	"bytes"
	"fmt"
	"strings"
	"testing"
)

func TestClaudeCompoundHuman(t *testing.T) {
	snapshotTestEnv(t)
	cwd := t.TempDir()
	var b strings.Builder
	for i := range 160 {
		if i == 70 {
			b.WriteString("warning: local checkout needs manual attention\r\n")
		} else {
			fmt.Fprintf(&b, "  inspected project component %04d within the current development inventory\r\n", i)
		}
	}
	raw := b.String()
	command := "git status --short; ls -la"
	for _, tool := range []string{"Bash", "PowerShell"} {
		event := claudeEvent(t, cwd, tool, command, raw, `,"exitCode":0,"extraHostField":{"untouched":true}`)
		view, _, response := claudeReply(t, event)
		if !strings.Contains(view, "omitted lines") || !strings.Contains(view, "warning: local checkout") ||
			!strings.Contains(view, "component 0069") || !strings.Contains(view, "component 0071") ||
			len(view) >= len(raw)/2 || response["stderr"] != "" || response["exitCode"] != float64(0) ||
			response["extraHostField"].(map[string]any)["untouched"] != true {
			t.Fatalf("unexpected compound response for %s: %q", tool, view)
		}
		got, err := runRecall([]string{"recall", nativeID([]byte(raw)), "--full"})
		if err != nil || string(got) != raw {
			t.Fatalf("exact original was lost: %v", err)
		}
		before := strings.Replace(event, "PostToolUse", "PreToolUse", 1)
		var pre bytes.Buffer
		handleClaudeHook(strings.NewReader(before), &pre)
		if pre.Len() != 0 {
			t.Fatal("compound producer was rewritten")
		}
	}
	for name, event := range map[string]string{
		"private":      claudeEvent(t, cwd, "Bash", "cat private.env; ls", raw, ""),
		"raw":          claudeEvent(t, cwd, "Bash", command+" # raw", raw, ""),
		"source":       claudeEvent(t, cwd, "Bash", "cat src/main.go; ls", raw, ""),
		"machine flag": claudeEvent(t, cwd, "Bash", "git status --porcelain; ls", raw, ""),
		"structured":   claudeEvent(t, cwd, "Bash", command, strings.Repeat("{\"component\":\"inventory\"}\n", 300), ""),
		"patch":        claudeEvent(t, cwd, "Bash", "git diff; ls", "diff --git a/main b/main\n"+raw, ""),
		"stderr":       strings.Replace(claudeEvent(t, cwd, "Bash", command, raw, ""), `"stderr":""`, `"stderr":"diagnostic"`, 1),
		"host failure": strings.Replace(claudeEvent(t, cwd, "Bash", command, raw, ""), "PostToolUse", "PostToolUseFailure", 1),
		"nonzero":      claudeEvent(t, cwd, "Bash", command, raw, `,"exitCode":7`),
		"clip":         claudeEvent(t, cwd, "Bash", command, raw, `,"persistedOutputPath":"C:/host/preview.log"`),
		"edit":         claudeEvent(t, cwd, "Bash", command, raw, `,"bashEditDiff":{"before":"x","after":"y"}`),
		"own recovery": claudeEvent(t, cwd, "Bash", "lodecut recall 123 --full; ls", raw, ""),
	} {
		if view, _, response := claudeReply(t, event); view != "" || response != nil {
			t.Errorf("%s must remain raw", name)
		}
	}
	t.Setenv("LODECUT_DISABLE", "1")
	if view, _, _ := claudeReply(t, claudeEvent(t, cwd, "Bash", command, raw, "")); view != "" {
		t.Fatal("global disable ignored")
	}
}
