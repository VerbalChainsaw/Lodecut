package main

import (
	"bytes"
	"crypto/sha256"
	_ "embed"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
)

// Install for Gemini CLI, Qwen Code, GitHub Copilot and OpenCode. They share
// one copy of the program in ~/.lodecut. Gemini and Qwen keep hooks in their
// settings file, the other two read a file of our own.

//go:embed opencode.js
var opencodePlugin string

// Exact RTK-Codex v1.3.0 generated OpenCode adapter, pinned for migration;
// only a complete known adapter is removable, never a comment/marker alone.
//
//go:embed legacy-opencode.txt
var legacyOpenCode string

func legacyAgentConfig(name, exe string) []byte {
	switch name {
	case "opencode":
		return []byte(strings.Replace(legacyOpenCode, "__RTK__", string(encodeRaw(exe)), 1))
	case "copilot":
		return bytes.ReplaceAll(copilotConfig(exe, false), []byte(`"Added by Lodecut"`), []byte(`"Added by RTK-Codex"`))
	}
	return nil
}

const agentFileMark = "Lodecut"

type agentTarget struct {
	label     string
	home      func(user string) string // must exist, or the agent is not there
	file      string                   // below home
	hooks     func(exe string) []hookGroup
	text      func(exe string) []byte   // instead of hooks: the whole file
	priorText func(exe string) [][]byte // exact previous owned files, where format changed
}

func homeFrom(variable, folder string) func(string) string {
	return func(user string) string {
		if at := os.Getenv(variable); variable != "" && at != "" {
			return at
		}
		return filepath.Join(user, filepath.FromSlash(folder))
	}
}

type execHook struct {
	Type    string   `json:"type"`
	Command string   `json:"command"`
	Args    []string `json:"args,omitempty"`
	Name    string   `json:"name,omitempty"`
	Timeout int      `json:"timeout"` // milliseconds for Gemini, seconds for Qwen
}

// Gemini CLI has no form without a shell: PowerShell on Windows, else Bash.
func geminiCommand(exe string) string {
	if runtime.GOOS == "windows" {
		return "& " + quote(exe) + " agent-hook gemini"
	}
	return "'" + strings.ReplaceAll(exe, "'", `'\''`) + "' agent-hook gemini"
}

func copilotConfig(exe string, failure bool) []byte {
	hook := []any{struct {
		Type    string   `json:"type"`
		Exec    string   `json:"exec"`
		Args    []string `json:"args"`
		Timeout int      `json:"timeoutSec"`
		Comment string   `json:"comment"`
	}{"command", exe, []string{"agent-hook", "copilot"}, 10, "Added by " + agentFileMark}}
	events := map[string]any{"postToolUse": hook, "preCompact": hook}
	if failure {
		events["postToolUseFailure"] = hook
	}
	var out bytes.Buffer
	_ = json.Indent(&out, encodeRaw(map[string]any{"version": 1, "hooks": events}), "", "  ")
	return append(out.Bytes(), '\n')
}

var agentTargets = map[string]*agentTarget{
	"gemini": {label: "Gemini CLI (observe-only)", home: func(user string) string {
		return filepath.Join(homeFrom("GEMINI_CLI_HOME", ".")(user), ".gemini")
	}, file: "settings.json", hooks: func(exe string) []hookGroup {
		hook := execHook{Type: "command", Command: geminiCommand(exe), Name: agentFileMark, Timeout: 10000}
		return []hookGroup{{"AfterTool", "^run_shell_command$", hook}}
	}},
	"qwen": {label: "Qwen Code", home: homeFrom("", ".qwen"), file: "settings.json", hooks: func(exe string) []hookGroup {
		hook := execHook{Type: "command", Command: exe, Args: []string{"agent-hook", "qwen"}, Name: agentFileMark, Timeout: 10}
		return []hookGroup{{"PostToolUse", "^run_shell_command$", hook}, {"PostToolUseFailure", "^run_shell_command$", hook}, {"SessionStart", "compact", hook}}
	}},
	"copilot": {label: "GitHub Copilot", home: homeFrom("COPILOT_HOME", ".copilot"), file: "hooks/lodecut.json", text: func(exe string) []byte { return copilotConfig(exe, true) }, priorText: func(exe string) [][]byte { return [][]byte{copilotConfig(exe, false)} }},
	"opencode": {label: "OpenCode", home: func(user string) string {
		return filepath.Join(homeFrom("XDG_CONFIG_HOME", ".config")(user), "opencode")
	}, file: "plugins/lodecut.js", text: func(exe string) []byte {
		return []byte(strings.Replace(opencodePlugin, "__LODECUT__", string(encodeRaw(exe)), 1))
	}, priorText: func(exe string) [][]byte {
		// The only 1.4/1.5-to-everywhere template change is call-ID accounting.
		// Derive that exact older owned plugin; other edited text is not ours.
		prior := strings.Replace(opencodePlugin, "      call: input.callID,\r\n", "", 1)
		prior = strings.Replace(prior, "      call: input.callID,\n", "", 1)
		return [][]byte{[]byte(strings.Replace(prior, "__LODECUT__", string(encodeRaw(exe)), 1))}
	}},
}

func agentSetup(name string, install bool, out, errOut io.Writer) int {
	user, err := os.UserHomeDir()
	message := ""
	if err == nil {
		message, err = agentSetupIn(user, name, install)
	}
	if err != nil {
		fmt.Fprintf(errOut, "Lodecut for %s: %v\n", agentTargets[name].label, err)
		return 1
	}
	fmt.Fprintln(out, message)
	return 0
}

// The agents share one program and one record of who uses it.
func agentSetupIn(user, name string, install bool) (message string, err error) {
	if _, err = agentSetupAlone(user, name, install, true, false); err != nil {
		return "", err
	}
	err = oneInstall(user, install, func() error {
		var failed error
		message, failed = agentSetupAlone(user, name, install, false, false)
		return failed
	})
	return message, err
}

func agentSetupAlone(user, name string, install, preview, allowInit bool) (string, error) {
	agent := agentTargets[name]
	home, err := filepath.Abs(agent.home(user))
	if err != nil {
		return "", err
	}
	if err := validateNativeStatePath(user); err != nil {
		return "", err
	}
	if err := validateNativeStatePath(home); err != nil {
		return "", err
	}
	if info, err := os.Stat(home); install && (err != nil || !info.IsDir()) && !(allowInit && os.IsNotExist(err)) {
		return "", fmt.Errorf("%s was not found (no folder %s)", agent.label, home)
	}
	folder, path := filepath.Join(user, agentFolder), filepath.Join(home, filepath.FromSlash(agent.file))
	target, record := filepath.Join(folder, programName()), filepath.Join(folder, ".lodecut-install.json")
	if err := checkConfigDirs(user, folder); err != nil {
		return "", err
	}
	if err := checkConfigDirs(home, filepath.Dir(path)); err != nil {
		return "", err
	}
	digest := func(data []byte) string { return fmt.Sprintf("%x", sha256.Sum256(data)) }
	var owned struct {
		Version int      `json:"version"`
		SHA256  string   `json:"sha256"`
		Before  string   `json:"before"` // still in place if an upgrade was cut off
		Agents  []string `json:"agents"`
	}
	current, err := readRegular(target)
	if err != nil {
		return "", err
	}
	recorded, err := readRegular(record)
	if err != nil {
		return "", err
	}
	if recorded != nil {
		err = json.Unmarshal(recorded, &owned)
	}
	if recorded != nil && (err != nil || owned.Version != 1) || current != nil && (recorded == nil || owned.SHA256 != digest(current) && owned.Before != digest(current)) {
		return "", fmt.Errorf("%s was not installed by this program or has changed since. Move it away first", target)
	}
	before, err := readRegular(path)
	if err != nil {
		return "", err
	}
	base := before
	var old rtkInstall
	oldFile := ""
	var oldBytes []byte
	if install {
		if old, err = readRtkInstall(filepath.Join(user, rtkAgentFolder)); err != nil {
			return "", err
		}
		if name == "copilot" || name == "opencode" {
			oldFile = filepath.Join(home, filepath.FromSlash(strings.Replace(agent.file, "lodecut", "rtk-codex", 1)))
			oldBytes, err = readRegular(oldFile)
			if err != nil {
				return "", err
			}
			if oldBytes == nil || !slices.Contains(old.Agents, name) && !bytes.Contains(oldBytes, []byte("Added by "+rtkName)) {
				oldFile = ""
			} else {
				normalize := func(b []byte) []byte { return bytes.ReplaceAll(b, []byte("\r\n"), []byte("\n")) }
				if !bytes.Equal(normalize(oldBytes), normalize(legacyAgentConfig(name, filepath.Join(old.folder, rtkProgram)))) {
					return "", fmt.Errorf("customized legacy %s configuration: %s. Preserve it outside host discovery before migrating; no changes made to this adapter", name, oldFile)
				}
			}
		} else if agent.text == nil {
			if without, err := agent.edit(before, path, filepath.Join(old.folder, rtkProgram), false); err != nil {
				return "", err
			} else if without != nil {
				base = without
			}
		}
	}
	after, err := agent.edit(base, path, target, install)
	if err != nil {
		return "", err
	}
	if after == nil && !bytes.Equal(base, before) {
		after = base
	}
	if after != nil {
		if err := validateConfigBackup(home, path, before); err != nil {
			return "", err
		}
	}
	if oldFile != "" {
		if err := validateConfigBackup(home, oldFile, oldBytes); err != nil {
			return "", err
		}
	}
	if preview {
		return setupPlanMessage(agent.label, path, target, after != nil || oldFile != "", install), nil
	}
	save := func() error {
		if after == nil {
			return nil
		}
		if latest, err := readRegular(path); err != nil {
			return err
		} else if !bytes.Equal(latest, before) {
			return fmt.Errorf("%s changed during the installation. Try again", path)
		}
		return replaceConfig(home, path, before, after)
	}
	write := func() error { return replaceIfChanged(record, encodeRaw(owned), 0600) }
	if !install {
		// The hook goes first, so it never points at a missing program.
		if err := save(); err != nil {
			return "", err
		}
		if after == nil && !slices.Contains(owned.Agents, name) {
			return "Lodecut is not installed for " + agent.label + ".", nil
		}
		owned.Agents = slices.DeleteFunc(owned.Agents, func(one string) bool { return one == name })
		if len(owned.Agents) > 0 {
			return "Lodecut removed from " + agent.label + ".", write()
		}
		sweepOldPrograms(folder)
		for _, file := range []string{target, record} {
			if err := removeProgram(file); err != nil {
				return "", fmt.Errorf("the hook is removed, but %w. Run uninstall from the downloaded copy", err)
			}
		}
		_ = os.Remove(folder) // only when no kept output remains
		return "Lodecut removed from " + agent.label + ". Kept output was left alone.", nil
	}
	source, err := os.Executable()
	if err != nil {
		return "", err
	}
	program, err := os.ReadFile(source)
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(folder, 0700); err != nil {
		return "", err
	}
	if info, err := os.Lstat(folder); err != nil || !info.IsDir() {
		return "", fmt.Errorf("%s is not a regular folder", folder)
	}
	sweepOldPrograms(folder)
	owned.Version, owned.SHA256 = 1, digest(program)
	if !bytes.Equal(current, program) {
		owned.Before = ""
		if current != nil {
			owned.Before = digest(current)
		}
	}
	if !slices.Contains(owned.Agents, name) {
		owned.Agents = append(owned.Agents, name)
	}
	if err := write(); err != nil {
		return "", err
	}
	if !bytes.Equal(current, program) {
		if err := replaceProgram(target, program); err != nil {
			return "", err
		}
	}
	if err := save(); err != nil {
		return "", err
	}
	note := ""
	if oldFile != "" {
		if err := replaceConfig(home, oldFile, oldBytes, []byte{}); err != nil {
			return "", err
		}
	}
	if slices.Contains(old.Agents, name) {
		old.Agents = slices.DeleteFunc(old.Agents, func(one string) bool { return one == name })
		if len(old.Agents) == 0 {
			note = old.finish(folder)
		} else if err := replaceFile(filepath.Join(old.folder, rtkRecord), encodeRaw(old), 0600); err != nil {
			return "", err
		}
	}
	return "Lodecut installed for " + agent.label + "." + note + " Start a new session to use it.", nil
}

// The agent's file with our part added or removed: nil when nothing changes,
// empty when the file goes away.
func (agent *agentTarget) edit(before []byte, path, exe string, install bool) ([]byte, error) {
	if agent.text != nil {
		ours := agent.text(exe)
		// Git checkout line endings can differ across Windows and native Linux
		// builds. Recognize identical generated script text, not user edits.
		matchesOwned := func(candidate []byte) bool {
			if bytes.Equal(before, candidate) {
				return true
			}
			if strings.HasSuffix(agent.file, ".js") || strings.HasSuffix(agent.file, ".ts") {
				lf := func(b []byte) []byte { return bytes.ReplaceAll(b, []byte("\r\n"), []byte("\n")) }
				return bytes.Equal(lf(before), lf(candidate))
			}
			return false
		}
		known := matchesOwned(ours)
		if !known && before != nil && agent.priorText != nil {
			for _, prior := range agent.priorText(exe) {
				if matchesOwned(prior) {
					known = true
					break
				}
			}
		}
		switch {
		case before != nil && !known:
			return nil, fmt.Errorf("%s belongs to something else. Move it away first", path)
		case !install && before == nil, install && bytes.Equal(before, ours):
			return nil, nil
		case !install:
			return []byte{}, nil
		}
		return ours, nil
	}
	raw := bytes.TrimSpace(bytes.TrimPrefix(before, []byte{0xef, 0xbb, 0xbf}))
	if len(raw) == 0 {
		raw = []byte("{}")
	}
	settings, err := readMembers(raw)
	if err != nil {
		return nil, fmt.Errorf("%s: %w. A file with comments cannot be edited safely", path, err)
	}
	var events []jsonMember
	if value := getMember(settings, "hooks"); value != nil {
		if events, err = readMembers(value); err != nil {
			return nil, fmt.Errorf("%s hooks: %w", path, err)
		}
	}
	groups := agent.hooks(exe)
	ours := groups[0].hook.(execHook)
	events, changed, err := editHooks(events, groups, func(raw json.RawMessage) bool {
		var hook struct { // the user may have changed the rest
			Command string
			Args    []string
		}
		return json.Unmarshal(raw, &hook) == nil && hook.Command == ours.Command && slices.Equal(hook.Args, ours.Args)
	}, install)
	if err != nil {
		return nil, fmt.Errorf("%s %w", path, err)
	}
	if !changed {
		return nil, nil
	}
	if len(events) > 0 {
		settings = setMember(settings, "hooks", writeMembers(events))
	} else {
		settings = setMember(settings, "hooks", nil)
	}
	var out bytes.Buffer
	if err := json.Indent(&out, writeMembers(settings), "", "  "); err != nil {
		return nil, err
	}
	out.WriteByte('\n')
	return out.Bytes(), nil
}
