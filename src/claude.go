package main

import (
	"bytes"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
)

// Claude Code adapter.
//
// The Codex hook wraps a command before it runs. In Claude Code that would
// hide the command from permission rules, so a rule that denies "npm test"
// would stop matching. Here the command keeps its text, and its output is
// shortened in one of two ways:
//
//   - claude_view.go adds a pipe after a plain test or build command. This is
//     the only way to shorten a run that fails.
//   - The PostToolUse hook below replaces the output of everything else that
//     succeeded: searches, Git history and commands after "cd FOLDER &&".

// A stored view names its recall command in the syntax of the tool that ran.
func claudeRecallProgram(tool string) func() string {
	exe := filepath.Join(appDir(), programName())
	if plain := filepath.ToSlash(exe); tool == "PowerShell" && claudePlainPath.MatchString(plain) {
		return func() string { return plain }
	} else if tool == "PowerShell" {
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

// code is the exit status of a run that has ended, 0 in Claude Code's case.
func claudeView(command, key, passKey string, raw []byte, code int) []byte {
	if deliveredBefore() {
		return raw
	}
	switch {
	case !strings.HasPrefix(command, "git ") && !searchCommand(command):
		base := rerunLoad(key, passKey)
		var out bytes.Buffer
		stream := newRerunStream(&out, base.last, base.pass)
		stream.diagnostics = !testCommand(command)
		_, _ = stream.Write(raw)
		stream.finish(code, base)
		rerunRemember(key, passKey, base.found, raw, code, !stream.gaveBack)
		if bytes.Contains(out.Bytes(), []byte("[full output: ")) && estimatedTokens(out.Bytes()) < estimatedTokens(raw) {
			return out.Bytes()
		}
		// Nothing was hidden. A first run can still have repeats to fold.
		if folded := compactGuarded(raw, 0, isDocument); len(folded) < len(raw) {
			return folded
		}
		return raw
	case strings.HasPrefix(command, "git "):
		if !eligibleNative(raw) || hasFoldMarkers(raw) {
			return raw
		}
		return publishIfUseful(raw, 0, gitLogView(raw))
	}
	return compactSearch(raw, 0)
}

func handleClaudeHook(in io.Reader, out io.Writer) {
	var event claudeEventInput
	if recallDisabled() || os.Getenv("LODECUT_DISABLE") == "1" {
		return
	}
	data := boundedHookInput(in, "claude")
	if data == nil {
		return
	}
	if json.Unmarshal(data, &event) != nil {
		recordHookDiagnostic("claude", "hook_input_invalid")
		return
	}
	shell := event.Tool == "Bash" || event.Tool == "PowerShell"
	switch {
	case event.Event == "SessionStart" && event.Source == "compact":
		remindSaved(event.Session, out)
	case event.Event == "PreToolUse" && shell && !otherAgent(data):
		if command := claudePiped(event); command != "" {
			// Every other field of the call stays. Without a decision here,
			// Claude Code decides on the new text as it does on any command.
			event.Input["command"] = encodeRaw(command)
			claudeAnswer(out, map[string]any{"hookEventName": "PreToolUse", "updatedInput": event.Input})
		}
	case event.Event == "PostToolUse" && shell && !event.background():
		claudeFinished(event, out)
	case event.Event == "PostToolUseFailure" && shell && !event.Stopped:
		piped, exit := claudePipe.FindStringSubmatch(event.command()), claudeExitText.FindStringSubmatch(event.Error)
		if piped != nil && exit != nil {
			code, _ := strconv.Atoi(exit[1])
			claudeEnded(piped[1], piped[2], code)
			observePipeOutcome(event, piped[2], code)
			writeDisplayReply(out, nil, pipeResultDisplay(event.Session, piped[2]))
		} else if piped == nil && !ownCommand.MatchString(event.command()) {
			code, known := 0, false
			if exit != nil {
				code, _ = strconv.Atoi(exit[1])
				known = true
			}
			observeAgentView("claude", event.Session, event.ToolUse, event.Cwd, event.command(), []byte(event.Error), nil, code, known, true)
			claudeDisplayAnswer(out, nil, int64(len(event.Error)), int64(len(event.Error)), known)
		}
	}
}

func claudeAnswer(out io.Writer, reply map[string]any) {
	encoder := json.NewEncoder(out)
	encoder.SetEscapeHTML(false)
	_ = encoder.Encode(map[string]any{"hookSpecificOutput": reply})
}

// Any other command: JSON, search results, logs and exact repeats.
func claudeEveryday(event claudeEventInput, response map[string]json.RawMessage, raw []byte, out io.Writer) {
	command := event.command()
	key, err := claudeKey(event.Session, event.Tool, event.Cwd, command)
	if err != nil {
		return
	}
	session := event.Session
	if event.Agent != "" {
		session = "" // a subagent does not see what the others saw
	}
	recallProgram = claudeRecallProgram(event.Tool)
	producing = labelFor(event.Session, event.Tool, event.Cwd, command)
	var view []byte
	reason := ""
	if claudeCompound(command) {
		view, reason = compoundViewReason(session, key, command, raw)
	} else {
		view = everyday(session, key, command, raw)
	}
	observeAgentViewPolicy("claude", event.Session, event.ToolUse, event.Cwd, command, raw, view, 0, true, reason)
	if !bytes.Equal(view, raw) {
		response["stdout"], _ = json.Marshal(string(view))
		claudeDisplayAnswer(out, map[string]any{"hookEventName": "PostToolUse", "updatedToolOutput": response}, int64(len(raw)), int64(len(view)), true)
		pruneRecall()
	} else if !ownCommand.MatchString(event.command()) {
		claudeDisplayAnswer(out, nil, int64(len(raw)), int64(len(raw)), true)
	}
}

func claudeFinished(event claudeEventInput, out io.Writer) {
	// Keep every field of the result and change only the text. Claude Code
	// ignores a replacement whose shape differs from the original.
	response := map[string]json.RawMessage{}
	var stdout, stderr string
	if json.Unmarshal(event.Response, &response) != nil || json.Unmarshal(response["stdout"], &stdout) != nil ||
		json.Unmarshal(response["stderr"], &stderr) != nil {
		return
	}
	set := func(field string) bool {
		value := string(response[field])
		return value != "" && value != "false" && value != "null"
	}
	if set("interrupted") || set("isImage") || set("backgroundTaskId") {
		return
	}
	// Recovery and already-processed wrapper output must never be compressed or
	// credited again. Preserve the special native pipe outcome route below.
	if ownCommand.MatchString(event.command()) && claudePipe.FindStringSubmatch(event.command()) == nil {
		return
	}
	// A host-owned persisted preview is not the complete original stream.
	// Never open the host path or replace its preview with a different file.
	// Existing pipe receipts still describe their own actual pre-host stream.
	if set("persistedOutputPath") && claudePipe.FindStringSubmatch(event.command()) == nil {
		code, known := 0, true
		if value := string(response["exitCode"]); value != "" {
			var err error
			code, err = strconv.Atoi(value)
			known = err == nil
		}
		observePortableResult("claude", event.Session, event.ToolUse, event.Cwd, event.command(), "host", 0, 0, false, code, known)
		claudeDisplayAnswer(out, nil, 0, 0, false)
		return
	}
	if value := string(response["exitCode"]); value != "" && value != "0" {
		code, err := strconv.Atoi(value)
		observeAgentView("claude", event.Session, event.ToolUse, event.Cwd, event.command(), []byte(stdout+stderr), nil, code, err == nil)
		claudeDisplayAnswer(out, nil, int64(len(stdout)+len(stderr)), int64(len(stdout)+len(stderr)), err == nil)
		return
	}
	if piped := claudePipe.FindStringSubmatch(event.command()); piped != nil {
		claudeEnded(piped[1], piped[2], 0) // already shortened
		observePipeOutcome(event, piped[2], 0)
		writeDisplayReply(out, nil, pipeResultDisplay(event.Session, piped[2]))
		return
	}
	if stderr != "" || !filepath.IsAbs(event.Cwd) || strings.HasSuffix(strings.ToLower(strings.TrimSpace(event.command())), "# raw") || (claudeCompound(event.command()) && (set("gitOperation") || set("bashEditDiff"))) {
		reason := ""
		if claudeCompound(event.command()) {
			switch {
			case stderr != "":
				reason = "compound_stderr"
			case !filepath.IsAbs(event.Cwd):
				reason = "missing_scope"
			case strings.HasSuffix(strings.ToLower(strings.TrimSpace(event.command())), "# raw"):
				reason = "raw_optout"
			default:
				reason = "compound_host_edit"
			}
		}
		observeAgentViewPolicy("claude", event.Session, event.ToolUse, event.Cwd, event.command(), []byte(stdout+stderr), nil, 0, true, reason)
		if !ownCommand.MatchString(event.command()) {
			claudeDisplayAnswer(out, nil, int64(len(stdout)+len(stderr)), int64(len(stdout)+len(stderr)), true)
		}
		return
	}
	handledCall = callID(event.Session, event.ToolUse)
	command := claudeCommand(event.Tool, event.command())
	if command == "" {
		claudeEveryday(event, response, []byte(stdout), out)
		return
	}
	// Only the very same command in the same folder and session is compared.
	folder, _ := claudeFolder(event.Tool, event.Cwd, event.command())
	if folder == "" {
		return
	}
	key, err := claudeKey(event.Session, event.Tool, folder, command)
	if err != nil {
		return
	}
	last, pass := claudeIndexKeys(key)
	recallProgram = claudeRecallProgram(event.Tool)
	producing = labelFor(event.Session, event.Tool, folder, command)
	raw := []byte(stdout)
	view := claudeView(command, last, pass, raw, 0)
	observeAgentView("claude", event.Session, event.ToolUse, folder, event.command(), raw, view, 0, true)
	if !bytes.Equal(view, raw) {
		response["stdout"], _ = json.Marshal(string(view))
		claudeDisplayAnswer(out, map[string]any{"hookEventName": "PostToolUse", "updatedToolOutput": response}, int64(len(raw)), int64(len(view)), true)
		pruneRecall()
	} else if !ownCommand.MatchString(event.command()) {
		claudeDisplayAnswer(out, nil, int64(len(raw)), int64(len(raw)), true)
	}
}
