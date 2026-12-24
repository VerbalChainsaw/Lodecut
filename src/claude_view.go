package main

import (
	"bytes"
	"crypto/sha256"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync/atomic"
	"syscall"
	"time"
)

// Claude Code cannot replace the output of a command that failed, so failing
// runs have to be shortened before the command ends. The PreToolUse hook adds
// a pipe into this program:
//
//	npm test  ->  set -o pipefail; npm test 2>&1 | '.../lodecut.exe' claude-view KEY RUN
//
// The command keeps its exact text as a command of its own. Claude Code splits
// at separators and checks every part, so a deny, ask or allow rule for
// "npm test" decides as it did before. A wrapper that takes the command as an
// argument would hide it from those rules. For the same reason the hook never
// returns a permission decision, and it leaves lines alone that a rule can only
// match as a whole: "cd FOLDER && npm test" and "npm test 2>&1".

//go:embed view.ps1
var claudeViewScript []byte

const (
	claudeViewName = "view.ps1"
	// Bash shows the status itself, and the view cannot know it.
	exitUnknown = -1
	exitStopped = -2
)

// A path that PowerShell reads as one plain word, which is the only form its
// permission rules match, and a path that a rule and Bash can hold in quotes.
var (
	claudePlainPath  = regexp.MustCompile(`^[A-Za-z0-9_./:-]+$`)
	claudeQuotedPath = regexp.MustCompile(`^[\p{L}0-9_./: ~-]+$`)
)

// These can leave a build server running that keeps the pipe open, and the
// shell would wait for it.
var claudeDaemon = regexp.MustCompile(`^(?:dotnet|gradle|gradlew|msbuild) `)

func claudeProgramPath() string { return filepath.ToSlash(filepath.Join(appDir(), programName())) }
func claudeScriptPath() string  { return filepath.ToSlash(filepath.Join(appDir(), claudeViewName)) }

// The same command in the same folder, session and shell. The text goes into
// the command that Claude Code shows, so it is short. The letter keeps
// PowerShell from reading it as a number.
func claudeKey(session, tool, folder, command string) (string, error) {
	run := &exec.Cmd{Path: tool, Args: []string{command}, Dir: folder}
	key, err := snapshotKey("rerun:"+session, run)
	if err != nil {
		return "", err
	}
	return "k" + key[:16], nil
}

func claudeRun(toolUse string) string {
	return fmt.Sprintf("r%x", sha256.Sum256([]byte(toolUse)))[:9]
}

var (
	claudeKeyText = regexp.MustCompile(`^k[0-9a-f]{16}$`)
	claudeRunText = regexp.MustCompile(`^r[0-9a-f]{8}$`)
)

func claudeIndexKeys(key string) (last, pass string) { return "claude:" + key, "claude-pass:" + key }

// The view records a run before anyone knows how it ended. Until a hook after
// the command says so, this value stands for the result and names the run.
func claudePending(run string) int {
	n, err := strconv.ParseInt(strings.TrimPrefix(run, "r"), 16, 64)
	if err != nil {
		return exitUnknown
	}
	return -2 - int(n)
}

type claudeEventInput struct {
	Event    string                     `json:"hook_event_name"`
	Tool     string                     `json:"tool_name"`
	Session  string                     `json:"session_id"`
	Cwd      string                     `json:"cwd"`
	ToolUse  string                     `json:"tool_use_id"`
	Agent    string                     `json:"agent_id"`
	Source   string                     `json:"source"`
	Mode     string                     `json:"permission_mode"`
	Input    map[string]json.RawMessage `json:"tool_input"`
	Response json.RawMessage            `json:"tool_response"`
	Error    string                     `json:"error"`
	Stopped  bool                       `json:"is_interrupt"`
}

func (event claudeEventInput) command() string {
	var command string
	_ = json.Unmarshal(event.Input["command"], &command)
	return command
}

func (event claudeEventInput) background() bool {
	value := string(event.Input["run_in_background"])
	return value != "" && value != "false" && value != "null"
}

// The command with its output piped into the view, or "" to leave it alone.
func claudePiped(event claudeEventInput) string {
	command := event.command()
	if event.background() || event.ToolUse == "" || !filepath.IsAbs(event.Cwd) || recallDisabled() || os.Getenv("LODECUT_RERUN_DISABLE") == "1" ||
		command != strings.TrimSpace(command) {
		return ""
	}
	// In PowerShell an allow rule for exactly "npm test" does not cover
	// "npm test 2>&1". In the modes where such rules decide, the pipe could
	// bring a new prompt, and rules given on the command line are not visible.
	if event.Tool == "PowerShell" && event.Mode != "auto" && event.Mode != "bypassPermissions" {
		return ""
	}
	plain := claudeCommand(event.Tool, command)
	if plain != command || strings.HasPrefix(plain, "git ") || searchCommand(plain) || claudeDaemon.MatchString(plain) {
		return ""
	}
	path := claudeScriptPath()
	if event.Tool == "Bash" {
		path = claudeProgramPath()
	}
	if info, err := os.Stat(path); err != nil || !info.Mode().IsRegular() {
		return ""
	}
	key, err := claudeKey(event.Session, event.Tool, event.Cwd, plain)
	if err != nil {
		return ""
	}
	call := " claude-view " + key + " " + claudeRun(event.ToolUse)
	switch {
	case event.Tool == "Bash" && claudeQuotedPath.MatchString(path):
		command = "set -o pipefail; " + command + " 2>&1 | '" + path + "'" + call
	case event.Tool == "PowerShell" && claudePlainPath.MatchString(path) && os.Getenv("CLAUDE_CODE_POWERSHELL_RESPECT_EXECUTION_POLICY") != "1":
		command += " 2>&1 | " + path + strings.TrimPrefix(call, " claude-view")
	default:
		return ""
	}
	if !claudeRulesAgree(event, plain, command) {
		return ""
	}
	// The view runs in another process and has to know what it shows.
	dir, err := entriesDir()
	if err != nil {
		return ""
	}
	label := labelFor(event.Session, event.Tool, event.Cwd, plain)
	held := false
	if withRecallLock(dir, func() error {
		editSaved(dir, func(index savedIndex) {
			held = index.Runs[key].Held
			index.Runs[key] = savedRun{label, time.Now().UnixNano(), held}
		})
		return nil
	}) != nil || held {
		return ""
	}
	return command
}

var claudePipe = regexp.MustCompile(`\| (?:'[^'\r\n]*/lodecut(?:\.exe)?' claude-view|\S*/view\.ps1) (k[0-9a-f]{16}) (r[0-9a-f]{8})$`)

var claudeExitText = regexp.MustCompile(`^Exit code (\d{1,10})(?:\n|$)`)

// A hook after the command knows how it ended. Later runs compare with it.
func claudeEnded(key, run string, code int) {
	last, pass := claudeIndexKeys(key)
	dir, err := entriesDir()
	if err != nil {
		return
	}
	_ = withRecallLock(dir, func() error {
		id := ""
		editSaved(dir, func(index savedIndex) {
			for stored, labels := range index.Outputs {
				for i := range labels {
					if labels[i].Run == run && labels[i].Exit == nil {
						id, labels[i].Exit = stored, &code
					}
				}
			}
		})
		index, err := snapshotReadIndex(dir)
		if err != nil {
			return err
		}
		// A run that started later may already have replaced the entry.
		entry, ours := index[last]
		if ours = ours && entry.Exit == claudePending(run); ours {
			entry.Exit = code
			index[last] = entry
		} else if entry = (snapshotEntry{Stdout: id, Exit: code, Time: time.Now().UnixNano()}); id == "" {
			return nil
		}
		if code == 0 {
			index[pass] = entry
		}
		return snapshotWriteIndex(dir, index)
	})
}

// A test can leave a server running that holds the pipe open, and the shell
// waits for the pipe. Say so, and do not pipe this command again.
func claudeHeld(key string) {
	dir, err := entriesDir()
	if err != nil {
		return
	}
	_ = withRecallLock(dir, func() error {
		editSaved(dir, func(index savedIndex) {
			entry := index.Runs[key]
			entry.Held, entry.Time = true, time.Now().UnixNano()
			index.Runs[key] = entry
		})
		return nil
	})
}

const claudeHeldNotice = "[Lodecut: the command has ended, but something it started still holds the output, so the shell waits for it. Lodecut will not pipe this command again.]\n"

var (
	claudeHeldAfter = 2 * time.Second
	claudeEndedBash = pipelineEnded
	claudeEndedPwsh = shellIdle
)

// The view reads the command's output from a pipe and never stops early: that
// would break the command.
func runClaudeView(args []string, stdin io.Reader, stdout io.Writer) int {
	follows := len(args) == 3 && args[2] == "--status-follows"
	if len(args) != 2 && !follows || !claudeKeyText.MatchString(args[0]) || !claudeRunText.MatchString(args[1]) {
		// Never lose the output of a command that already runs.
		_, _ = io.Copy(stdout, stdin)
		return 0
	}
	key, run := args[0], args[1]
	last, pass := claudeIndexKeys(key)
	if dir, err := entriesDir(); err == nil {
		_ = withRecallLock(dir, func() error {
			producing = readSaved(dir).Runs[key].savedLabel
			return nil
		})
	}
	producingRun = run
	if producing.Tool != "" {
		recallProgram = claudeRecallProgram(producing.Tool)
	} else {
		recallProgram = claudeRecallProgram(map[bool]string{true: "PowerShell", false: "Bash"}[follows])
	}
	// Claude Code stops a command that takes too long. Then the input ends
	// here, and what is held still gets out.
	reader, writer := io.Pipe()
	var stopped atomic.Bool
	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt, syscall.SIGTERM)
	defer signal.Stop(stop)
	go func() {
		if _, ok := <-stop; ok {
			stopped.Store(true)
			_ = writer.Close()
		}
	}()
	go func() {
		_, err := io.Copy(writer, stdin)
		_ = writer.CloseWithError(err)
	}()
	source := &claudeSource{in: reader, code: exitUnknown}
	if follows {
		source.status = []byte("[Lodecut status " + run + " ")
	}
	countsEnabled := !hookObservationDisabled()
	var rawCount *observedReader
	var viewCount *observedWriter
	originalReader := io.Reader(source)
	if countsEnabled {
		rawCount = &observedReader{source: source}
		originalReader = rawCount
		stdout, viewCount = countObserved(stdout, true)
	}
	finished := false
	base := rerunLoad(last, pass)
	base.exit = max(base.exit, exitUnknown)
	stream := newRerunStream(stdout, base.last, base.pass)
	stream.diagnostics = producing.Command != "" && !testCommand(producing.Command)
	remember := func(raw []byte, complete bool) {
		code := source.code
		if code == exitUnknown {
			code = claudePending(run)
		}
		rerunRemember(last, pass, base.found, raw, code, complete)
	}
	// Bash waits for this program only, so the view can end with the command.
	// PowerShell itself waits for the pipe: say so, and do not pipe again.
	var left atomic.Bool
	stopWatching := watchPipe(claudeHeldAfter, map[bool]func() (bool, bool){true: claudeEndedPwsh, false: claudeEndedBash}[follows], func() {
		if follows {
			claudeHeld(key)
			stream.mu.Lock()
			defer stream.mu.Unlock()
			_, _ = io.WriteString(stdout, claudeHeldNotice)
			return
		}
		left.Store(true)
		keepReading(stdin)
		_ = writer.Close()
	})
	defer func() {
		stopWatching()
		if left.Load() {
			_, _ = io.WriteString(stdout, childWaitNotice)
		}
		if countsEnabled {
			observePipe("claude", producing.Session, run, producing.Folder, producing.Command, rawCount.n, viewCount.bytes(), finished && rawCount.eof && !rawCount.bad && completeCounts(viewCount) && !left.Load(), source.code, source.code >= 0)
		}
	}()
	input := originalReader
	if !stream.compare {
		tap := &rerunTap{}
		err := filterHeld(io.TeeReader(input, tap), stdout, "--terminal-tests", func() bool { return source.code == 0 }, 500*time.Millisecond, time.Second)
		if !stopped.Load() {
			remember(tap.raw, !left.Load() && !tap.over && err == nil)
			finished = err == nil
			return 0
		}
		return 143
	}
	done := make(chan struct{})
	progressEnded := make(chan struct{})
	go func() {
		defer close(progressEnded)
		ticker := time.NewTicker(rerunQuiet / 4)
		defer ticker.Stop()
		for {
			select {
			case now := <-ticker.C:
				stream.progress(now)
			case <-done:
				return
			}
		}
	}()
	_, copyErr := io.Copy(stream, input)
	close(done)
	<-progressEnded
	if stopped.Load() {
		stream.finish(exitStopped, base)
		return 143
	}
	if left.Load() || copyErr != nil {
		stream.giveBack()
	}
	stream.finish(source.code, base)
	remember(stream.raw, !left.Load() && copyErr == nil && (!stream.gaveBack || stream.whole))
	finished = copyErr == nil
	return 0
}

// claudeSource reads the output. In PowerShell the last line is the command's
// status, which view.ps1 adds and nobody should see.
type claudeSource struct {
	in     io.Reader
	status []byte
	code   int
	held   []byte // may be the start of the status line
	ready  []byte
	err    error
	begun  bool
}

func (s *claudeSource) Read(p []byte) (int, error) {
	if s.status == nil {
		return s.in.Read(p)
	}
	for len(s.ready) == 0 && s.err == nil {
		data := make([]byte, 32*1024)
		n, err := s.in.Read(data)
		s.held = append(s.held, data[:n]...)
		if !s.begun && len(s.held) >= 3 || err != nil {
			// Windows PowerShell 5.1 can start a pipe with a byte order mark.
			if !s.begun {
				s.held = bytes.TrimPrefix(s.held, []byte{0xef, 0xbb, 0xbf})
			}
			s.begun = true
		}
		if !s.begun {
			continue
		}
		if s.err = err; err != nil {
			if at := bytes.LastIndex(s.held, s.status); at >= 0 && (at == 0 || s.held[at-1] == '\n') {
				if text, _, ok := bytes.Cut(s.held[at+len(s.status):], []byte("]")); ok {
					if code, err := strconv.Atoi(string(text)); err == nil {
						s.code, s.held = code, s.held[:at]
					}
				}
			}
			s.ready, s.held = s.held, nil
			break
		}
		// Hold back only a line that can still turn out to be the status.
		line := bytes.LastIndexByte(bytes.TrimRight(s.held, "\r\n"), '\n') + 1
		if tail := s.held[line:]; bytes.HasPrefix(tail, s.status) || bytes.HasPrefix(s.status, tail) {
			s.ready, s.held = s.held[:line:line], append([]byte(nil), tail...)
		} else {
			s.ready, s.held = s.held, nil
		}
	}
	if len(s.ready) > 0 {
		n := copy(p, s.ready)
		s.ready = s.ready[n:]
		return n, nil
	}
	if errors.Is(s.err, io.EOF) {
		return 0, io.EOF
	}
	return 0, s.err
}
