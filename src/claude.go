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
	exe := filepath.Join(appDir(), "rtk-codex.exe")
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
	var event claudeEventInput
	data, err := io.ReadAll(io.LimitReader(in, 2*filterLimit+1))
	if err != nil || len(data) > 2*filterLimit || json.Unmarshal(data, &event) != nil || recallDisabled() {
		return
	}
	shell := event.Tool == "Bash" || event.Tool == "PowerShell"
	switch {
	case event.Event == "SessionStart" && event.Source == "compact":
		remindSaved(event.Session, out)
	case event.Event == "PreToolUse" && shell:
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
		}
	}
}

func claudeAnswer(out io.Writer, reply map[string]any) {
	encoder := json.NewEncoder(out)
	encoder.SetEscapeHTML(false)
	_ = encoder.Encode(map[string]any{"hookSpecificOutput": reply})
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
	if value := string(response["exitCode"]); value != "" && value != "0" {
		return
	}
	if piped := claudePipe.FindStringSubmatch(event.command()); piped != nil {
		claudeEnded(piped[1], piped[2], 0) // already shortened
		return
	}
	// A result over Claude Code's own limit reaches the hook cut short, and
	// Claude gets a short preview and a file instead of the text.
	if stderr != "" || set("persistedOutputPath") {
		return
	}
	command := claudeCommand(event.Tool, event.command())
	if command == "" || !filepath.IsAbs(event.Cwd) {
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
	view, notice := claudeView(command, last, pass, raw)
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
		claudeAnswer(out, reply)
	}
}
