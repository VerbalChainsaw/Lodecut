package main

import (
	"bytes"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// In Codex's sandbox a command can only write to the project and the
// temporary folder.
func TestSandboxedStore(t *testing.T) {
	snapshotTestEnv(t)
	temporary := t.TempDir()
	for _, name := range []string{"TMPDIR", "TEMP", "TMP"} {
		t.Setenv(name, temporary)
	}
	usual := recallDir()
	sandbox := func(on bool) {
		mayBeSandboxed, storeUnproven = true, false
		storeChosen.Clear()
		storeWritable = func(dir string) bool { return !on }
	}
	t.Cleanup(func() {
		mayBeSandboxed, storeUnproven, storeWritable = false, false, writableStore
		storeChosen.Clear()
	})
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("RTK_RERUN_TEST_CHILD", "1")
	t.Setenv("RTK_RERUN_TEST_FAILING", "")
	run := func() string {
		var out bytes.Buffer
		if code := runRerun("s1", "", []string{exe, "-test.run=^TestRerunChild$"}, nil, &out, io.Discard); code != 0 {
			t.Fatal(code)
		}
		return out.String()
	}
	recall := func(view string) string {
		got, err := engine([]string{"recall", nativeHintID(t, view), "--full"}, nil)
		if err != nil {
			t.Fatal(err)
		}
		return string(got)
	}

	sandbox(true)
	// Keep the two raw objects distinct deterministically. Time.Now() modulo
	// 900 can collide and make the two-object assertion flaky.
	t.Setenv("RTK_RERUN_TEST_TIMING", "123")
	if view := run(); strings.Contains(view, "recall") || strings.Count(view, "PASS ") != 60 {
		t.Fatalf("nothing shows yet that the store lasts:\n%s", view)
	}
	sandbox(true)
	t.Setenv("RTK_RERUN_TEST_TIMING", "456")
	view := run()
	if !strings.Contains(view, "unchanged lines") || strings.Count(recall(view), "PASS ") != 60 {
		t.Fatal(view)
	}
	if _, err := os.Lstat(usual); err == nil {
		t.Fatal("wrote to the usual store")
	}
	if entries, _ := filepath.Glob(filepath.Join(temporary, "lodecut-output-state-*", "entries", "*.gz")); len(entries) != 2 {
		t.Fatal(entries)
	}
	// Outside the sandbox both are readable, and a new run uses the usual one.
	sandbox(false)
	if strings.Count(recall(view), "PASS ") != 60 {
		t.Fatal("not found outside the sandbox")
	}
	if all, err := recallAll(nil, true); err != nil || strings.Count(string(all), "\n") != 2 {
		t.Fatal(string(all), err)
	}
	run()
	if _, err := os.Lstat(filepath.Join(usual, "entries")); err != nil {
		t.Fatal(err)
	}
	// Commands of the other agents never use the temporary store.
	sandbox(true)
	mayBeSandboxed = false
	if storeDir() != usual {
		t.Fatal(storeDir())
	}
}

func TestWritableStore(t *testing.T) {
	dir := t.TempDir()
	if !writableStore(filepath.Join(dir, "a", "b")) {
		t.Fatal("a new folder in a writable one")
	}
	if left, _ := os.ReadDir(dir); len(left) != 0 {
		t.Fatal(left)
	}
}

// "Same as before" is about the last run, so a run that was stopped, could not
// be recorded or used the other store must not go unnoticed.
func TestLastRunIsTheLastRun(t *testing.T) {
	snapshotTestEnv(t)
	temporary := t.TempDir()
	for _, name := range []string{"TMPDIR", "TEMP", "TMP"} {
		t.Setenv(name, temporary)
	}
	sandbox := func(on bool) {
		mayBeSandboxed, storeUnproven = true, false
		storeChosen.Clear()
		storeWritable = func(dir string) bool { return !on }
	}
	t.Cleanup(func() {
		mayBeSandboxed, storeUnproven, storeWritable = false, false, writableStore
		storeChosen.Clear()
	})
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("RTK_RERUN_TEST_CHILD", "1")
	run := func(failing string) string {
		t.Setenv("RTK_RERUN_TEST_FAILING", failing)
		var out bytes.Buffer
		runRerun("s1", "", []string{exe, "-test.run=^TestRerunChild$"}, nil, &out, io.Discard)
		return out.String()
	}
	sandbox(false)
	run("")
	if view := run(""); !strings.Contains(view, "exit 0, same as before") {
		t.Fatal(view)
	}
	sandbox(true)
	run("src/module-20.test.js")
	sandbox(false)
	if view := run(""); !strings.Contains(view, "exit 0, was 3") {
		t.Fatalf("missed the run in the sandbox:\n%s", view)
	}
	run("")
	// A run that was stopped leaves its mark only.
	cmd := exec.Command(exe, "-test.run=^TestRerunChild$")
	key, _ := snapshotKey("rerun:s1", cmd)
	pass, _ := snapshotKey("rerun-pass:s1", cmd)
	if base := rerunLoad(key, pass); base.open || !base.recorded {
		t.Fatal(base.open, base.recorded)
	}
	if view := run(""); strings.Contains(view, "same as before") || !strings.Contains(view, "the last run did not finish") {
		t.Fatalf("missed the stopped run:\n%s", view)
	}
	if view := run(""); !strings.Contains(view, "exit 0, same as before") {
		t.Fatal(view)
	}
	// An index that cannot be replaced must not describe an older run.
	if err := os.RemoveAll(temporaryStore()); err != nil {
		t.Fatal(err)
	}
	dir, _ := entriesDir()
	saveIndex(dir, snapshotIndex{strings.Repeat("k", snapshotIndexBytes): {}})
	if view := run(""); strings.Contains(view, "Lodecut rerun") {
		t.Fatal(view)
	}
}
