package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDSHExplicitOverlayAndFinalReceipt(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "overlay")
	var out, errOut bytes.Buffer
	if got := setupCommand([]string{"dsh", "prepare", dir}, &out, &errOut); got != 0 {
		t.Fatal(got, errOut.String())
	}
	patch := filepath.Join(dir, "lodecut-dsh.patch.yml")
	plugin := filepath.Join(dir, "lodecut-dsh.mjs")
	observePatch := filepath.Join(dir, "lodecut-dsh-observe.patch.yml")
	for _, name := range []string{patch, plugin, observePatch} {
		if _, err := os.Stat(name); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(plugin, []byte("custom user edit"), 0600); err != nil {
		t.Fatal(err)
	}
	before, _ := os.ReadFile(patch)
	if got := setupCommand([]string{"dsh", "prepare", dir}, &out, &errOut); got != 1 {
		t.Fatal("edited overlay overwritten", got)
	}
	after, _ := os.ReadFile(patch)
	if !bytes.Equal(before, after) {
		t.Fatal("unrelated overlay changed")
	}
	edited, _ := os.ReadFile(plugin)
	if string(edited) != "custom user edit" {
		t.Fatal("custom plugin overwritten")
	}

	setupHookObservation(t)
	folder := t.TempDir()
	zero := 0
	event := dshEvent{Event: "finished", Session: "s", Call: "raw", Folder: folder, Command: "cat fixture.log", Shell: "Bash", Output: "native raw\n", Shown: "native raw\n", Exit: &zero, Complete: true}
	send := func(e dshEvent) string {
		data, _ := json.Marshal(e)
		var b bytes.Buffer
		handleAgentHook("dsh", bytes.NewReader(data), &b)
		return b.String()
	}
	if got := send(event); got != "" {
		t.Fatal("final receipt changed result", got)
	}
	event.Call = "partial"
	event.Complete = false
	event.Output = "clipped preview"
	event.Shown = "clipped preview"
	send(event)
	event.Event = "view"
	event.Call = "failed"
	event.Complete = true
	event.Failed = true
	event.Output = strings.Repeat("ordinary output line\n", 200)
	if got := send(event); got != "" {
		t.Fatal("failed native result modified", got)
	}
	counts, _ := collectSavings()
	c := counts[metricKey{"dsh", projectIdentity(folder)}]
	if c == nil || c.raw != 1 || c.incomplete != 1 || c.original != int64(len("native raw\n")) || c.shown != c.original {
		t.Fatalf("false DSH accounting: %+v", c)
	}
}

func TestDSHFileContextMetadataOnly(t *testing.T) {
	setupHookObservation(t)
	folder := t.TempDir()
	visible := int64(4567)
	send := func(e dshEvent) {
		b, _ := json.Marshal(e)
		var out bytes.Buffer
		handleAgentHook("dsh", bytes.NewReader(b), &out)
		if out.Len() != 0 {
			t.Fatal("metadata changed native result", out.String())
		}
	}
	e := dshEvent{Event: "context", Session: "context", Call: "read", Folder: folder, Tool: "read", VisibleBytes: &visible, Complete: true}
	send(e)
	send(e) // duplicate result receipt should not double count
	e.Call = "grep"
	e.Tool = "grep"
	send(e)
	e.Call = "bad"
	e.Tool = "glob"
	e.Failed = true
	e.Complete = false
	send(e)
	e.Call = "leak"
	e.Failed = false
	e.Complete = true
	e.Output = "must-not-be-ingested"
	send(e)
	e.Call = "invalid"
	e.Output = ""
	e.Tool = "write"
	send(e)
	counts, _ := collectSavings()
	c := counts[metricKey{"dsh", projectIdentity(folder)}]
	if c == nil || c.raw != 2 || c.incomplete != 1 || c.original != 2*visible || c.shown != c.original {
		t.Fatalf("false context accounting: %+v", c)
	}
}
