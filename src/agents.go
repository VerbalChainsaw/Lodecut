package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
)

// Agents whose hooks can replace a command's output after it has ended: Gemini
// CLI, Qwen Code, GitHub Copilot (command line, app and VS Code share one
// harness) and OpenCode, and Codex for commands that its own hook leaves alone.
// The command itself is never touched, so permission rules see what they always
// saw. Each agent only differs in how it words a result.

type agentRun struct {
	// The agent does not say when it drops earlier results from the
	// conversation. Gemini CLI announces that before every single request.
	forgets bool

	shell   string // "Bash", "PowerShell" or "cmd", for the recall command
	session string
	agent   string // set for a subagent
	folder  string
	command string
	output  string
	code    int
	known   bool // the exit status was reported
}

// Cursor and Grok Build load the hooks of Claude Code's settings by themselves
// and call their own shell "Bash", also where it is PowerShell. A rewritten
// command could then be wrong for the shell it runs in.
func otherAgent(event []byte) bool {
	for _, name := range []string{"CURSOR_VERSION", "CURSOR_PROJECT_DIR", "GROK_PROJECT_DIR"} {
		if os.Getenv(name) != "" {
			return true
		}
	}
	var known struct {
		Cursor json.RawMessage `json:"cursor_version"`
		Mode   string          `json:"permission_mode"`
	}
	return json.Unmarshal(event, &known) != nil || known.Cursor != nil || known.Mode == ""
}

func agentRecallProgram(shell string) func() string {
	program := claudeRecallProgram(shell)
	if shell == "cmd" {
		program = func() string { return `"` + filepath.Join(appDir(), programName()) + `"` }
	}
	app := metricsCallerApp
	if validMetricsApp(app) && app != "codex" && app != "claude" {
		return func() string { return program() + " --host " + app }
	}
	return program
}

// A command that Lodecut wrapped or that reads its store is finished already.
var ownCommand = regexp.MustCompile(`(?i)(?:lodecut(?:\.exe)?|rtk-codex\.exe)|(?:lodecut|rtk)-output[\\/]|[\\/](?:auto|view)\.ps1\b`)

// The shorter text for one ended command, or "" to leave it.
func (r agentRun) view() string {
	if r.command == "" || r.session == "" || !filepath.IsAbs(r.folder) || recallDisabled() || ownCommand.MatchString(r.command) {
		return ""
	}
	tool := r.shell
	if tool == "cmd" {
		tool = "PowerShell"
	}
	raw := []byte(r.output)
	if len(raw) > 0 && raw[len(raw)-1] != '\n' {
		raw = append(raw, '\n') // most agents cut the last line end off
	}
	command, folder := "", r.folder
	if r.known {
		if command = claudeCommand(tool, r.command); command != "" {
			folder, _ = claudeFolder(tool, r.folder, r.command)
		}
	}
	recallProgram = agentRecallProgram(r.shell)
	var view []byte
	if command == "" || folder == "" {
		seen := r.command
		if r.known {
			seen += fmt.Sprintf("\n(exit %d)", r.code) // another result is not the same
		}
		key, err := claudeKey(r.session+r.agent, tool, r.folder, seen)
		if err != nil {
			return ""
		}
		session := r.session
		if r.agent != "" || r.forgets {
			session = ""
		}
		producing = labelFor(r.session, r.shell, r.folder, r.command)
		view = everyday(session, key, r.command, raw)
	} else {
		if r.code != 0 && (strings.HasPrefix(command, "git ") || searchCommand(command)) {
			return ""
		}
		key, err := claudeKey(r.session+r.agent, tool, folder, command)
		if err != nil {
			return ""
		}
		last, pass := claudeIndexKeys(key)
		producing = labelFor(r.session, r.shell, folder, command)
		view = claudeView(command, last, pass, raw, r.code)
	}
	if bytes.Equal(view, raw) {
		return ""
	}
	pruneRecall()
	return string(view)
}

// A result that the agent cut and saved. The hook names the file, and what the
// agent shows of it has to be in there.
func (r agentRun) tooLarge(path, shown string) string {
	if !filepath.IsAbs(path) || recallDisabled() || ownCommand.MatchString(r.command) {
		return ""
	}
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() || info.Size() > filterLimit {
		return ""
	}
	raw, err := os.ReadFile(path)
	if end := shown[len(shown)-min(len(shown), 200):]; err != nil || !strings.Contains(shown, path) || !bytes.Contains(raw, []byte(strings.TrimSpace(end))) {
		return ""
	}
	recallProgram = agentRecallProgram(r.shell)
	producing = labelFor(r.session, r.shell, r.folder, r.command)
	view := oversized(r.command, raw)
	if view != nil {
		pruneRecall()
	}
	return string(view)
}

// Gemini CLI and Qwen Code wrap the output in lines of their own. They stay.
// A program can print such lines too, so only the last ones, once each and in
// the agent's order, are the agent's. An error text belongs to the output.
var (
	geminiResult  = regexp.MustCompile(`(?s)^((?:<untrusted_context>\n)?(?:Command: [^\n]*\n)?(?:Directory: [^\n]*\n)?Output(?: \(stdout and stderr combined\))?: )(.*?)((?:\n(?:Error|Execution Error): \(none\))?(?:\nExit Code: [^\n]*)?(?:\nSignal: [^\n]*)?(?:\nBackground PIDs: [^\n]*)?(?:\nProcess Group PGID: [^\n]*)?(?:\n</untrusted_context>)?\n?)$`)
	geminiExit    = regexp.MustCompile(`^(?:\n[^\n]*\(none\))?\nExit Code: (\d+)`)
	copilotResult = regexp.MustCompile(`(?s)^(.*?)(\n?<shellId: \S+ completed with exit code (\d+)>\s*)$`)
)

func geminiParts(text string) (before, output, after string, code int, ok bool) {
	parts := geminiResult.FindStringSubmatch(text)
	if parts == nil || strings.Contains(parts[3], "\nSignal: ") && !strings.Contains(parts[3], "\nSignal: (none)") {
		return "", "", "", 0, false
	}
	if exit := geminiExit.FindStringSubmatch(parts[3]); exit != nil {
		code, _ = strconv.Atoi(exit[1])
	}
	if own := "\nExit Code: 0"; strings.HasPrefix(parts[3], own) && !strings.Contains(parts[3], "(none)") {
		// The versions without "(none)" do not report a 0. A program did.
		parts[2], parts[3] = parts[2]+own, parts[3][len(own):]
	}
	return parts[1], parts[2], parts[3], code, true
}

// The shell that Gemini CLI and Qwen Code use, by their own rules.
func agentShell(name string) string {
	if runtime.GOOS != "windows" {
		return "Bash"
	}
	system := strings.ToLower(os.Getenv("ComSpec"))
	power := strings.HasSuffix(system, "powershell.exe") || strings.HasSuffix(system, "pwsh.exe")
	if name == "qwen" && !power {
		if at := os.Getenv("MSYSTEM"); strings.HasPrefix(at, "MINGW") || strings.HasPrefix(at, "MSYS") {
			return "Bash"
		}
		return "cmd"
	}
	return "PowerShell"
}

func handleAgentHook(name string, in io.Reader, out io.Writer) {
	if os.Getenv("LODECUT_DISABLE") == "1" {
		return
	}
	prior := metricsCallerApp
	metricsCallerApp = name
	defer func() { metricsCallerApp = prior }()
	data, err := io.ReadAll(io.LimitReader(in, 2*filterLimit+1))
	if err != nil || len(data) > 2*filterLimit {
		return
	}
	data = bytes.TrimPrefix(data, []byte{0xef, 0xbb, 0xbf})
	answer := func(value any) {
		encoder := json.NewEncoder(out)
		encoder.SetEscapeHTML(false)
		_ = encoder.Encode(value)
	}
	switch name {
	case "pi", "omp":
		piFinished(name, data, out)
	case "gemini", "qwen":
		var event struct {
			claudeEventInput
			Response struct {
				Text json.RawMessage `json:"llmContent"`
			} `json:"tool_response"`
		}
		if json.Unmarshal(data, &event) != nil {
			return
		}
		switch event.Event {
		case "SessionStart":
			if event.Source == "compact" {
				remindSaved(event.Session, out)
			}
			return
		case "AfterTool", "PostToolUse", "PostToolUseFailure":
		default:
			return
		}
		var text string
		if event.Event == "PostToolUseFailure" {
			text = event.Error
		} else if json.Unmarshal(event.Response.Text, &text) != nil {
			return
		}
		if event.Tool != "run_shell_command" || background(event.Input["is_background"]) {
			return
		}
		before, output, after, code, ok := geminiParts(text)
		if !ok {
			observeAgentView(name, event.Session, event.ToolUse, event.Cwd, event.command(), []byte(text), nil, 0, false, event.Event == "PostToolUseFailure")
			return
		}
		folder := event.Cwd
		for _, field := range []string{"dir_path", "directory"} {
			var where string
			if json.Unmarshal(event.Input[field], &where) == nil && where != "" {
				if folder = where; !filepath.IsAbs(where) {
					folder = filepath.Join(event.Cwd, where)
				}
			}
		}
		handledCall = callID(event.Session, event.ToolUse)
		view := agentRun{name == "gemini", agentShell(name), event.Session, event.Agent, folder, event.command(), output, code, true}.view()
		var shown []byte
		if view != "" && event.Event != "PostToolUseFailure" {
			shown = []byte(before + strings.TrimRight(view, "\n") + after)
		}
		observeAgentView(name, event.Session, event.ToolUse, folder, event.command(), []byte(text), shown, code, true)
		switch {
		case view == "" || event.Event == "PostToolUseFailure": // only recorded for the next run
		case name == "gemini":
			answer(map[string]string{"decision": "deny", "reason": before + strings.TrimRight(view, "\n") + after})
		default:
			answer(map[string]any{"hookSpecificOutput": map[string]any{"hookEventName": "PostToolUse",
				"updatedToolOutput": map[string]string{"llmContent": before + strings.TrimRight(view, "\n") + after}}})
		}
	case "copilot":
		var event struct {
			Session string                     `json:"sessionId"`
			Cwd     string                     `json:"cwd"`
			Tool    string                     `json:"toolName"`
			Args    map[string]json.RawMessage `json:"toolArgs"`
			Result  map[string]json.RawMessage `json:"toolResult"`
			Trigger string                     `json:"trigger"`
			Error   string                     `json:"error"`
		}
		if json.Unmarshal(data, &event) != nil {
			return
		}
		if event.Trigger != "" && event.Tool == "" {
			forgetShown(event.Session)
			return
		}
		shell := map[string]string{"bash": "Bash", "powershell": "PowerShell"}[event.Tool]
		var text, command string
		if shell == "" || json.Unmarshal(event.Args["command"], &command) != nil {
			return
		}
		if event.Error != "" {
			observeAgentView(name, event.Session, "", event.Cwd, command, []byte(event.Error), nil, 0, false, true)
			return
		}
		if json.Unmarshal(event.Result["textResultForLlm"], &text) != nil {
			return
		}
		parts := copilotResult.FindStringSubmatch(text)
		if parts == nil {
			observeAgentView(name, event.Session, "", event.Cwd, command, []byte(text), nil, 0, false)
			return // still running, or another form
		}
		code, _ := strconv.Atoi(parts[3])
		view := (agentRun{false, shell, event.Session, "", event.Cwd, command, parts[1], code, true}).view()
		var shown []byte
		if view != "" {
			shown = []byte(strings.TrimRight(view, "\n") + "\n" + strings.TrimLeft(parts[2], "\n"))
			event.Result["textResultForLlm"] = encodeRaw(string(shown))
			answer(map[string]any{"modifiedResult": event.Result})
		}
		observeAgentView(name, event.Session, "", event.Cwd, command, []byte(text), shown, code, true)
	case "opencode":
		var event struct {
			Event   string `json:"event"`
			Session string `json:"session"`
			Folder  string `json:"folder"`
			Command string `json:"command"`
			Output  string `json:"output"`
			Exit    *int   `json:"exit"`
			File    string `json:"file"` // the complete text of a result that OpenCode cut
			Call    string `json:"call"`
		}
		if json.Unmarshal(data, &event) != nil {
			return
		}
		if event.Event == "compact" {
			forgetShown(event.Session)
			return
		}
		run := agentRun{shell: "Bash", session: event.Session, folder: event.Folder, command: event.Command, output: event.Output}
		if runtime.GOOS == "windows" {
			run.shell = "cmd" // its default, and the quoted form also works in Bash
		}
		if event.Exit != nil {
			run.code, run.known = *event.Exit, true
		}
		view := ""
		if event.File != "" {
			view = run.tooLarge(event.File, event.Output)
		} else {
			view = run.view()
		}
		if view != "" {
			answer(map[string]string{"output": view})
		}
		observeAgentView(name, event.Session, event.Call, event.Folder, event.Command, []byte(event.Output), []byte(view), run.code, run.known)
	}
}

func background(value json.RawMessage) bool {
	return len(value) > 0 && string(value) != "false" && string(value) != "null"
}

// Codex shows only the start and the end of a long result, and the hook gets no
// more. When the command did nothing but print one file, the rest is there.
var (
	codexCut  = regexp.MustCompile(`^Warning: truncated output \([^\n]*\)\nTotal output lines: \d+\n\n`)
	printFile = regexp.MustCompile(`(?i)^(?:cat|type|gc|get-content)(?: -raw| -path| -literalpath)* (?:"([^"$` + "`" + `*?]+)"|'([^'*?]+)'|([^\s"'$` + "`" + `*?;|&<>(){}\[\],-][^\s"'$` + "`" + `*?;|&<>(){}\[\],]*))(?: -raw)?$`)
)

func printedFile(command, folder, start string) []byte {
	match := printFile.FindStringSubmatch(strings.TrimSpace(command))
	if match == nil {
		return nil
	}
	path := match[1] + match[2] + match[3]
	if !filepath.IsAbs(path) {
		path = filepath.Join(folder, path)
	}
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() || info.Size() > filterLimit {
		return nil
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	// It must be the very text that Codex printed.
	line := func(text []byte) []byte { return bytes.ReplaceAll(text, []byte("\r\n"), []byte("\n")) }
	head := line([]byte(start[:min(len(start), 1000)]))
	if len(head) < 500 || !bytes.HasPrefix(line(raw), head) {
		return nil
	}
	return raw
}

// Codex reports a result without its exit status, and what a hook puts in its
// place is all the model gets.
const codexNoStatus = "[Lodecut: Codex does not tell a hook the exit status of this command.]\n"

func codexFinished(data []byte, out io.Writer) {
	var event struct {
		Session  string `json:"session_id"`
		Agent    string `json:"agent_id"`
		ToolUse  string `json:"tool_use_id"`
		Cwd      string `json:"cwd"`
		Tool     string `json:"tool_name"`
		Response string `json:"tool_response"`
		Input    struct {
			Command string `json:"command"`
		} `json:"tool_input"`
	}
	if json.Unmarshal(data, &event) != nil || event.Tool != "Bash" {
		return
	}
	handledCall = callID(event.Session, event.ToolUse)
	shell := "PowerShell"
	if runtime.GOOS != "windows" {
		shell = "Bash"
	}
	if cut := codexCut.FindStringIndex(event.Response); cut != nil {
		raw := printedFile(event.Input.Command, event.Cwd, event.Response[cut[1]:])
		if raw == nil || recallDisabled() || ownCommand.MatchString(event.Input.Command) {
			observeAgentView("codex", event.Session, event.ToolUse, event.Cwd, event.Input.Command, []byte(event.Response), nil, 0, false)
			return
		}
		recallProgram = agentRecallProgram(shell)
		producing = labelFor(event.Session, shell, event.Cwd, event.Input.Command)
		view := oversized(event.Input.Command, raw)
		if view != nil {
			pruneRecall()
			_ = json.NewEncoder(out).Encode(map[string]string{"decision": "block", "reason": string(view)})
		}
		observeAgentView("codex", event.Session, event.ToolUse, event.Cwd, event.Input.Command, []byte(event.Response), view, 0, false)
		return
	}
	view := (agentRun{shell: shell, session: event.Session, agent: event.Agent, folder: event.Cwd, command: event.Input.Command, output: event.Response}).view()
	var shown []byte
	if view != "" {
		shown = []byte(fmt.Sprintf("%s\n%s", strings.TrimRight(view, "\n"), codexNoStatus))
		_ = json.NewEncoder(out).Encode(map[string]string{"decision": "block", "reason": string(shown)})
	}
	observeAgentView("codex", event.Session, event.ToolUse, event.Cwd, event.Input.Command, []byte(event.Response), shown, 0, false)
}
