package main

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestPortableSavingsMixedAndPrivate(t *testing.T) {
	setupHookObservation(t)
	cwd := t.TempDir()
	if err := os.Mkdir(filepath.Join(cwd, ".git"), 0700); err != nil {
		t.Fatal(err)
	}
	nested := filepath.Join(cwd, "private-project-name")
	if err := os.Mkdir(nested, 0700); err != nil {
		t.Fatal(err)
	}
	if projectIdentity(cwd) != projectIdentity(nested) {
		t.Fatal("nested project split")
	}
	id := observeHook(observationTestSession, "private-turn", "private-call", nested, "go test ./... private-argument", "& 'adapter\\auto.ps1' -Structured Store -Command { go test }")
	if id == "" {
		t.Fatal("missing native receipt")
	}
	observeCompletion(id, "Store", 0, 1000, 0, 200, 0, true)
	// No separate native comparison for a bypass that's later shortened by
	// the host post-hook, so count it exactly once.
	id2 := observeHook(observationTestSession, "", "post-call", cwd, "cat test.log", "")
	if id2 == "" {
		t.Fatal("missing bypass receipt")
	}
	observeAgentView("codex", observationTestSession, "post-call", cwd, "cat test.log", bytes.Repeat([]byte{'a'}, 300), bytes.Repeat([]byte{'b'}, 100), 0, false)
	observeAgentView("claude", "session", "other-call", cwd, "private/password value", []byte("secret-output-never-log"), nil, 7, true)
	// Retry a stable output event: only one comparison should count.
	for i := 0; i < 2; i++ {
		observeAgentView("gemini", "s", "u", cwd, "uname", bytes.Repeat([]byte{'a'}, 100), bytes.Repeat([]byte{'b'}, 25), 0, true)
	}
	now := time.Now().UTC()
	if !appendPortable(now, portableObservation{Kind: "recall", ID: portableIdentity("gemini", "", ""), At: now.Format(time.RFC3339Nano), App: "gemini", Project: projectIdentity(cwd), Reason: "recall", Recall: 40, Complete: true, Known: true}) {
		t.Fatal("missing recall record")
	}
	var output, stderr bytes.Buffer
	if runSavings(nil, &output, &stderr) != 0 {
		t.Fatal(stderr.String())
	}
	report := output.String()
	expected := fmt.Sprintf("codex  %s  2/0/0  0  0  1300  300  0  1000  250.0", projectIdentity(cwd))
	if !strings.Contains(report, expected) {
		t.Fatalf("native and host accounting mismatch: %s", report)
	}
	expected = fmt.Sprintf("gemini  %s  1/0/0  0  1  100  25  40  35  8.8", projectIdentity(cwd))
	if !strings.Contains(report, expected) {
		t.Fatalf("recall or duplicate mismatch: %s", report)
	}
	raw, err := os.ReadFile(filepath.Join(recallDir(), portableLedger, now.Format("2006-01-02")+".jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	for _, secret := range []string{"private-project-name", "private-argument", "private-turn", "private-call", "private/password", "secret-output-never-log"} {
		if bytes.Contains(raw, []byte(secret)) {
			t.Fatalf("portable log leaked fixture: %s", secret)
		}
	}
	if bytes.Contains(raw, []byte(cwd)) {
		t.Fatal("portable log leaked workdir")
	}
	if !strings.Contains(report, "approx tokens") || !strings.Contains(report, "not billing") {
		t.Fatal("estimated token boundary not disclosed")
	}
	output.Reset()
	if runSavings([]string{"--app", "gemini"}, &output, &stderr) != 0 || !strings.Contains(output.String(), "TOTAL  -  1/0/0  0  1  100  25  40  35  8.8") || !strings.Contains(output.String(), "Measured net: 35 B (+35.0%") || strings.Contains(output.String(), "codex  ") {
		t.Fatalf("app-filtered totals or net summary incorrect: %s", output.String())
	}
}

func TestPortableDailyRetentionAndCap(t *testing.T) {
	setupHookObservation(t)
	root := filepath.Join(recallDir(), portableLedger)
	if err := os.MkdirAll(root, 0700); err != nil {
		t.Fatal(err)
	}
	old := filepath.Join(root, time.Now().UTC().AddDate(0, 0, -31).Format("2006-01-02")+".jsonl")
	keep := filepath.Join(root, "not-ours.txt")
	for _, p := range []string{old, keep} {
		if err := os.WriteFile(p, []byte("old"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	observeAgentView("claude", "s", "u", t.TempDir(), "cat result.log", []byte("abc"), nil, 0, true)
	if _, err := os.Stat(old); !os.IsNotExist(err) {
		t.Fatal("expired receipt not pruned")
	}
	if got, err := os.ReadFile(keep); err != nil || string(got) != "old" {
		t.Fatal("unowned file modified")
	}
	path := filepath.Join(root, time.Now().UTC().Format("2006-01-02")+".jsonl")
	if err := os.Truncate(path, hookObservationMaxBytes-4); err != nil {
		t.Fatal(err)
	}
	observeAgentView("claude", "s", "u2", t.TempDir(), "cat result.log", []byte("def"), nil, 0, true)
	info, err := os.Stat(path)
	if err != nil || info.Size() != hookObservationMaxBytes-4 {
		t.Fatal("portable receipt exceeded cap")
	}
}
