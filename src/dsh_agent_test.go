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
	for _, name := range []string{patch, plugin} {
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
