package main

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

//go:embed version.txt
var releaseVersionText string

func appDir() string {
	exe, err := os.Executable()
	if err != nil {
		return ""
	}
	if strings.HasSuffix(exe, ".test.exe") || strings.HasSuffix(exe, ".test") {
		if dir, err := os.Getwd(); err == nil {
			return dir
		}
	}
	return filepath.Dir(exe)
}

func handleHook(in io.Reader, out io.Writer) {
	var e struct {
		Event   string `json:"hook_event_name"`
		Tool    string `json:"tool_name"`
		Session string `json:"session_id"`
		Source  string `json:"source"`
		Turn    string `json:"turn_id"`
		ToolUse string `json:"tool_use_id"`
		Cwd     string `json:"cwd"`
		Input   struct {
			Command string `json:"command"`
		} `json:"tool_input"`
	}
	if os.Getenv("LODECUT_DISABLE") == "1" {
		return
	}
	data := boundedHookInput(in, "codex")
	if data == nil {
		return
	}
	if json.Unmarshal(data, &e) != nil {
		recordHookDiagnostic("codex", "hook_input_invalid")
		return
	}
	if e.Event == "SessionStart" && e.Source == "compact" {
		remindSaved(e.Session, out)
	}
	if e.Event == "PostToolUse" {
		codexFinished(data, out)
	}
	if e.Event != "PreToolUse" || e.Tool != "Bash" || len(data) > 65536 {
		return
	}
	cmd := ""
	if runtime.GOOS == "windows" {
		cmd = rewrite(e.Input.Command, e.Session)
	} else {
		cmd = rewritePOSIX(e.Input.Command, e.Session)
	}
	receipt := observeHook(e.Session, e.Turn, e.ToolUse, e.Cwd, e.Input.Command, cmd)
	if cmd == "" {
		return
	}
	// Pass only the opaque event ID, not the original command or user
	// metadata, into native wrapper modes whose streams we can observe.
	if receipt != "" {
		prefix, body, wrapper := strings.Cut(cmd, " -Command {")
		if runtime.GOOS != "windows" {
			if prefix, body, found := strings.Cut(cmd, " -- "); found {
				cmd = prefix + " --receipt " + posixQuote(receipt) + " -- " + body
			}
		} else if wrapper && strings.Contains(prefix, " -Structured ") && !strings.Contains(prefix, " -Structured Git") {
			cmd = prefix + " -ReceiptId " + quote(receipt) + " -Command {" + body
		}
	}
	if err := json.NewEncoder(out).Encode(map[string]any{"hookSpecificOutput": map[string]any{
		// Codex requires allow to carry updatedInput in PreToolUse. This is
		// not a PermissionRequest decision; Codex still authorizes the rewritten call.
		"hookEventName": "PreToolUse", "permissionDecision": "allow", "updatedInput": map[string]string{"command": cmd},
	}}); err != nil {
		recordHookDiagnostic("codex", "hook_reply_failed")
	}
}

func run(args []string) int {
	if len(args) >= 3 && args[0] == "--host" {
		if !validMetricsApp(args[1]) || (args[2] != "recall" && args[2] != "recall-everywhere") {
			return 2
		}
		metricsCallerApp = args[1]
		args = args[2:]
	}
	if len(args) == 0 {
		handleHook(os.Stdin, os.Stdout)
		return 0
	}
	switch args[0] {
	case "terminal", "snapshot", "rerun", "filter", "git-resolved", "recall", "recall-everywhere", "recall-dir":
		mayBeSandboxed = true
	}
	switch args[0] {
	case "claude-hook":
		if len(args) != 1 {
			return 2
		}
		handleClaudeHook(os.Stdin, os.Stdout)
		return 0
	case "setup":
		return setupCommand(args[1:], os.Stdout, os.Stderr)
	case "vision":
		return runVision(args[1:], os.Stdout, os.Stderr)
	case "display":
		return runDisplay(args[1:], os.Stdout, os.Stderr)
	case "savings":
		return runSavings(args[1:], os.Stdout, os.Stderr)
	case "storage":
		return runStorage(args[1:], os.Stdout, os.Stderr)
	case "doctor":
		return runDoctor(args[1:], os.Stdout, os.Stderr)
	case "agent-hook":
		if len(args) != 2 || (agentTargets[args[1]] == nil && args[1] != "dsh") {
			fmt.Fprintln(os.Stderr, "Unsupported or missing Lodecut host; run setup hosts for native support and limits.")
			return 2
		}
		handleAgentHook(args[1], os.Stdin, os.Stdout)
		return 0
	case "agent":
		if len(args) != 3 || args[1] != "install" && args[1] != "uninstall" || agentTargets[args[2]] == nil {
			fmt.Fprintln(os.Stderr, "usage: agent install|uninstall gemini|qwen|copilot|opencode|pi|omp")
			return 2
		}
		return agentSetup(args[2], args[1] == "install", os.Stdout, os.Stderr)
	case "drain":
		return runDrain(os.Stdin)
	case "claude-view":
		return runClaudeView(args[1:], os.Stdin, os.Stdout)
	case "codex":
		if len(args) != 2 || args[1] != "install" && args[1] != "uninstall" {
			fmt.Fprintln(os.Stderr, "usage: codex install | codex uninstall")
			return 2
		}
		return codexSetup(args[1] == "install", os.Stdout, os.Stderr)
	case "claude":
		if len(args) != 2 || args[1] != "install" && args[1] != "uninstall" {
			fmt.Fprintln(os.Stderr, "usage: claude install | claude uninstall")
			return 2
		}
		return claudeSetup(args[1] == "install", os.Stdout, os.Stderr)
	case "git-resolved":
		if len(args) < 4 || args[2] != "--" || !filepath.IsAbs(args[1]) ||
			!matches("git (?:status|log(?: (?:-[0-9]{1,4}|-n [0-9]{1,4}))?)", "git "+strings.Join(args[3:], " ")) {
			return 2
		}
		return status(runResolvedGit(args[1], args[3:], "", os.Stdout, os.Stderr))
	case "terminal":
		if len(args) < 4 {
			return 2
		}
		switch args[1] {
		case "Store", "View", "Stderr", "Pages", "Search":
		default:
			return 2
		}
		receipt, argv, ok := observedNativeArgs(args[2:])
		if !ok {
			return 2
		}
		producing = labelFor("", "Codex", "", typedCommand(argv))
		return runTerminalObserved(args[1], receipt, argv)
	case "snapshot", "rerun":
		if len(args) < 4 {
			return 2
		}
		receipt, argv, ok := observedNativeArgs(args[2:])
		if !ok {
			return 2
		}
		if args[0] == "rerun" {
			return runRerun(args[1], receipt, argv, os.Stdin, os.Stdout, os.Stderr)
		}
		producing = labelFor(args[1], "Codex", "", typedCommand(argv))
		return runSnapshotObserved(args[1], receipt, argv)
	case "filter":
		// Preserve the RC1 interface for older wrappers. Exact folding no
		// longer depends on a status file.
		if len(args) == 3 && args[1] == "--completed-status" ||
			len(args) == 2 && args[1] == "--automatic" {
			return status(filterAutomatic(os.Stdin, os.Stdout))
		}
		if len(args) == 2 && (args[1] == "--terminal-store" || args[1] == "--terminal-view") {
			return status(filterPresentation(os.Stdin, os.Stdout, args[1], nil))
		}
		if len(args) == 2 && args[1] == "--outline" {
			return status(filterCore(os.Stdin, os.Stdout, compactOutline, pruneRecall, 0, 0))
		}
		if len(args) == 2 && (args[1] == "--table-pages" || args[1] == "--table-dict-pages") {
			return status(filterCore(os.Stdin, os.Stdout, compactPagedTable, pruneRecall, 0, 0))
		}
		if len(args) == 2 && args[1] == "--table" {
			return status(filterCore(os.Stdin, os.Stdout, compactTable, pruneRecall, 0, 0))
		}
		if len(args) != 1 {
			fmt.Fprintln(os.Stderr, "usage: filter [--automatic | --table | --table-pages | --outline]")
			return 2
		}
		if err := filter(os.Stdin, os.Stdout); err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 1
		}
		return 0
	case "version":
		fmt.Println("Lodecut " + strings.TrimSpace(releaseVersionText))
		return 0
	case "adopt":
		// The Codex installer asks for this after it replaced RTK-Codex.
		if len(args) != 1 {
			return 2
		}
		if err := adoptOutputs(appDir()); err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 1
		}
		return 0
	case "recall-dir":
		fmt.Println(storeDir())
		return 0
	case "prune":
		return status(pruneNow())
	case "recall", "recall-everywhere":
		var data []byte
		var err error
		if args[0] == "recall" {
			data, err = engine(args, nil)
		} else {
			data, err = recallAll(args[1:], true)
		}
		if err != nil {
			message := err.Error() + "\n"
			written, _ := fmt.Fprint(os.Stderr, message)
			observeRecallCost(args, int64(written), false)
			return 1
		}
		written, writeErr := os.Stdout.Write(data)
		observeRecallCost(args, int64(written), writeErr == nil)
		return status(writeErr)
	case "git", "run":
		if args[0] == "run" {
			return runStandalone(args[1:], os.Stdin, os.Stdout, os.Stderr)
		}
		if args[0] == "git" && (len(args) < 2 || (args[1] != "log" && args[1] != "status" && args[1] != "diff")) {
			return 2
		}
		return status(runNativeGit(args[1:], "", os.Stdout, os.Stderr))
	}
	fmt.Fprintln(os.Stderr, "Use setup [hosts|plan|install|remove|dsh prepare], doctor [--host HOST], savings [--app NAME] [--project] [--opportunities], storage [--verify], display on|all|off|status, vision info|preview|budget|crop|diff, filter, run [--raw|--search|--pages|--pages-preview|--catalog|--query JSON_OPS|--focus SELECTORS|--pick SELECTORS] [--] <exe> [args], codex install|uninstall (native Unix), claude install|uninstall, agent install|uninstall gemini|qwen|copilot|opencode|pi|omp, snapshot SESSION -- <exe> [args], git status|log|diff, recall HASH --full|--rows FIELD VALUE...|--lookup JSON_OPS, recall --all --grep REGEX, recall-everywhere --grep REGEX, recall-dir, prune or version")
	return 2
}
func status(err error) int {
	if err == nil {
		return 0
	}
	if e, ok := err.(*exec.ExitError); ok {
		return e.ExitCode()
	}
	fmt.Fprintln(os.Stderr, err)
	return 127
}
func main() {
	adoptEnvironment()
	os.Exit(run(os.Args[1:]))
}
