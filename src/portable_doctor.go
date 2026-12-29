package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
)

type doctorTarget struct{ name, profile, config, binary string }

func doctorTargets() []doctorTarget {
	home, err := os.UserHomeDir()
	if err != nil || !filepath.IsAbs(home) {
		return nil
	}
	codex := homeFrom("CODEX_HOME", ".codex")(home)
	claude := homeFrom("CLAUDE_CONFIG_DIR", ".claude")(home)
	targets := []doctorTarget{
		{"codex", codex, filepath.Join(codex, "hooks.json"), filepath.Join(codex, "skills", "lodecut-output", programName())},
		{"claude", claude, filepath.Join(claude, "settings.json"), filepath.Join(claude, "lodecut-output", programName())},
	}
	names := make([]string, 0, len(agentTargets))
	for name := range agentTargets {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		a := agentTargets[name]
		profile := a.home(home)
		targets = append(targets, doctorTarget{name, profile, filepath.Join(profile, filepath.FromSlash(a.file)), filepath.Join(home, agentFolder, programName())})
	}
	return targets
}

func isDoctorJSONObject(name string, data []byte) bool {
	if name != "codex" {
		data = emptySettingsObject(data)
	}
	_, err := readMembers(bytes.TrimPrefix(data, []byte{0xef, 0xbb, 0xbf}))
	return err == nil
}

// Compare the installed executable to the receipt rather than trusting a filename.
func doctorReceipt(t doctorTarget) (string, bool) {
	folder := filepath.Dir(t.binary)
	record := ".lodecut-install.json"
	if t.name == "codex" && runtime.GOOS != "windows" {
		record = ".lodecut-linux-install.json"
	}
	path := filepath.Join(folder, record)
	info, err := os.Lstat(path)
	if os.IsNotExist(err) {
		return "", false
	}
	if err != nil || !info.Mode().IsRegular() || info.Size() > 1024*1024 {
		return "", true
	}
	b, err := readRegular(path)
	if err != nil || len(b) == 0 || len(b) > 1024*1024 {
		return "", true
	}
	var receipt struct {
		Version int               `json:"version"`
		SHA256  string            `json:"sha256"`
		Binary  string            `json:"binary"`
		Files   map[string]string `json:"files"`
		Agents  []string          `json:"agents"`
	}
	if json.Unmarshal(b, &receipt) != nil || receipt.Version != 1 {
		return "", true
	}
	expected := receipt.SHA256
	if t.name == "codex" {
		if runtime.GOOS == "windows" {
			expected = receipt.Files[programName()]
		} else {
			expected = receipt.Binary
		}
	}
	if t.name != "codex" && t.name != "claude" {
		found := false
		for _, a := range receipt.Agents {
			if a == t.name {
				found = true
			}
		}
		if !found {
			return "", false
		}
	}
	return expected, true
}

func doctorBinaryReceipt(t doctorTarget, expected string) bool {
	f, err := os.Open(t.binary)
	if err != nil {
		return false
	}
	defer f.Close()
	digest := sha256.New()
	if _, err := io.Copy(digest, f); err != nil {
		return false
	}
	return expected != "" && strings.EqualFold(fmt.Sprintf("%x", digest.Sum(nil)), expected)
}

// Verify the windowless hook is the exact unsigned console executable with only
// its PE subsystem changed. A separate CLI retains terminal exit semantics.
func doctorWindowlessHook(console, hook string) bool {
	a, err := readRegular(console)
	if err != nil || len(a) < 256 || string(a[:2]) != "MZ" {
		return false
	}
	b, err := readRegular(hook)
	if err != nil || len(a) != len(b) {
		return false
	}
	pe := int(binary.LittleEndian.Uint32(a[60:64]))
	if pe < 64 || pe > len(a)-184 || !bytes.Equal(a[pe:pe+4], []byte{'P', 'E', 0, 0}) {
		return false
	}
	off := pe + 24 + 68
	if binary.LittleEndian.Uint16(a[off:off+2]) != 3 {
		return false
	}
	a[off] = 2
	return bytes.Equal(a, b)
}

// Check the installer schema in memory: a marker can outlive a missing event.
func doctorConfiguration(t doctorTarget, data []byte) bool {
	if t.name == "claude" {
		change, _, err := editClaudeSettings(data, t.binary, nil, true)
		return err == nil && change == nil
	}
	if a := agentTargets[t.name]; a != nil {
		change, err := a.edit(data, t.config, t.binary, true)
		if a.text != nil && err == nil {
			return bytes.Equal(bytes.ReplaceAll(data, []byte("\r\n"), []byte("\n")), bytes.ReplaceAll(a.text(t.binary), []byte("\r\n"), []byte("\n")))
		}
		return err == nil && change == nil
	}
	var c struct {
		Hooks map[string][]struct {
			Matcher string
			Hooks   []execHook
		}
	}
	if json.Unmarshal(bytes.TrimPrefix(data, []byte{0xef, 0xbb, 0xbf}), &c) != nil {
		return false
	}
	cmd := posixQuote(t.binary)
	if runtime.GOOS == "windows" {
		hook := filepath.Join(filepath.Dir(t.binary), "lodecut-hook.exe")
		if !doctorWindowlessHook(t.binary, hook) {
			return false
		}
		cmd = filepath.ToSlash(hook)
		if !claudePlainPath.MatchString(strings.ReplaceAll(cmd, "~", "_")) {
			cmd = filepath.Join(os.Getenv("SystemRoot"), "System32", "cmd.exe") + " /d /c \"" + cmd + "\""
		}
	}
	for event, matcher := range map[string]string{"PreToolUse": "^Bash$", "PostToolUse": "^Bash$", "SessionStart": "compact"} {
		count, correct := 0, 0
		for _, g := range c.Hooks[event] {
			for _, h := range g.Hooks {
				match := h.Command == cmd
				if runtime.GOOS == "windows" {
					match = strings.EqualFold(filepath.ToSlash(h.Command), filepath.ToSlash(cmd))
				}
				if match {
					count++
					if h.Type == "command" && len(h.Args) == 0 && g.Matcher == matcher {
						correct++
					}
				}
			}
		}
		if count != 1 || correct != 1 {
			return false
		}
	}
	return true
}

// Check the executable ordinary users actually resolve, not just isolated
// profile receipts. A versioned package can be invoked directly without
// becoming the user CLI. Compare PATH to registered (unmodified) host bytes.
func doctorCLIPath(out io.Writer) bool {
	targets := doctorTargets()
	expected := map[string]bool{}
	for _, t := range targets {
		digest, registered := doctorReceipt(t)
		if registered && digest != "" && doctorBinaryReceipt(t, digest) {
			expected[strings.ToLower(digest)] = true
		}
	}
	if len(expected) == 0 {
		fmt.Fprintln(out, "CLI PATH: no verified managed host to compare against.")
		return true
	}
	if len(expected) != 1 {
		fmt.Fprintln(out, "CLI PATH: managed host executables differ; reconcile installed versions before upgrading.")
		return false
	}
	resolved, err := exec.LookPath(programName())
	if err != nil {
		fmt.Fprintln(out, "CLI PATH: program absent or not a supported absolute executable; install the canonical CLI.")
		return false
	}
	for digest := range expected {
		if !doctorBinaryReceipt(doctorTarget{binary: resolved}, digest) {
			fmt.Fprintln(out, "CLI PATH: executable differs from managed host payload; reconcile the canonical CLI, then refresh inherited shell sessions.")
			return false
		}
	}
	fmt.Fprintln(out, "CLI PATH: resolved executable matches verified managed host payload.")
	return true
}

// Read-only and intentionally does not echo paths, settings, credentials,
// hook commands, recall entries or observed output.
func runDoctor(args []string, out, errOut io.Writer) int {
	selected := ""
	if len(args) == 2 && args[0] == "--host" {
		selected = args[1]
		if selected != "codex" && selected != "claude" && agentTargets[selected] == nil {
			fmt.Fprintln(errOut, "No automatically configured host with that name. See setup hosts for native and standalone routes.")
			return 2
		}
	} else if len(args) != 0 {
		fmt.Fprintln(errOut, "usage: lodecut doctor [--host HOST]")
		return 2
	}
	fmt.Fprintf(out, "Lodecut doctor: %s/%s; local only, no agent calls\n", runtime.GOOS, runtime.GOARCH)
	issues := 0
	if selected == "" && !doctorCLIPath(out) {
		issues++
	}
	if hookObservationDisabled() {
		fmt.Fprintln(out, "Observations: disabled by environment. Unset LODECUT_OBSERVE_DISABLE/LODECUT_DISABLE only if you intend to enable.")
		issues++
	} else {
		fmt.Fprintln(out, "Observations: enabled (native/host coverage varies).")
	}
	if recallDisabled() {
		fmt.Fprintln(out, "Recall: disabled by environment; check LODECUT_RECALL_DISABLE and legacy RTK_RECALL/RTK_TEE before using stored output.")
		issues++
	}
	if err := validateNativeStatePath(recallDir()); err != nil {
		fmt.Fprintln(out, "Local state: unavailable or on a shared/non-native filesystem. Set LODECUT_STATE_DIR to an absolute native local directory; WSL and Windows keep separate stores.")
		issues++
	} else if info, err := os.Lstat(recallDir()); err == nil && (!info.IsDir() || info.Mode()&os.ModeSymlink != 0) {
		fmt.Fprintln(out, "Local state: path is not a regular directory. Preserve it and move LODECUT_STATE_DIR to a native local directory.")
		issues++
	} else if err != nil && !os.IsNotExist(err) {
		fmt.Fprintln(out, "Local state: inaccessible. Check ownership or use a separate native directory.")
		issues++
	} else {
		fmt.Fprintln(out, "Local state: native path; no writes performed.")
	}
	if home, err := os.UserHomeDir(); err == nil {
		if hosts, err := setupHosts(home); err == nil {
			fmt.Fprintln(out, "Host discovery (local; no launch or model calls):")
			for _, h := range hosts {
				if selected == "" || h.name == selected {
					fmt.Fprintf(out, "%s: %s\n", h.name, setupHostDescription(h))
				}
			}
			if selected == "" {
				reportUnsupportedHosts(home, out)
			}
		} else {
			fmt.Fprintln(out, "Host discovery unavailable; verify the native profile location.")
			issues++
		}
	} else {
		fmt.Fprintln(out, "User profile unavailable; cannot verify native setup.")
		issues++
	}
	foundSelected := false
	for _, t := range doctorTargets() {
		if selected != "" && selected != t.name {
			continue
		}
		foundSelected = true
		fmt.Fprintf(out, "%s: ", t.name)
		expected, registered := doctorReceipt(t)
		p, err := os.Stat(t.profile)
		if os.IsNotExist(err) {
			if registered {
				fmt.Fprintln(out, "installation receipt remains but profile is missing. Restore the profile before setup.")
				issues++
				continue
			}
			fmt.Fprintln(out, "profile absent (not installed or not initialized); open the app once before setup.")
			if selected != "" {
				issues++
			}
			continue
		}
		if err != nil || !p.IsDir() || validateNativeStatePath(t.profile) != nil || checkConfigDirs(t.profile, filepath.Dir(t.config)) != nil {
			fmt.Fprintln(out, "profile inaccessible or non-native, or a linked directory below it; use a separate native profile.")
			issues++
			continue
		}
		before, err := os.Lstat(t.config)
		if os.IsNotExist(err) {
			if registered {
				fmt.Fprintln(out, "installation receipt remains but configuration is missing. Preview setup, then reinstall this host.")
				issues++
				continue
			}
			fmt.Fprintln(out, "no Lodecut configuration; run lodecut setup to preview, then setup install.")
			if selected != "" {
				issues++
			}
			continue
		}
		if err != nil || !before.Mode().IsRegular() || before.Size() > 4*1024*1024 {
			fmt.Fprintln(out, "configuration not safely readable; fix or restore it before setup.")
			issues++
			continue
		}
		f, err := os.Open(t.config)
		if err != nil {
			fmt.Fprintln(out, "configuration inaccessible; check ownership.")
			issues++
			continue
		}
		stat, err := f.Stat()
		if err != nil || !os.SameFile(before, stat) {
			f.Close()
			fmt.Fprintln(out, "configuration changed during inspection; rerun doctor.")
			issues++
			continue
		}
		data, err := io.ReadAll(io.LimitReader(f, 4*1024*1024+1))
		f.Close()
		if err != nil || len(data) > 4*1024*1024 {
			fmt.Fprintln(out, "configuration not safely readable; preserve before repair.")
			issues++
			continue
		}
		if strings.EqualFold(filepath.Ext(t.config), ".json") && !isDoctorJSONObject(t.name, data) {
			fmt.Fprintln(out, "configuration is not valid JSON. Restore/fix it before setup; no changes made.")
			issues++
			continue
		}
		if !bytes.Contains(bytes.ToLower(data), []byte("lodecut")) {
			if registered {
				fmt.Fprintln(out, "installation receipt remains but adapter registration is missing. Preview setup, then reinstall this host.")
				issues++
				continue
			}
			fmt.Fprintln(out, "no Lodecut marker detected. Run lodecut setup to preview, then setup install.")
			if selected != "" {
				issues++
			}
			continue
		}
		info, err := os.Lstat(t.binary)
		if err != nil || !info.Mode().IsRegular() || info.Size() == 0 || runtime.GOOS != "windows" && info.Mode().Perm()&0111 == 0 {
			fmt.Fprintln(out, "Lodecut marker found but native executable missing/not executable. Use matching package and lodecut setup install.")
			issues++
			continue
		}
		if !registered || !doctorBinaryReceipt(t, expected) {
			fmt.Fprintln(out, "Lodecut marker and binary present, but installation receipt or hash is missing/mismatched. Preserve edits; use the matching package setup preview.")
			issues++
			continue
		}
		if !doctorConfiguration(t, data) {
			fmt.Fprintln(out, "adapter configuration incomplete, edited or out of date. Preserve custom settings, review setup preview and repair the indicated host.")
			issues++
			continue
		}
		fmt.Fprintln(out, "Lodecut marker and native executable match the installation receipt; check app hook enable/trust status and open a fresh session. Marker is not proof of active native hooks.")
	}
	if selected != "" {
		if !foundSelected {
			fmt.Fprintln(out, "Selected profile could not be resolved; no files changed.")
			return 1
		}
		if issues > 0 {
			fmt.Fprintf(out, "%s: %d local configuration/state item(s) need attention. No files changed.\n", selected, issues)
			return 1
		}
		fmt.Fprintf(out, "%s: local configuration and runtime receipt verified. Host trust/loading not verified. Run doctor without --host for historical receipt coverage.\n", selected)
		return 0
	}
	_, coverage := collectSavings()
	fmt.Fprintf(out, "Receipt files readable: %d; rejected rows or inaccessible files: %d; near daily cap: %d. Run lodecut savings for accounting.\n", coverage.files, coverage.rejected, coverage.clipped)
	if coverage.rejected > 0 || coverage.clipped > 0 {
		fmt.Fprintln(out, "Coverage warnings: preserve existing logs, use native local state, and check permissions/cap. Missing receipts do not imply a failed producer.")
		issues++
	}
	issues += processLifecycleReport(out)
	if issues > 0 {
		fmt.Fprintf(out, "%d item(s) need attention. No files changed.\n", issues)
		return 1
	}
	fmt.Fprintln(out, "No local configuration or receipt-file problems detected. No files changed.")
	return 0
}
