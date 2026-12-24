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

// Agents whose hooks can replace a command's output after it has ended: Qwen
// Code, GitHub Copilot and OpenCode, and Codex for commands its own hook leaves
// alone. Gemini's AfterTool observes only: a deny/reason becomes a tool error.
// The command itself is never touched, so permission rules see what they always
// saw. Each agent only differs in how it words a result.

type agentRun struct {
	// The agent does not say when it drops earlier results from the
	// conversation. Gemini CLI announces that before every single request.
	forgets bool
	// Only a native adapter with verified complete, successful stdout and empty stderr may opt in.
	completeStdout bool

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
// Match executable/adapter paths conservatively, but don't treat every
// mention of the bare product name (e.g. rg -n Lodecut .) as an invocation.
// A command-position bare executable or known CLI verb also covers POSIX
// paths, quoted shell calls and nested wrappers without parsing their shell.
var ownCommand = regexp.MustCompile(`(?i)(?:lodecut\.exe|rtk-codex\.exe|(?:lodecut|rtk)-output[\\/]|[\\/](?:auto|view)\.ps1\b)` +
	`|(?:^|[;&|()\r\n])\s*(?:(?:command|exec|sudo|env)\s+)*["']?(?:[^\s"';&|()]*[\\/])?lodecut["']?(?:\s|$)` +
	`|(?:^|[\s"'\\/])lodecut["']?\s+["']?(?:--host|--help|recall(?:-everywhere|-dir)?|terminal|snapshot|rerun|filter|git(?:-resolved)?|run|claude(?:-hook|-view)?|codex|agent(?:-hook)?|setup|doctor|savings|display|vision|version|prune|adopt|drain)(?:["']|\s|$)`)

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
	// Preserve the host-provided bytes, including whether its final line ends in LF.
	// Existing views and retention consume the exact input, not reconstructed stdout.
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
		if r.completeStdout && r.known && r.code == 0 && claudeCompound(r.command) && claudeCompoundEligible(r.command, raw) {
			view = claudeCompoundView(session, key, r.command, raw)
		} else {
			view = everyday(session, key, r.command, raw)
		}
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
	data := boundedHookInput(in, name)
	if data == nil {
		return
	}
	answer := func(value any) {
		encoder := json.NewEncoder(out)
		encoder.SetEscapeHTML(false)
		if err := encoder.Encode(value); err != nil {
			recordHookDiagnostic(name, "hook_reply_failed")
		}
	}
	switch name {
	case "dsh":
		dshFinished(data, out)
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
			recordHookDiagnostic(name, "hook_input_invalid")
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
		// The native host may have already clipped or summarized the tool
		// result, or moved a process into the background. Do not credit that
		// preview as a complete stream or read a host-owned persisted path.
		if strings.Contains(text, "[Tool output truncated to conserve memory") ||
			strings.Contains(text, "Command moved to background (PID:") ||
			name == "gemini" && !ok {
			if !ownCommand.MatchString(event.command()) {
				observePortableResult(name, event.Session, event.ToolUse, event.Cwd, event.command(), "host", 0, 0, false, code, false, event.Event == "PostToolUseFailure")
			}
			return
		}
		if !ok {
			if !ownCommand.MatchString(event.command()) {
				observePortableResult(name, event.Session, event.ToolUse, event.Cwd, event.command(), "host", 0, 0, false, 0, false, event.Event == "PostToolUseFailure")
			}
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
		if name == "gemini" {
			// Gemini CLI 0.65.0 executeToolWithHooks treats AfterTool deny as
			// execution_failed, even after success. A passive hook can report
			// observed unchanged bytes but must not retain or substitute text.
			observeAgentView(name, event.Session, event.ToolUse, folder, event.command(), []byte(text), nil, code, true)
			return
		}
		handledCall = callID(event.Session, event.ToolUse)
		view := agentRun{shell: agentShell(name), session: event.Session, agent: event.Agent, folder: folder, command: event.command(), output: output, code: code, known: true}.view()
		var shown []byte
		if view != "" && event.Event != "PostToolUseFailure" {
			shown = []byte(before + strings.TrimRight(view, "\n") + after)
		}
		observeAgentView(name, event.Session, event.ToolUse, folder, event.command(), []byte(text), shown, code, true)
		switch {
		case view == "" || event.Event == "PostToolUseFailure": // only recorded for the next run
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
			recordHookDiagnostic(name, "hook_input_invalid")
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
			if !ownCommand.MatchString(command) {
				observePortableResult(name, event.Session, "", event.Cwd, command, "host", 0, 0, false, 0, false, true)
			}
			return
		}
		if json.Unmarshal(event.Result["textResultForLlm"], &text) != nil {
			return
		}
		parts := copilotResult.FindStringSubmatch(text)
		if parts == nil {
			if !ownCommand.MatchString(command) {
				observePortableResult(name, event.Session, "", event.Cwd, command, "host", 0, 0, false, 0, false)
			}
			return // still running, or another form
		}
		code, _ := strconv.Atoi(parts[3])
		view := (agentRun{shell: shell, session: event.Session, folder: event.Cwd, command: command, output: parts[1], code: code, known: true}).view()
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
			recordHookDiagnostic(name, "hook_input_invalid")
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
		if event.File != "" {
			// The host owns the persisted original. Do not reopen or expand its
			// preview, or count an unverified result as the complete stream.
			if !ownCommand.MatchString(event.Command) {
				observePortableResult(name, event.Session, event.Call, event.Folder, event.Command, "host", 0, 0, false, run.code, run.known)
			}
			return
		}
		view := run.view()
		if view != "" {
			answer(map[string]string{"output": view})
		}
		observeAgentView(name, event.Session, event.Call, event.Folder, event.Command, []byte(event.Output), []byte(view), run.code, run.known)
	}
}

func background(value json.RawMessage) bool {
	return len(value) > 0 && string(value) != "false" && string(value) != "null"
}

// A clipped host preview is not the original stream. Do not reconstruct a
// command by opening its current file or count the preview as full evidence.
var codexCut = regexp.MustCompile(`^Warning: truncated output \([^\n]*\)\nTotal output lines: \d+\n\n`)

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
	if ownCommand.MatchString(event.Input.Command) && (strings.Contains(event.Input.Command, " -ReceiptId ") || strings.Contains(event.Input.Command, " --receipt ")) {
		writeDisplayReply(out, nil, nativeResultDisplay(event.Session, event.ToolUse))
		return
	}
	if codexCut.MatchString(event.Response) {
		if !ownCommand.MatchString(event.Input.Command) {
			observePortableResult("codex", event.Session, event.ToolUse, event.Cwd, event.Input.Command, "host", 0, 0, false, 0, false)
			writeDisplayReply(out, nil, resultDisplay(0, 0, false))
		}
		return
	}
	view := (agentRun{shell: shell, session: event.Session, agent: event.Agent, folder: event.Cwd, command: event.Input.Command, output: event.Response}).view()
	var shown []byte
	if view != "" {
		shown = []byte(fmt.Sprintf("%s\n%s", strings.TrimRight(view, "\n"), codexNoStatus))
		writeDisplayReply(out, map[string]any{"decision": "block", "reason": string(shown)}, resultDisplay(int64(len(event.Response)), int64(len(shown)), true))
	}
	observeAgentView("codex", event.Session, event.ToolUse, event.Cwd, event.Input.Command, []byte(event.Response), shown, 0, false)
	if shown == nil && !ownCommand.MatchString(event.Input.Command) {
		writeDisplayReply(out, nil, resultDisplay(int64(len(event.Response)), int64(len(event.Response)), true))
	}
}
