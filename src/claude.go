package main

import (
	"bytes"
	"encoding/json"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
)

// Claude Code adapter.
//
// The Codex hook rewrites a command before it runs. In Claude Code that would
// change the text that permission rules are matched against, so a rule that
// denies "npm test" would stop matching. This adapter therefore never touches
// a command. It is a PostToolUse hook: Claude Code runs the command exactly as
// written, with its own prompts, timeout and sandbox, and the hook may then
// replace the output that Claude reads.
//
// Claude Code does not let a hook replace the output of a failing command, so
// failing runs always arrive in full.

// A stored view names its recall command in the syntax of the tool that ran.
func claudeRecallProgram(tool string) func() string {
	exe := filepath.Join(appDir(), "rtk-codex.exe")
	if tool == "PowerShell" {
		return func() string { return "& " + quote(exe) }
	}
	// Git Bash, macOS and Linux
	return func() string { return "'" + strings.ReplaceAll(filepath.ToSlash(exe), "'", `'\''`) + "'" }
}

var claudeDirectory = regexp.MustCompile(`^cd (?:[A-Za-z0-9_./:\\~-]+|"[^"$` + "`" + `\r\n]*"|'[^'\r\n]*') && `)

// Claude often writes "cd FOLDER && npm test". Take the folder from the command
// and the rest as what ran there, so that it compares with a plain "npm test"
// in that folder. The hook reports the folder after the command, unless Claude
// Code moved the shell back. Where that leaves a doubt, answer "".
func claudeFolder(tool, cwd, command string) (folder, rest string) {
	command = strings.TrimSpace(command)
	change := claudeDirectory.FindString(command)
	if change == "" {
		return cwd, command
	}
	rest = command[len(change):]
	folder = strings.Trim(strings.TrimSuffix(strings.TrimPrefix(change, "cd "), " && "), `"'`)
	if home, err := os.UserHomeDir(); err == nil && (folder == "~" || strings.HasPrefix(folder, "~/")) {
		folder = home + folder[1:]
	}
	if tool == "Bash" && runtime.GOOS == "windows" && gitBashDrive.MatchString(folder) {
		folder = folder[1:2] + ":" + folder[2:]
	}
	if !filepath.IsAbs(folder) {
		clean := filepath.Clean(folder)
		if strings.HasPrefix(clean, "..") || clean == "." {
			return "", rest
		}
		folder = filepath.Join(cwd, clean)
		if strings.HasSuffix(cwd, string(filepath.Separator)+clean) {
			if _, err := os.Stat(folder); err == nil {
				return "", rest // app/app: either could be meant
			}
			return cwd, rest
		}
	}
	if info, err := os.Stat(folder); err != nil || !info.IsDir() {
		return "", rest
	}
	return folder, rest
}

var gitBashDrive = regexp.MustCompile(`^/[A-Za-z]/`)

// The command whose output this is, or "" when the output is not one plain
// supported command. A pipe or "|| true" hides the status of the tests, and
// the output would then be recorded as a passing run.
func claudeCommand(tool, command string) string {
	command = strings.TrimSpace(command)
	command = command[len(claudeDirectory.FindString(command)):]
	command = strings.TrimSuffix(command, " 2>&1")
	// In Bash a backslash can end or extend a quoted string, so the command
	// may not be the one it looks like.
	if tool == "Bash" && strings.Contains(command, `\`) || len(command) > 2048 || privateCommand.MatchString(command) {
		return ""
	}
	if covered, _ := targetedCommand(command); covered || !strings.ContainsAny(command, "\r\n\t$%#;{}()=*!|&<>`") && job(command) ||
		matches("git log(?: (?:-[0-9]{1,4}|-n [0-9]{1,4}))?", command) || searchCommand(command) {
		return command
	}
	return ""
}

func claudeView(command, key, passKey string, raw []byte) (view, notice []byte) {
	switch {
	case !strings.HasPrefix(command, "git ") && !searchCommand(command):
		base := rerunLoad(key, passKey)
		var out bytes.Buffer
		stream := newRerunStream(&out, base.last, base.pass)
		stream.diagnostics = !testCommand(command)
		_, _ = stream.Write(raw)
		stream.finish(0, base)
		id := rerunRemember(key, passKey, base.found, raw, 0, !stream.gaveBack)
		if bytes.Contains(out.Bytes(), []byte("[full output: ")) {
			return out.Bytes(), nil
		}
		// Nothing was hidden. A first run can still have repeats to fold.
		if folded := compactGuarded(raw, 0, isDocument); len(folded) < len(raw) {
			return folded, nil
		}
		return raw, rerunNotice(nil, id)
	case strings.HasPrefix(command, "git "):
		if !eligibleNative(raw) || hasFoldMarkers(raw) {
			return raw, nil
		}
		return publishIfUseful(raw, 0, gitLogView(raw)), nil
	case searchCommand(command):
		return compactSearch(raw, 0), nil
	}
	return compactLive(raw, 0), nil
}

func handleClaudeHook(in io.Reader, out io.Writer) {
	var event struct {
		Event   string `json:"hook_event_name"`
		Tool    string `json:"tool_name"`
		Session string `json:"session_id"`
		Cwd     string `json:"cwd"`
		Input   struct {
			Command    string `json:"command"`
			Background bool   `json:"run_in_background"`
		} `json:"tool_input"`
		Response json.RawMessage `json:"tool_response"`
	}
	data, err := io.ReadAll(io.LimitReader(in, 2*filterLimit+1))
	if err != nil || len(data) > 2*filterLimit || json.Unmarshal(data, &event) != nil || event.Event != "PostToolUse" ||
		event.Tool != "Bash" && event.Tool != "PowerShell" || event.Input.Background || recallDisabled() {
		return
	}
	// Keep every field of the result and change only the text. Claude Code
	// ignores a replacement whose shape differs from the original.
	response := map[string]json.RawMessage{}
	var stdout, stderr string
	if json.Unmarshal(event.Response, &response) != nil || json.Unmarshal(response["stdout"], &stdout) != nil ||
		json.Unmarshal(response["stderr"], &stderr) != nil || stderr != "" {
		return
	}
	for _, field := range []string{"interrupted", "isImage", "persistedOutputPath", "backgroundTaskId"} {
		// A result over Claude Code's own limit reaches the hook cut short, and
		// Claude gets a short preview and a file instead of the text.
		if value := string(response[field]); value != "" && value != "false" && value != "null" {
			return
		}
	}
	if value := string(response["exitCode"]); value != "" && value != "0" {
		return
	}
	command := claudeCommand(event.Tool, event.Input.Command)
	if command == "" || !filepath.IsAbs(event.Cwd) {
		return
	}
	// Only the very same command in the same folder and session is compared.
	folder, rest := claudeFolder(event.Tool, event.Cwd, event.Input.Command)
	if folder == "" {
		return
	}
	run := &exec.Cmd{Path: event.Tool, Args: []string{rest}, Dir: folder}
	key, err := snapshotKey("rerun:"+event.Session, run)
	passKey, passErr := snapshotKey("rerun-pass:"+event.Session, run)
	if err != nil || passErr != nil {
		return
	}
	recallProgram = claudeRecallProgram(event.Tool)
	raw := []byte(stdout)
	view, notice := claudeView(command, key, passKey, raw)
	reply := map[string]any{"hookEventName": "PostToolUse"}
	if !bytes.Equal(view, raw) {
		response["stdout"], _ = json.Marshal(string(view))
		reply["updatedToolOutput"] = response
		pruneRecall()
	}
	if len(notice) > 0 {
		reply["additionalContext"] = strings.TrimSpace(string(notice))
	}
	if len(reply) > 1 {
		encoder := json.NewEncoder(out)
		encoder.SetEscapeHTML(false)
		_ = encoder.Encode(map[string]any{"hookSpecificOutput": reply})
	}
}
