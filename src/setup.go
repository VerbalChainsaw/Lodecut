package main

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
)

// Config backups are outside host hook/plugin discovery directories. The copy
// is the most recent displaced file, not a chain of private config snapshots.
func configBackupPath(home, path string) (string, error) {
	rel, err := filepath.Rel(home, path)
	if err != nil || rel == "." || rel == ".." || strings.HasPrefix(rel, ".."+string(os.PathSeparator)) {
		return "", fmt.Errorf("config outside its profile: %s", path)
	}
	return filepath.Join(home, ".lodecut-backups", rel), nil
}
func validateConfigBackup(home, path string, before []byte) error {
	if err := validateNativeStatePath(home); err != nil {
		return err
	}
	if err := checkConfigDirs(home, filepath.Dir(path)); err != nil {
		return err
	}
	if before == nil {
		return nil
	}
	backup, err := configBackupPath(home, path)
	if err != nil {
		return err
	}
	if err := validateNativeStatePath(backup); err != nil {
		return err
	}
	if err := checkConfigDirs(home, filepath.Dir(backup)); err != nil {
		return err
	}
	_, err = readRegular(backup)
	return err
}
func replaceConfig(home, path string, before, after []byte) error {
	if err := validateConfigBackup(home, path, before); err != nil {
		return err
	}
	latest, err := readRegular(path)
	if err != nil {
		return err
	}
	if !sameConfig(latest, before) {
		return fmt.Errorf("%s changed before commit; retry", path)
	}
	if before != nil {
		backup, err := configBackupPath(home, path)
		if err != nil {
			return err
		}
		if err := checkConfigDirs(home, filepath.Dir(backup)); err != nil {
			return err
		}
		if err := os.MkdirAll(filepath.Dir(backup), 0700); err != nil {
			return err
		}
		if err := replaceIfChanged(backup, before, 0600); err != nil {
			return err
		}
		if err := os.Chmod(backup, 0600); err != nil {
			return err
		}
	}
	latest, err = readRegular(path)
	if err != nil {
		return err
	}
	if !sameConfig(latest, before) {
		return fmt.Errorf("%s changed before commit; retry", path)
	}
	if len(after) == 0 {
		if before == nil {
			return nil
		}
		return os.Remove(path)
	}
	if err := checkConfigDirs(home, filepath.Dir(path)); err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return err
	}
	return replaceFile(path, after, 0600)
}

func sameConfig(a, b []byte) bool { return (a == nil) == (b == nil) && bytes.Equal(a, b) }
func checkConfigDirs(home, parent string) error {
	for dir := parent; ; dir = filepath.Dir(dir) {
		info, err := os.Lstat(dir)
		if err == nil && (!info.IsDir() || info.Mode()&os.ModeSymlink != 0) {
			return fmt.Errorf("%s is not a regular directory", dir)
		}
		if err != nil && !os.IsNotExist(err) {
			return err
		}
		if dir == home {
			return nil
		}
		if dir == filepath.Dir(dir) {
			return fmt.Errorf("configuration directory is not under %s", home)
		}
	}
}
func replaceIfChanged(path string, data []byte, mode os.FileMode) error {
	before, err := readRegular(path)
	if err != nil {
		return err
	}
	if sameConfig(before, data) {
		return nil
	}
	return replaceFile(path, data, mode)
}

func setupPlanMessage(label, config, exe string, change, install bool) string {
	status := "will keep " + config + " unchanged"
	if change {
		status = "will update " + config + " (one previous copy in profile/.lodecut-backups if it exists)"
	}
	action := "install/upgrade"
	if !install {
		action = "remove owned adapter (retain saved output)"
	}
	return fmt.Sprintf("%s: %s; %s; managed runtime %s", label, action, status, exe)
}

type setupHost struct {
	name, home, command string
	present             bool
}

func setupHosts(user string) ([]setupHost, error) {
	codex := homeFrom("CODEX_HOME", ".codex")(user)
	claude := homeFrom("CLAUDE_CONFIG_DIR", ".claude")(user)
	hosts := []setupHost{{name: "codex", home: codex, command: "codex"}, {name: "claude", home: claude, command: "claude"}}
	names := make([]string, 0, len(agentTargets))
	for name := range agentTargets {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		hosts = append(hosts, setupHost{name: name, home: agentTargets[name].home(user), command: name})
	}
	for i, h := range hosts {
		abs, err := filepath.Abs(h.home)
		if err != nil {
			return nil, err
		}
		hosts[i].home = abs
		info, err := os.Stat(abs)
		hosts[i].present = err == nil && info.IsDir()
		if _, err := exec.LookPath(h.command); err == nil {
			hosts[i].present = true
		}
	}
	return hosts, nil
}

// User executes this command from an extracted Core package on Windows.
// Reuse the existing PowerShell installer's exact 1.4 migration and ownership
// contract rather than introducing a second writer for Windows Codex.
func windowsCodexSetup(home string, install, preview bool) (string, error) {
	const usage = "Windows Codex setup needs the complete extracted Core package; open its folder and run .\\src\\lodecut.exe setup (preview), then setup install/remove as needed"
	if !strings.EqualFold(filepath.Base(appDir()), "src") {
		return "", fmt.Errorf("%s", usage)
	}
	path := filepath.Join(filepath.Dir(appDir()), "scripts", "install.ps1")
	if _, err := os.Stat(path); err != nil {
		return "", fmt.Errorf("%s: %w", usage, err)
	}
	args := []string{"-NoProfile", "-NonInteractive", "-File", path, "-CodexHome", home}
	if !install {
		args = append(args, "-Uninstall")
	}
	if preview {
		args = append(args, "-Plan")
	}
	cmd := exec.Command("pwsh", args...)
	b, err := cmd.CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("Windows Codex setup: %w: %s", err, strings.TrimSpace(string(b)))
	}
	return strings.TrimSpace(string(b)), nil
}

func configureHost(h setupHost, user string, install, preview bool) (string, error) {
	if err := validateNativeStatePath(h.home); err != nil {
		return "", err
	}
	if err := checkConfigDirs(h.home, h.home); err != nil {
		return "", err
	}
	switch h.name {
	case "codex":
		if runtime.GOOS == "windows" {
			return windowsCodexSetup(h.home, install, preview)
		}
		if preview {
			return codexSetupAlone(h.home, install, true)
		}
		err := oneInstall(h.home, install, func() error { _, e := codexSetupAlone(h.home, install, false); return e })
		return "Codex updated; review host hooks and start a new session.", err
	case "claude":
		if preview {
			return claudeSetupAlone(h.home, install, true)
		}
		return claudeSetupIn(h.home, install)
	default:
		if preview {
			return agentSetupAlone(user, h.name, install, true, true)
		}
		if install {
			if err := os.MkdirAll(h.home, 0700); err != nil {
				return "", err
			}
		}
		return agentSetupIn(user, h.name, install)
	}
}

func setupCommand(args []string, out, errOut io.Writer) int {
	install, plan := true, true
	if len(args) > 0 {
		switch args[0] {
		case "plan":
			args = args[1:]
			if len(args) > 0 && (args[0] == "install" || args[0] == "remove" || args[0] == "uninstall") {
				install = args[0] == "install"
				args = args[1:]
			}
		case "install":
			plan = false
			args = args[1:]
		case "remove", "uninstall":
			install, plan = false, false
			args = args[1:]
		default:
			fmt.Fprintln(errOut, "usage: setup [plan [install|remove] | install | remove] [host ...]")
			return 2
		}
	}
	user, err := os.UserHomeDir()
	if err != nil {
		fmt.Fprintln(errOut, err)
		return 1
	}
	user, err = filepath.Abs(user)
	if err != nil {
		fmt.Fprintln(errOut, err)
		return 1
	}
	hosts, err := setupHosts(user)
	if err != nil {
		fmt.Fprintln(errOut, err)
		return 1
	}
	wanted := map[string]bool{}
	for _, name := range args {
		wanted[name] = true
	}
	var chosen []setupHost
	missing := false
	for _, h := range hosts {
		if len(args) > 0 && !wanted[h.name] {
			continue
		}
		delete(wanted, h.name)
		if !h.present {
			if len(args) > 0 && install && !plan {
				fmt.Fprintf(errOut, "%s: requested host has no detected profile or CLI. Open or install the host first; no hosts updated.\n", h.name)
				missing = true
			} else {
				fmt.Fprintf(out, "%s: not detected (no profile or CLI); skipped\n", h.name)
			}
			continue
		}
		chosen = append(chosen, h)
	}
	if len(wanted) != 0 {
		for k := range wanted {
			fmt.Fprintln(errOut, "Unknown host:", k)
		}
		return 2
	}
	if missing {
		return 1
	}
	if len(chosen) == 0 {
		fmt.Fprintln(out, "No matching supported agent profiles found. Open the host once, then retry.")
		return 0
	}
	failed := false
	for _, h := range chosen {
		msg, e := configureHost(h, user, install, true)
		if e != nil {
			fmt.Fprintf(errOut, "%s: %v\n", h.name, e)
			failed = true
			continue
		}
		if msg == "" {
			msg = h.name + ": no owned configuration to remove"
		}
		fmt.Fprintln(out, msg)
	}
	if failed {
		return 1
	} // do not start actual configuration with an invalid plan
	if plan {
		fmt.Fprintln(out, "Preview only; no settings changed. Use setup install or setup remove to apply.")
		return 0
	}
	for _, h := range chosen {
		msg, e := configureHost(h, user, install, false)
		if e != nil {
			fmt.Fprintf(errOut, "%s: %v (earlier listed hosts may already be updated)\n", h.name, e)
			return 1
		}
		fmt.Fprintln(out, msg)
	}
	return 0
}
