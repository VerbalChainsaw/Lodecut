package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"
)

// Install for Claude Code: a folder of its own with the executable and its
// PowerShell script, and hooks and rules in the user's settings.json. The Codex installation is separate, and neither
// installer reads or changes the other's files.

type jsonMember struct {
	key   string
	value json.RawMessage
}

// Objects keep their order, and values keep their exact spelling.
func readMembers(raw []byte) ([]jsonMember, error) {
	decoder := json.NewDecoder(bytes.NewReader(raw))
	if token, err := decoder.Token(); err != nil || token != json.Delim('{') {
		return nil, errors.New("expected a JSON object")
	}
	var members []jsonMember
	seen := make(map[string]bool)
	for decoder.More() {
		key, err := decoder.Token()
		if err != nil {
			return nil, err
		}
		if seen[key.(string)] {
			return nil, fmt.Errorf("duplicate member %q", key)
		}
		seen[key.(string)] = true
		var value json.RawMessage
		if err := decoder.Decode(&value); err != nil {
			return nil, err
		}
		members = append(members, jsonMember{key.(string), value})
	}
	if _, err := decoder.Token(); err != nil {
		return nil, err
	}
	if _, err := decoder.Token(); err != io.EOF {
		return nil, errors.New("unexpected text after the JSON object")
	}
	return members, nil
}

func encodeRaw(value any) json.RawMessage {
	var out bytes.Buffer
	encoder := json.NewEncoder(&out)
	encoder.SetEscapeHTML(false)
	_ = encoder.Encode(value)
	return bytes.TrimSpace(out.Bytes())
}

func writeMembers(members []jsonMember) json.RawMessage {
	var out bytes.Buffer
	out.WriteByte('{')
	for i, member := range members {
		if i > 0 {
			out.WriteByte(',')
		}
		out.Write(encodeRaw(member.key))
		out.WriteByte(':')
		out.Write(member.value)
	}
	out.WriteByte('}')
	return out.Bytes()
}

// Replace, add, or with a nil value remove one member.
func setMember(members []jsonMember, key string, value json.RawMessage) []jsonMember {
	for i := range members {
		if members[i].key == key {
			if value == nil {
				return append(members[:i:i], members[i+1:]...)
			}
			members[i].value = value
			return members
		}
	}
	if value == nil {
		return members
	}
	return append(members, jsonMember{key, value})
}

func getMember(members []jsonMember, key string) json.RawMessage {
	for _, member := range members {
		if member.key == key {
			return member.value
		}
	}
	return nil
}

func isClaudeHook(raw json.RawMessage, exe string) bool {
	var hook struct {
		Command string   `json:"command"`
		Args    []string `json:"args"`
	}
	return json.Unmarshal(raw, &hook) == nil && len(hook.Args) == 1 && hook.Args[0] == "claude-hook" &&
		strings.EqualFold(filepath.ToSlash(hook.Command), filepath.ToSlash(exe))
}

func claudeShellMatcher() string {
	if runtime.GOOS == "windows" {
		return "Bash|PowerShell"
	}
	return "Bash"
}

// The events the program answers, each with one group of its own.
var claudeEvents = []struct{ event, matcher string }{
	{"PreToolUse", claudeShellMatcher()},
	{"PostToolUse", claudeShellMatcher()},
	{"PostToolUseFailure", claudeShellMatcher()},
	{"SessionStart", "compact"},
}

// Claude Code asks about every part of a command line that no rule allows. The
// parts Lodecut adds only read their input or the kept output, so they get rules of
// their own. Without them a command that the user allowed would start to ask
// again. None of these rules covers a command that Claude wrote.
func claudeRules(folder string) []string {
	return claudeRulesOf(folder, programName())
}

func claudeRulesOf(folder, program string) []string {
	exe, script := filepath.ToSlash(filepath.Join(folder, program)), filepath.ToSlash(filepath.Join(folder, claudeViewName))
	var rules []string
	if claudeQuotedPath.MatchString(exe) {
		rules = append(rules, "Bash(set -o pipefail)", "Bash('"+exe+"' claude-view *)", "Bash('"+exe+"' recall *)")
	}
	if runtime.GOOS == "windows" && claudePlainPath.MatchString(exe) {
		rules = append(rules, "PowerShell("+script+" *)", "PowerShell("+exe+" recall *)")
	}
	return rules
}

// One group of hooks of ours for one event.
type hookGroup struct {
	event, matcher string
	hook           any
}

// Add or remove our groups. Everyone else's hooks stay where they are, also
// when they share a group with one of ours.
func editHooks(events []jsonMember, ours []hookGroup, isOurs func(json.RawMessage) bool, install bool) ([]jsonMember, bool, error) {
	changed := false
	for _, add := range ours {
		var groups, kept []json.RawMessage
		if value := getMember(events, add.event); value != nil {
			if !bytes.HasPrefix(bytes.TrimSpace(value), []byte("[")) {
				return nil, false, fmt.Errorf("%s must be an array", add.event)
			}
			if err := json.Unmarshal(value, &groups); err != nil {
				return nil, false, fmt.Errorf("%s: %w", add.event, err)
			}
		}
		present, correct := 0, 0
		for _, group := range groups {
			members, err := readMembers(group)
			if err != nil {
				return nil, false, fmt.Errorf("%s: %w", add.event, err)
			}
			var hooks, others []json.RawMessage
			value := getMember(members, "hooks")
			if !bytes.HasPrefix(bytes.TrimSpace(value), []byte("[")) {
				return nil, false, fmt.Errorf("%s hooks must be an array", add.event)
			}
			if err := json.Unmarshal(value, &hooks); err != nil {
				return nil, false, fmt.Errorf("%s: %w", add.event, err)
			}
			for _, hook := range hooks {
				if !isOurs(hook) {
					others = append(others, hook)
				}
			}
			if len(others) == len(hooks) {
				kept = append(kept, group)
				continue
			}
			present += len(hooks) - len(others)
			var matcher string
			if json.Unmarshal(getMember(members, "matcher"), &matcher) == nil && matcher == add.matcher {
				for _, hook := range hooks {
					var h execHook
					if isOurs(hook) && json.Unmarshal(hook, &h) == nil && h.Type == "command" {
						correct++
					}
				}
			}
			if len(others) > 0 {
				kept = append(kept, writeMembers(setMember(members, "hooks", encodeRaw(others))))
			}
		}
		if install && present == 1 && correct == 1 || !install && present == 0 {
			continue
		}
		changed = true
		if install {
			kept = append(kept, encodeRaw(struct {
				Matcher string `json:"matcher,omitempty"`
				Hooks   []any  `json:"hooks"`
			}{add.matcher, []any{add.hook}}))
		}
		if len(kept) > 0 {
			events = setMember(events, add.event, encodeRaw(kept))
		} else {
			events = setMember(events, add.event, nil)
		}
	}
	return events, changed, nil
}

// Return settings.json with this adapter's hooks and rules added or removed.
// Everything else stays, and settings with an unexpected structure are refused.
// The caller names the rules to add or remove and gets those that changed: a
// rule that the user had before must stay after an uninstall.
// Claude and JSON-based optional agents accept a blank settings file.
// Doctor must use the same interpretation; malformed/duplicate JSON is
// still rejected by readMembers. Codex hooks retain their own contract.
func emptySettingsObject(raw []byte) []byte {
	raw = bytes.TrimSpace(bytes.TrimPrefix(raw, []byte{0xef, 0xbb, 0xbf}))
	if len(raw) == 0 {
		return []byte("{}")
	}
	return raw
}

func editClaudeSettings(raw []byte, exe string, rules []string, install bool) ([]byte, []string, error) {
	raw = emptySettingsObject(raw)
	settings, err := readMembers(raw)
	if err != nil {
		return nil, nil, fmt.Errorf("settings.json: %w", err)
	}
	var events []jsonMember
	if value := getMember(settings, "hooks"); value != nil {
		if events, err = readMembers(value); err != nil {
			return nil, nil, fmt.Errorf("settings.json hooks: %w", err)
		}
	}
	groups := make([]hookGroup, len(claudeEvents))
	for i, ours := range claudeEvents {
		groups[i] = hookGroup{ours.event, ours.matcher, struct {
			Type    string   `json:"type"`
			Command string   `json:"command"`
			Args    []string `json:"args"`
			Timeout int      `json:"timeout"`
		}{"command", exe, []string{"claude-hook"}, 10}}
	}
	events, changed, err := editHooks(events, groups, func(hook json.RawMessage) bool { return isClaudeHook(hook, exe) }, install)
	if err != nil {
		return nil, nil, fmt.Errorf("settings.json %w", err)
	}
	var permissions []jsonMember
	if value := getMember(settings, "permissions"); value != nil {
		if permissions, err = readMembers(value); err != nil {
			return nil, nil, fmt.Errorf("settings.json permissions: %w", err)
		}
	}
	var allow, allowed []json.RawMessage
	if value := getMember(permissions, "allow"); value != nil {
		if !bytes.HasPrefix(bytes.TrimSpace(value), []byte("[")) {
			return nil, nil, errors.New("settings.json permissions allow must be an array")
		}
		if err := json.Unmarshal(value, &allow); err != nil {
			return nil, nil, fmt.Errorf("settings.json permissions: %w", err)
		}
	}
	missing := slices.Clone(rules)
	var moved []string
	for _, rule := range allow {
		var text string
		_ = json.Unmarshal(rule, &text)
		at := slices.Index(missing, text)
		if at >= 0 {
			missing = slices.Delete(missing, at, at+1)
		}
		if install || at < 0 {
			allowed = append(allowed, rule)
		} else {
			moved = append(moved, text)
		}
	}
	if install {
		for _, rule := range missing {
			allowed = append(allowed, encodeRaw(rule))
			moved = append(moved, rule)
		}
	}
	permissionChanged := len(allowed) != len(allow)
	if permissionChanged {
		changed = true
		if len(allowed) > 0 {
			permissions = setMember(permissions, "allow", encodeRaw(allowed))
		} else {
			permissions = setMember(permissions, "allow", nil)
		}
	}
	if !changed {
		return nil, nil, nil
	}
	put := func(key string, members []jsonMember) {
		if len(members) > 0 {
			settings = setMember(settings, key, writeMembers(members))
		} else {
			settings = setMember(settings, key, nil)
		}
	}
	// Preserve the permission object's existence and bytes unless a known
	// owned allow entry actually changes.
	if permissionChanged {
		put("permissions", permissions)
	}
	put("hooks", events)
	var out bytes.Buffer
	if err := json.Indent(&out, writeMembers(settings), "", "  "); err != nil {
		return nil, nil, err
	}
	out.WriteByte('\n')
	return out.Bytes(), moved, nil
}

// Read a file that must be regular; a missing file is nil.
func readRegular(path string) ([]byte, error) {
	info, err := os.Lstat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("%s is a link or not a regular file", path)
	}
	return os.ReadFile(path)
}

func replaceFile(path string, data []byte, mode os.FileMode) error {
	if info, err := os.Stat(path); err == nil {
		mode = info.Mode().Perm()
	}
	temp, err := os.CreateTemp(filepath.Dir(path), filepath.Base(path)+".new-*")
	if err != nil {
		return err
	}
	defer os.Remove(temp.Name())
	_, err = temp.Write(data)
	if closeErr := temp.Close(); err == nil {
		err = closeErr
	}
	if err == nil {
		err = os.Chmod(temp.Name(), mode)
	}
	if err != nil {
		return err
	}
	return renameFile(temp.Name(), path)
}

// Windows neither deletes nor overwrites a program that runs, and a hook or the
// helper of a server that a test left running may still run the installed one.
// It can be renamed, so it goes to the folder for temporary files, and a later
// installation deletes it there.
const oldProgram = "lodecut-old-"

var deleteFile, renameFile = os.Remove, os.Rename

func moveAsideTo(path string) (string, error) {
	name := fmt.Sprintf("%s%d-%d.exe", oldProgram, os.Getpid(), time.Now().UnixNano())
	for _, dir := range []string{os.TempDir(), filepath.Dir(path)} {
		if to := filepath.Join(dir, name); renameFile(path, to) == nil {
			return to, nil
		}
	}
	return "", fmt.Errorf("could not move running program %s", path)
}
func moveAside(path string) error { _, err := moveAsideTo(path); return err }

func sweepOldPrograms(folder string) {
	for _, place := range []string{os.TempDir(), folder} {
		for _, name := range []string{oldProgram, "rtk-codex-old-"} {
			found, _ := filepath.Glob(filepath.Join(place, name+"*.exe"))
			for _, path := range found {
				_ = deleteFile(path) // fails while it still runs
			}
		}
	}
}

func removeProgram(path string) error {
	err := deleteFile(path)
	if err == nil || errors.Is(err, fs.ErrNotExist) || moveAside(path) == nil {
		return nil
	}
	return err
}

func replaceProgram(path string, data []byte) error {
	err := replaceFile(path, data, 0700)
	if err == nil {
		return nil
	}
	if _, missing := os.Lstat(path); missing != nil {
		return err
	}
	aside, moveErr := moveAsideTo(path)
	if moveErr != nil {
		return err
	}
	if err = replaceFile(path, data, 0700); err != nil {
		if _, statErr := os.Lstat(path); os.IsNotExist(statErr) {
			if restoreErr := renameFile(aside, path); restoreErr != nil {
				return errors.Join(err, fmt.Errorf("prior executable retained at %s: %w", aside, restoreErr))
			}
		}
	}
	return err
}

func claudeSetup(install bool, out, errOut io.Writer) int {
	home := os.Getenv("CLAUDE_CONFIG_DIR")
	if home == "" {
		user, err := os.UserHomeDir()
		if err != nil {
			fmt.Fprintln(errOut, err)
			return 1
		}
		home = filepath.Join(user, ".claude")
	}
	message, err := claudeSetupIn(home, install)
	if err != nil {
		fmt.Fprintln(errOut, "Lodecut for Claude Code:", err)
		return 1
	}
	fmt.Fprintln(out, message)
	return 0
}

func claudeSetupIn(home string, install bool) (message string, err error) {
	if home, err = filepath.Abs(home); err != nil {
		return "", err
	}
	if _, err = claudeSetupAlone(home, install, true); err != nil {
		return "", err
	}
	err = oneInstall(home, install, func() error {
		var failed error
		message, failed = claudeSetupAlone(home, install, false)
		return failed
	})
	return message, err
}

// Two installations at once would undo parts of each other.
func oneInstall(folder string, install bool, action func() error) error {
	if err := validateNativeStatePath(folder); err != nil {
		return err
	}
	if err := checkConfigDirs(folder, folder); err != nil {
		return err
	}
	if install {
		if err := os.MkdirAll(folder, 0700); err != nil {
			return err
		}
	} else if _, err := os.Stat(folder); err != nil {
		return action()
	}
	ran := false
	err := withRecallLock(folder, func() error { ran = true; return action() })
	if err != nil && !ran {
		return fmt.Errorf("another installation is running (%w). Try again", err)
	}
	return err
}

func claudeSetupAlone(home string, install, preview bool) (string, error) {
	folder := filepath.Join(home, "lodecut-output")
	target, record := filepath.Join(folder, programName()), filepath.Join(folder, ".lodecut-install.json")
	if runtime.GOOS != "windows" {
		if _, err := os.Lstat(filepath.Join(folder, "lodecut.exe")); !os.IsNotExist(err) {
			return "", errors.New("Windows Lodecut is present; use a separate native Linux CLAUDE_CONFIG_DIR")
		}
	}
	script := filepath.Join(folder, claudeViewName)
	settingsPath := filepath.Join(home, "settings.json")
	if err := validateNativeStatePath(home); err != nil {
		return "", err
	}
	if err := checkConfigDirs(home, folder); err != nil {
		return "", err
	}
	settings, err := readRegular(settingsPath)
	if err != nil {
		return "", err
	}
	digest := func(data []byte) string { return fmt.Sprintf("%x", sha256.Sum256(data)) }
	var owned struct {
		Version int      `json:"version"`
		SHA256  string   `json:"sha256"`
		Before  string   `json:"before"` // still in place if an upgrade was cut off
		Script  string   `json:"script,omitempty"`
		Rules   []string `json:"rules,omitempty"` // added to settings.json by this program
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
	// Add only rules for Lodecut's own command parts. Preserve the user's
	// allow/ask/deny rules; on removal take out only the owned rules.
	rules := claudeRules(folder)
	if !install {
		// Without the record, which was in the folder, at least the rules that
		// name the folder are known to be ours.
		rules = slices.Clone(owned.Rules)
		for _, rule := range claudeRules(folder) {
			if strings.Contains(rule, filepath.ToSlash(folder)) && !slices.Contains(rules, rule) {
				rules = append(rules, rule)
			}
		}
	}
	base := settings
	var old rtkInstall
	if install {
		if old, err = readRtkInstall(filepath.Join(home, rtkFolder)); err != nil {
			return "", err
		}
		gone := slices.Clone(old.Rules)
		without, _, err := editClaudeSettings(settings, filepath.Join(old.folder, rtkProgram), gone, false)
		if err != nil {
			return "", err
		}
		if without != nil {
			base = without
		}
	}
	edited, added, err := editClaudeSettings(base, target, rules, install)
	if err != nil {
		return "", err
	}
	if edited == nil && !bytes.Equal(base, settings) {
		edited = base
	}
	oldScript, err := readRegular(script)
	if err != nil {
		return "", err
	}
	if oldScript != nil && owned.Script != digest(oldScript) && !bytes.Equal(oldScript, claudeViewScript) {
		return "", fmt.Errorf("%s was not installed by this program or has changed since. Move it away first", script)
	}
	if edited != nil {
		if err := validateConfigBackup(home, settingsPath, settings); err != nil {
			return "", err
		}
	}
	if preview {
		return setupPlanMessage("Claude Code", settingsPath, target, edited != nil, install), nil
	}
	saveSettings := func() error {
		if edited == nil {
			return nil
		}
		latest, err := readRegular(settingsPath)
		if err != nil {
			return err
		}
		if !bytes.Equal(latest, settings) {
			return errors.New("settings.json changed during the installation. Try again")
		}
		return replaceConfig(home, settingsPath, settings, edited)
	}
	if !install {
		// The hook goes first, so it never points at a missing program.
		if err := saveSettings(); err != nil {
			return "", err
		}
		if current == nil && edited == nil {
			return "Lodecut is not installed for Claude Code.", nil
		}
		sweepOldPrograms(folder)
		for _, path := range []string{target, script, record} {
			if err := removeProgram(path); err != nil {
				return "", fmt.Errorf("the hook is removed, but %w. Run uninstall from the downloaded copy", err)
			}
		}
		_ = os.Remove(folder) // only when no kept output remains
		return "Lodecut removed from Claude Code. Other settings and kept output were left alone.", nil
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
	owned.Version, owned.SHA256, owned.Script = 1, digest(program), digest(claudeViewScript)
	if !bytes.Equal(current, program) {
		owned.Before = ""
		if current != nil {
			owned.Before = digest(current)
		}
	}
	for _, rule := range added {
		if !slices.Contains(owned.Rules, rule) {
			owned.Rules = append(owned.Rules, rule)
		}
	}
	if runtime.GOOS == "windows" && !bytes.Equal(oldScript, claudeViewScript) {
		if err := replaceFile(script, claudeViewScript, 0600); err != nil {
			return "", err
		}
	}
	if err := replaceIfChanged(record, encodeRaw(owned), 0600); err != nil {
		return "", err
	}
	if !bytes.Equal(current, program) {
		if err := replaceProgram(target, program); err != nil {
			return "", err
		}
	}
	if err := saveSettings(); err != nil {
		if current == nil {
			_ = os.Remove(target)
			_ = os.Remove(script)
			_ = os.Remove(record)
			_ = os.Remove(folder)
		}
		return "", err
	}
	return "Lodecut installed for Claude Code in " + folder + "." + old.finish(folder) + " Review host hook and permission prompts, then start a new session to use it.", nil
}
