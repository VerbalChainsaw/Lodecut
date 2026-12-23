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
	"strings"
)

// Install for Claude Code: one executable in its own folder and one hook in
// the user's settings.json. The Codex installation is separate, and neither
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
	for decoder.More() {
		key, err := decoder.Token()
		if err != nil {
			return nil, err
		}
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

// Return settings.json with this adapter's hook added or removed. Everything
// else stays, and settings with an unexpected structure are refused.
func editClaudeSettings(raw []byte, exe string, install bool) ([]byte, error) {
	raw = bytes.TrimSpace(bytes.TrimPrefix(raw, []byte{0xef, 0xbb, 0xbf}))
	if len(raw) == 0 {
		raw = []byte("{}")
	}
	settings, err := readMembers(raw)
	if err != nil {
		return nil, fmt.Errorf("settings.json: %w", err)
	}
	var events []jsonMember
	if value := getMember(settings, "hooks"); value != nil {
		if events, err = readMembers(value); err != nil {
			return nil, fmt.Errorf("settings.json hooks: %w", err)
		}
	}
	var groups, kept []json.RawMessage
	if value := getMember(events, "PostToolUse"); value != nil {
		if err := json.Unmarshal(value, &groups); err != nil {
			return nil, fmt.Errorf("settings.json PostToolUse: %w", err)
		}
	}
	present := false
	for _, group := range groups {
		members, err := readMembers(group)
		if err != nil {
			return nil, fmt.Errorf("settings.json PostToolUse: %w", err)
		}
		var hooks, others []json.RawMessage
		if err := json.Unmarshal(getMember(members, "hooks"), &hooks); err != nil {
			return nil, fmt.Errorf("settings.json PostToolUse: %w", err)
		}
		for _, hook := range hooks {
			if !isClaudeHook(hook, exe) {
				others = append(others, hook)
			}
		}
		if len(others) == len(hooks) {
			kept = append(kept, group)
			continue
		}
		present = true
		if len(others) > 0 {
			kept = append(kept, writeMembers(setMember(members, "hooks", encodeRaw(others))))
		}
	}
	if install == present {
		return nil, nil // nothing to change
	}
	if install {
		kept = append(groups, encodeRaw(struct {
			Matcher string `json:"matcher"`
			Hooks   []any  `json:"hooks"`
		}{"Bash|PowerShell", []any{struct {
			Type    string   `json:"type"`
			Command string   `json:"command"`
			Args    []string `json:"args"`
			Timeout int      `json:"timeout"`
		}{"command", exe, []string{"claude-hook"}, 10}}}))
	}
	if len(kept) > 0 {
		events = setMember(events, "PostToolUse", encodeRaw(kept))
	} else {
		events = setMember(events, "PostToolUse", nil)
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
	return os.Rename(temp.Name(), path)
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
		fmt.Fprintln(errOut, "RTK-Codex for Claude Code:", err)
		return 1
	}
	fmt.Fprintln(out, message)
	return 0
}

func claudeSetupIn(home string, install bool) (string, error) {
	home, err := filepath.Abs(home)
	if err != nil {
		return "", err
	}
	folder := filepath.Join(home, "rtk-output")
	target, record := filepath.Join(folder, "rtk-codex.exe"), filepath.Join(folder, ".rtk-install.json")
	settingsPath := filepath.Join(home, "settings.json")
	settings, err := readRegular(settingsPath)
	if err != nil {
		return "", err
	}
	edited, err := editClaudeSettings(settings, target, install)
	if err != nil {
		return "", err
	}
	digest := func(data []byte) string { return fmt.Sprintf("%x", sha256.Sum256(data)) }
	var owned struct {
		Version int    `json:"version"`
		SHA256  string `json:"sha256"`
		Before  string `json:"before"` // still in place if an upgrade was cut off
	}
	current, err := readRegular(target)
	if err != nil {
		return "", err
	}
	recorded, err := readRegular(record)
	if err != nil {
		return "", err
	}
	if current != nil && (json.Unmarshal(recorded, &owned) != nil || owned.Version != 1 || owned.SHA256 != digest(current) && owned.Before != digest(current)) {
		return "", fmt.Errorf("%s was not installed by this program or has changed since. Move it away first", target)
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
		return replaceFile(settingsPath, edited, 0600)
	}
	if !install {
		// The hook goes first, so it never points at a missing program.
		if err := saveSettings(); err != nil {
			return "", err
		}
		if current == nil && edited == nil {
			return "RTK-Codex is not installed for Claude Code.", nil
		}
		for _, path := range []string{target, record} {
			if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
				return "", fmt.Errorf("the hook is removed, but %w. Run uninstall from the downloaded copy", err)
			}
		}
		_ = os.Remove(folder) // only when no kept output remains
		return "RTK-Codex removed from Claude Code. Other settings and kept output were left alone.", nil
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
	owned.Version, owned.SHA256, owned.Before = 1, digest(program), ""
	if current != nil {
		owned.Before = digest(current)
	}
	if err := replaceFile(record, encodeRaw(owned), 0600); err != nil {
		return "", err
	}
	if !bytes.Equal(current, program) {
		if err := replaceFile(target, program, 0700); err != nil {
			return "", err
		}
	}
	if err := saveSettings(); err != nil {
		if current == nil {
			_ = os.Remove(target)
			_ = os.Remove(record)
			_ = os.Remove(folder)
		}
		return "", err
	}
	return "RTK-Codex installed for Claude Code in " + folder + ". Start a new session to use it.", nil
}
