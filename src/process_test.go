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
	if cmd.ProcessState.ExitCode() != 3 || time.Since(start) > childWait+1200*time.Millisecond || !strings.Contains(out.String(), "building") || !strings.Contains(out.String(), "still running") {
		t.Fatal(cmd.ProcessState, time.Since(start), out.String())
	}
	for i := 0; i < 50; i++ {
		if _, err := os.Stat(mark); err == nil {
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
	t.Fatal("the helper did not survive")
}
