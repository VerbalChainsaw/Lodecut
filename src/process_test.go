package main

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// A command that fails and leaves a helper running, which goes on printing.
func TestHelperChild(t *testing.T) {
	mark := os.Getenv("RTK_HELPER_MARK")
	if mark == "" {
		t.Skip("only as a child")
	}
	if os.Getenv("RTK_HELPER_LATE") == "" {
		fmt.Println("building")
		cmd := exec.Command(os.Args[0], "-test.run=^TestHelperChild$")
		cmd.Env = append(os.Environ(), "RTK_HELPER_LATE=1")
		cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
		if err := cmd.Start(); err != nil {
			t.Fatal(err)
		}
		os.Exit(3)
	}
	time.Sleep(childWait + 1500*time.Millisecond)
	// A causal boundary for the parent test: late output has not started
	// when the wrapper returns, even on a heavily scheduled machine.
	if err := os.WriteFile(mark+".late", nil, 0600); err != nil {
		os.Exit(1)
	}
	for i := 0; i < 3; i++ {
		if _, err := fmt.Println("helper: log line"); err != nil {
			os.Exit(1)
		}
		time.Sleep(100 * time.Millisecond)
	}
	_ = os.WriteFile(mark, nil, 0o600)
	os.Exit(0)
}

func TestHelperSurvives(t *testing.T) {
	snapshotTestEnv(t)
	program := os.Getenv("LODECUT_TEST_PROGRAM") // for a PC without Go
	if program == "" {
		program = filepath.Join(t.TempDir(), "lodecut.exe")
		if out, err := exec.Command("go", "build", "-o", program, ".").CombinedOutput(); err != nil {
			t.Skip(err, string(out))
		}
	}
	mark := filepath.Join(t.TempDir(), "alive")
	t.Setenv("RTK_HELPER_MARK", mark)
	cmd := exec.Command(program, "rerun", "s1", "--", os.Args[0], "-test.run=^TestHelperChild$")
	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &out
	start := time.Now()
	_ = cmd.Run()
	// Check the actual descendant boundary, not a wall-clock deadline that
	// also includes process launch and CPU scheduling. A wrapper that waits
	// for the late output cannot pass this assertion.
	_, lateErr := os.Stat(mark + ".late")
	if cmd.ProcessState.ExitCode() != 3 || !os.IsNotExist(lateErr) ||
		!strings.Contains(out.String(), "building") || !strings.Contains(out.String(), "still running") ||
		strings.Contains(out.String(), "helper: log line") {
		t.Fatal(cmd.ProcessState, time.Since(start), lateErr, out.String())
	}
	for i := 0; i < 50; i++ {
		if _, err := os.Stat(mark); err == nil {
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
	t.Fatal("the helper did not survive")
}

func TestDrainLifetimeAndReceipts(t *testing.T) {
	setupHookObservation(t)
	program := os.Getenv("LODECUT_TEST_PROGRAM")
	if program == "" {
		t.Skip("requires actual candidate binary (LODECUT_TEST_PROGRAM)")
	}
	t.Setenv("LODECUT_DRAIN_MAX_SECONDS", "1")
	cmd := exec.Command(program, "drain")
	pipe, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err = cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer pipe.Close()
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	select {
	case err = <-done:
		if err == nil || cmd.ProcessState.ExitCode() != 124 {
			t.Fatalf("drain with open input did not time out: %v", err)
		}
	case <-time.After(5 * time.Second):
		_ = cmd.Process.Kill()
		<-done
		t.Fatal("unbounded drain kept running with open stdin")
	}
	// A normal EOF exits successfully instead of waiting for the deadline.
	cmd = exec.Command(program, "drain")
	cmd.Stdin = strings.NewReader("known output\n")
	if err = cmd.Run(); err != nil {
		t.Fatal(err)
	}
	var report bytes.Buffer
	if processLifecycleReport(&report) == 0 || !strings.Contains(report.String(), "2 starts, 1 EOF, 1 deadline, 0 read failures, 0 launch failures") {
		t.Fatal(report.String())
	}
}

type failedHookWriter struct{}

func (failedHookWriter) Write(_ []byte) (int, error) { return 0, fmt.Errorf("fixture closed writer") }

func TestHookDiagnosticsRetainNoInputAndFailOpen(t *testing.T) {
	setupHookObservation(t)
	var out bytes.Buffer
	handleHook(strings.NewReader("broken-secret-fixture"), &out)
	handleClaudeHook(strings.NewReader("broken-secret-fixture"), &out)
	if out.Len() != 0 {
		t.Fatal("invalid input produced hook replacement")
	}
	writeDisplayReply(failedHookWriter{}, nil, "fixture notice")
	var report bytes.Buffer
	if processLifecycleReport(&report) == 0 || !strings.Contains(report.String(), "2 invalid inputs") || !strings.Contains(report.String(), "1 reply failures") {
		t.Fatal(report.String())
	}
	data, err := os.ReadFile(filepath.Join(recallDir(), processLedger, time.Now().UTC().Format("2006-01-02")+".jsonl"))
	if err != nil || bytes.Contains(data, []byte("broken-secret-fixture")) || !bytes.Contains(data, []byte(`"app":"codex"`)) || !bytes.Contains(data, []byte(`"app":"claude"`)) {
		t.Fatal("bad diagnostic record", err)
	}
}
