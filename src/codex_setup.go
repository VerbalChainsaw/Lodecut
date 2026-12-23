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
	"path/filepath"
	"runtime"
)

//go:embed SKILL-linux.md
var linuxSkill []byte

func codexSetup(install bool, out, errOut io.Writer) int {
	home := os.Getenv("CODEX_HOME")
	if home == "" {
		u, err := os.UserHomeDir()
		if err != nil {
			fmt.Fprintln(errOut, err)
			return 1
		}
		home = filepath.Join(u, ".codex")
	}
	home, err := filepath.Abs(home)
	if err == nil && runtime.GOOS == "windows" {
		if err = validateNativeStatePath(home); err == nil {
			var msg string
			if msg, err = windowsCodexSetup(home, install, true); err == nil {
				fmt.Fprintln(out, msg)
				msg, err = windowsCodexSetup(home, install, false)
				if err == nil {
					fmt.Fprintln(out, msg)
					return 0
				}
			}
		}
		fmt.Fprintln(errOut, "Lodecut for Codex:", err)
		return 1
	}
	if err == nil {
		_, err = codexSetupAlone(home, install, true)
		if err == nil {
			err = oneInstall(home, install, func() error { _, e := codexSetupAlone(home, install, false); return e })
		}
	}
	if err != nil {
		fmt.Fprintln(errOut, "Lodecut for Codex:", err)
		return 1
	}
	if install {
		fmt.Fprintln(out, "Lodecut installed for Codex. Review its hooks and start a fresh session.")
	} else {
		fmt.Fprintln(out, "Lodecut removed from Codex; stored output remains.")
	}
	return 0
}

type codexInstallReceipt struct {
	Version     int    `json:"version"`
	Binary      string `json:"binary"`
	PriorBinary string `json:"prior_binary,omitempty"`
	Skill       string `json:"skill"`
	PriorSkill  string `json:"prior_skill,omitempty"`
}

func codexSetupAlone(home string, install, preview bool) (note string, failure error) {
	target := filepath.Join(home, "skills", "lodecut-output")
	exe, skill, receipt, path := filepath.Join(target, programName()), filepath.Join(target, "SKILL.md"), filepath.Join(target, ".lodecut-linux-install.json"), filepath.Join(home, "hooks.json")
	if err := validateNativeStatePath(home); err != nil {
		return "", err
	}
	if err := checkConfigDirs(home, target); err != nil {
		return "", err
	}
	// A shared Windows profile is not a Linux profile. Do not displace its adapter.
	if _, err := os.Lstat(filepath.Join(target, "lodecut.exe")); !os.IsNotExist(err) {
		return "", errors.New("Windows Lodecut is present in this profile; use a separate native Linux CODEX_HOME")
	}
	before, err := readRegular(path)
	if err != nil {
		return "", err
	}
	ownedRaw, err := readRegular(receipt)
	if err != nil {
		return "", err
	}
	var owned codexInstallReceipt
	if ownedRaw != nil && (json.Unmarshal(ownedRaw, &owned) != nil || owned.Version != 1) {
		return "", errors.New("invalid Linux installation receipt")
	}
	current, err := readRegular(exe)
	if err != nil {
		return "", err
	}
	priorSkill, err := readRegular(skill)
	if err != nil {
		return "", err
	}
	digest := func(b []byte) string { return fmt.Sprintf("%x", sha256.Sum256(b)) }
	if current != nil && (ownedRaw == nil || digest(current) != owned.Binary && digest(current) != owned.PriorBinary) {
		return "", errors.New("installed executable changed or is unowned; preserve it before upgrading")
	}
	if priorSkill != nil && (ownedRaw == nil || digest(priorSkill) != owned.Skill && digest(priorSkill) != owned.PriorSkill) {
		return "", errors.New("installed SKILL.md changed or is unowned; preserve the edit before upgrading")
	}
	var members, events []jsonMember
	if before != nil {
		members, err = readMembers(bytes.TrimPrefix(before, []byte{0xef, 0xbb, 0xbf}))
		if err != nil {
			return "", err
		}
	}
	if h := getMember(members, "hooks"); h != nil {
		events, err = readMembers(h)
		if err != nil {
			return "", err
		}
	}
	if !install && ownedRaw == nil {
		return "", nil
	}
	command := posixQuote(exe)
	hook := execHook{Type: "command", Command: command, Timeout: 10}
	groups := []hookGroup{{"PreToolUse", "^Bash$", hook}, {"PostToolUse", "^Bash$", hook}, {"SessionStart", "compact", hook}}
	isOurs := func(raw json.RawMessage) bool {
		var h execHook
		return json.Unmarshal(raw, &h) == nil && h.Command == command && len(h.Args) == 0
	}
	events, changed, err := editHooks(events, groups, isOurs, install)
	if err != nil {
		return "", err
	}
	if changed {
		if err := validateConfigBackup(home, path, before); err != nil {
			return "", err
		}
	}
	if preview {
		return setupPlanMessage("Codex", path, exe, changed, install), nil
	}
	save := func() error {
		if !changed {
			return nil
		}
		latest, err := readRegular(path)
		if err != nil {
			return err
		}
		if !bytes.Equal(latest, before) {
			return errors.New("hooks.json changed during installation; retry")
		}
		var data json.RawMessage
		if len(events) > 0 {
			data = writeMembers(events)
		}
		var formatted bytes.Buffer
		if err := json.Indent(&formatted, writeMembers(setMember(members, "hooks", data)), "", "  "); err != nil {
			return err
		}
		formatted.WriteByte('\n')
		return replaceConfig(home, path, before, formatted.Bytes())
	}
	if !install {
		if err := save(); err != nil {
			return "", err
		}
		for _, f := range []string{exe, skill, receipt} {
			if err := os.Remove(f); err != nil && !os.IsNotExist(err) {
				return "", err
			}
		}
		_ = os.Remove(target)
		return "", nil
	}
	src, err := os.Executable()
	if err != nil {
		return "", err
	}
	program, err := os.ReadFile(src)
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(target, 0700); err != nil {
		return "", err
	}
	if st, err := os.Lstat(target); err != nil || !st.IsDir() || st.Mode()&os.ModeSymlink != 0 {
		return "", errors.New("installation target is not a regular directory")
	}
	owned.Version, owned.Binary, owned.Skill = 1, digest(program), digest(linuxSkill)
	if !bytes.Equal(current, program) {
		owned.PriorBinary = ""
		if current != nil {
			owned.PriorBinary = digest(current)
		}
	}
	if !bytes.Equal(priorSkill, linuxSkill) {
		owned.PriorSkill = ""
		if priorSkill != nil {
			owned.PriorSkill = digest(priorSkill)
		}
	}
	if err := replaceIfChanged(receipt, encodeRaw(owned), 0600); err != nil {
		return "", err
	}
	if !bytes.Equal(current, program) {
		if err := replaceProgram(exe, program); err != nil {
			return "", err
		}
	}
	if !bytes.Equal(priorSkill, linuxSkill) {
		if err := replaceFile(skill, linuxSkill, 0600); err != nil {
			return "", err
		}
	}
	return "", save()
}
