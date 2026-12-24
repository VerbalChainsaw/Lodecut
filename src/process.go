package main

import (
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

// A command can leave a helper running that keeps the pipe to the view open.
// The pipe then never ends, although the command did. The view asks the system
// whether the command, its neighbour in the shell's pipeline, is still there.

// processRow is one line of the process list, in the numbering of the shell.
type processRow struct {
	id, parent, native int
	name               string
}

var shellName = regexp.MustCompile(`(?i)(?:^|[/\\-])(?:bash|sh|zsh|dash|pwsh|powershell)(?:\.exe)?$`)

// neighbourGone reports whether the shell that started the process "own" has
// no other child left. It says unknown when "own" is not listed or was not
// started by a shell.
func neighbourGone(rows []processRow, own int) (gone, known bool) {
	parent := 0
	for _, row := range rows {
		if row.native == own {
			parent, own = row.parent, row.id
			break
		}
	}
	if parent <= 1 {
		return false, false
	}
	shell := false
	for _, row := range rows {
		shell = shell || row.id == parent && shellName.MatchString(row.name)
		if row.parent == parent && row.id != own {
			return false, true
		}
	}
	return shell, shell
}

// parseProcesses reads "ps -eo pid=,ppid=,comm=" and the ps of Git Bash:
//
//	  PID    PPID    PGID     WINPID   TTY         UID    STIME COMMAND
//	S 1234   1200    1234      20984  ?         197609 10:01:02 /usr/bin/bash
func parseProcesses(list string, gitBash bool) (rows []processRow) {
	for _, line := range strings.Split(list, "\n") {
		fields := strings.Fields(line)
		if gitBash && len(fields) > 0 && len(fields[0]) == 1 && strings.Contains("SIO", fields[0]) {
			fields = fields[1:]
		}
		at := map[bool]int{true: 3, false: 0}[gitBash]
		if len(fields) < max(2, at+1) {
			continue
		}
		id, err1 := strconv.Atoi(fields[0])
		parent, err2 := strconv.Atoi(fields[1])
		native, err3 := strconv.Atoi(fields[at])
		if err1 == nil && err2 == nil && err3 == nil {
			name := ""
			if last := map[bool]int{true: 7, false: 2}[gitBash]; len(fields) > last {
				name = strings.Join(fields[last:], " ")
			}
			rows = append(rows, processRow{id, parent, native, name})
		}
	}
	return rows
}

// pipelineEnded asks for a pipeline of Bash.
func pipelineEnded() (gone, known bool) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "ps")
	if !onWindows {
		cmd = exec.CommandContext(ctx, "ps", "-eo", "pid=,ppid=,comm=")
	}
	hideWindow(cmd)
	if list, err := cmd.Output(); err == nil {
		if gone, known = neighbourGone(parseProcesses(string(list), onWindows), os.Getpid()); known {
			return gone, known
		}
	}
	rows := nativeProcesses()
	return neighbourGone(rows, startedBy(rows, os.Getpid()))
}

// startedBy returns the member of the shell's pipeline that "own" stands for.
// Git Bash starts a Windows program through a copy of itself, which waits.
func startedBy(rows []processRow, own int) int {
	find := func(id int) processRow {
		for _, row := range rows {
			if row.id == id {
				return row
			}
		}
		return processRow{}
	}
	above := find(find(own).parent)
	if shellName.MatchString(above.name) && above.name == find(above.parent).name {
		return above.id
	}
	return own
}

// keepReading lets a helper that still writes to our input go on: without a
// reader its next line would end it. The new process ends with the pipe.
func keepReading(input any) {
	file, ok := input.(*os.File)
	program, err := os.Executable()
	if !ok || err != nil || strings.Contains(filepath.Base(program), ".test") {
		return
	}
	cmd := exec.Command(program, "drain")
	cmd.Stdin = file
	hideWindow(cmd)
	if err := cmd.Start(); err != nil {
		recordDrainEvent(portableIdentity("standalone", "", ""), "launch_failed")
		_, _ = io.WriteString(os.Stderr, "[Lodecut: could not start output drain; redirect long-running helper output to a file.]\n")
		return
	}
	// The drain has its own finite deadline and no inherited stdout/stderr.
	// Wait while this parent is still alive to reap a quickly completed helper.
	go func() { _ = cmd.Wait() }()
}

// watchPipe calls ended once when the command is gone but its pipe is not.
func watchPipe(first time.Duration, gone func() (bool, bool), ended func()) (stop func()) {
	done := make(chan struct{})
	var lock sync.Mutex
	cancelled := false
	go func() {
		wait, seen := first, 0
		for {
			select {
			case <-done:
				return
			case <-time.After(wait):
			}
			over, known := gone()
			if !known {
				return
			}
			if !over {
				seen, wait = 0, min(wait*3/2, 10*time.Second)
				continue
			}
			// Ask twice: the shell may only just be starting the command.
			if seen++; seen == 2 {
				lock.Lock()
				if !cancelled {
					ended()
				}
				lock.Unlock()
				return
			}
			wait = first / 4
		}
	}()
	return func() {
		lock.Lock()
		defer lock.Unlock()
		if !cancelled {
			cancelled = true
			close(done)
		}
	}
}

// runChild is cmd.Run, except that a helper which the command left running
// survives: exec would close its pipe, and its next line would end it. It
// reports whether there was one.
func runChild(cmd *exec.Cmd) (left bool, err error) {
	type copied struct {
		from *os.File
		done chan error
	}
	var copies []copied
	var ends []*os.File
	pipe := func(to io.Writer) (io.Writer, error) {
		if _, direct := to.(*os.File); direct || to == nil {
			return to, nil
		}
		r, w, err := os.Pipe()
		if err != nil {
			return nil, err
		}
		ends = append(ends, w)
		c := copied{r, make(chan error, 1)}
		copies = append(copies, c)
		go func() {
			_, err := io.Copy(to, r)
			if err != nil {
				_, _ = io.Copy(io.Discard, r)
			}
			c.done <- err
		}()
		return w, nil
	}
	cmd.WaitDelay = childWait
	same := cmd.Stderr != nil && cmd.Stderr == cmd.Stdout
	if cmd.Stdout, err = pipe(cmd.Stdout); err == nil && same {
		cmd.Stderr = cmd.Stdout
	} else if err == nil {
		cmd.Stderr, err = pipe(cmd.Stderr)
	}
	if err == nil {
		err = cmd.Start()
	}
	for _, end := range ends {
		_ = end.Close()
	}
	if err == nil {
		if err = cmd.Wait(); errors.Is(err, exec.ErrWaitDelay) {
			err = nil // our own input was still open
		}
	}
	late := time.After(childWait)
	for _, c := range copies {
		var failed error
		select {
		case failed = <-c.done:
		case <-late:
			late = time.After(0)
			keepReading(c.from)
			_ = c.from.Close()
			<-c.done
			left = true
		}
		_ = c.from.Close()
		if err == nil {
			err = failed
		}
	}
	return left, err
}
