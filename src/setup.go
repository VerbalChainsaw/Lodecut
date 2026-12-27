package main

import (
	"bytes"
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
		if err == nil && dir == home && info.Mode()&(os.ModeSymlink|os.ModeIrregular) != 0 {
			// Only the profile root may be a link or a junction. Retain the logical path
			// for hook identity; callers validate its native filesystem.
			info, err = os.Stat(dir)
			if err != nil {
				return err
			}
		}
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
	name, home, command                     string
	present, profile, nativeCLI, foreignCLI bool
}

// A Windows executable/shim inherited through WSL PATH is not a native
// Linux host. Verify the physical executable path, never launch it merely
// for discovery. A local profile alone still cannot establish a running app.
func detectNativeCLI(command string) (native, foreign bool) {
	path, err := exec.LookPath(command)
	if err != nil {
		return false, false
	}
	path, err = filepath.Abs(path)
	if err != nil || validateNativeStatePath(path) != nil {
		return false, true
	}
	if runtime.GOOS != "windows" {
		resolved, err := filepath.EvalSymlinks(path)
		if err != nil || strings.EqualFold(filepath.Ext(resolved), ".exe") {
			return false, true
		}
		f, err := os.Open(resolved)
		if err != nil {
			return false, false
		}
		var magic [2]byte
		n, _ := f.Read(magic[:])
		f.Close()
		if n == 2 && magic == [2]byte{'M', 'Z'} {
			return false, true
		}
	}
	return true, false
}

func (h setupHost) discovery() string {
	profile := "profile absent"
	if h.profile {
		profile = "profile present"
	}
	cli := "CLI not on native PATH"
	if h.nativeCLI {
		cli = "native CLI on PATH (not a hook/session check)"
	}
	if h.foreignCLI {
		cli = "foreign/non-native CLI on PATH ignored"
	}
	return profile + "; " + cli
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
		hosts[i].profile = err == nil && info.IsDir()
		hosts[i].nativeCLI, hosts[i].foreignCLI = detectNativeCLI(h.command)
		hosts[i].present = hosts[i].profile || hosts[i].nativeCLI
	}
	return hosts, nil
}

type unsupportedHost struct{ name, command, home, detail string }

func unsupportedHosts(user string) []unsupportedHost {
	return []unsupportedHost{
		{"deepseek", "dsh", homeFrom("DSH_HOME", ".dsh")(user), "DSH (DeepSeek Harness), not a standalone DeepSeek model CLI. Explicit opt-in adapter: setup dsh prepare OUTPUT_DIRECTORY; no automatic profile mutation. Existing native RTK Workbench must not be stacked with Lodecut."},
		{"hermes", "hermes", homeFrom("HERMES_HOME", ".hermes")(user), "Hermes Agent: no qualified native result replacement; explicit Lodecut CLI only. No generic automatic filter."},
	}
}
func reportUnsupportedHosts(user string, out io.Writer) {
	for _, h := range unsupportedHosts(user) {
		info, err := os.Stat(h.home)
		native, foreign := detectNativeCLI(h.command)
		d := setupHost{profile: err == nil && info.IsDir(), nativeCLI: native, foreignCLI: foreign}
		fmt.Fprintf(out, "%s: %s; %s", h.name, d.discovery(), h.detail)
		if h.name == "deepseek" && validateNativeStatePath(h.home) == nil {
			workbench := filepath.Join(h.home, "profiles", "web", "node_modules", "dsh-rtk-workbench", "package.json")
			if info, err := os.Stat(workbench); err == nil && info.Mode().IsRegular() {
				fmt.Fprint(out, " Workbench package present in the web profile (not proof enabled/loaded).")
			}
		}
		fmt.Fprintln(out)
	}
}
func setupHostMode(h setupHost) string {
	if h.name == "gemini" {
		return "observe-only"
	}
	return "automatic-adapter"
}

func setupHostDescription(h setupHost) string {
	if setupHostMode(h) == "observe-only" {
		return h.discovery() + "; observe-only (native deny changes successful result to failure)"
	}
	return h.discovery() + "; automatic adapter available; verify host hook loading separately"
}

// Detection is deliberately not a health or activation claim. The same native
// discovery used by setup and doctor drives the machine-readable client list.
// No paths, config bodies, credentials or output records leave this boundary.
func reportSetupHostsJSON(user string, hosts []setupHost, out io.Writer) error {
	type hostRecord struct {
		Name        string `json:"name"`
		Profile     bool   `json:"profile_present"`
		NativeCLI   bool   `json:"native_cli_on_path"`
		ForeignCLI  bool   `json:"foreign_cli_on_path"`
		Mode        string `json:"mode"`
		Description string `json:"description"`
		Setup       string `json:"setup,omitempty"`
	}
	rows := make([]hostRecord, 0, len(hosts)+2)
	for _, h := range hosts {
		rows = append(rows, hostRecord{h.name, h.profile, h.nativeCLI, h.foreignCLI, setupHostMode(h), setupHostDescription(h), "lodecut setup plan install " + h.name})
	}
	for _, h := range unsupportedHosts(user) {
		info, err := os.Stat(h.home)
		native, foreign := detectNativeCLI(h.command)
		mode, setup := "standalone-only", ""
		if h.name == "deepseek" {
			mode, setup = "explicit-opt-in", "lodecut setup dsh prepare OUTPUT_DIRECTORY"
		}
		rows = append(rows, hostRecord{h.name, err == nil && info.IsDir(), native, foreign, mode, h.detail, setup})
	}
	return json.NewEncoder(out).Encode(struct {
		Schema   int          `json:"schema_version"`
		OS       string       `json:"os"`
		Arch     string       `json:"arch"`
		Proof    string       `json:"proof"`
		Fallback string       `json:"standalone_fallback"`
		Hosts    []hostRecord `json:"hosts"`
	}{1, runtime.GOOS, runtime.GOARCH, "discovery-only; not loaded or live", "lodecut run [--raw] [--] EXECUTABLE [ARGS...]", rows})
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
	hostList, hostJSON := false, false
	if len(args) > 0 {
		switch args[0] {
		case "dsh":
			if len(args) != 3 || args[1] != "prepare" {
				fmt.Fprintln(errOut, "usage: setup dsh prepare OUTPUT_DIRECTORY")
				return 2
			}
			return prepareDSH(args[2], out, errOut)
		case "hosts":
			hostJSON = len(args) == 2 && args[1] == "--json"
			if len(args) != 1 && !hostJSON {
				fmt.Fprintln(errOut, "usage: setup hosts [--json]")
				return 2
			}
			hostList = true
			args = nil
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
			fmt.Fprintln(errOut, "usage: setup [hosts | plan [install|remove] | install | remove] [host ...]")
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
	if hostList {
		if hostJSON {
			if err := reportSetupHostsJSON(user, hosts, out); err != nil {
				fmt.Fprintln(errOut, err)
				return 1
			}
			return 0
		}
		for _, h := range hosts {
			fmt.Fprintf(out, "%s: %s\n", h.name, setupHostDescription(h))
		}
		reportUnsupportedHosts(user, out)
		fmt.Fprintln(out, "Preview configuration: setup [plan] install HOST; apply explicitly with setup install HOST. No settings changed.")
		fmt.Fprintln(out, "Every shell-capable client: lodecut run [--raw] [--] EXECUTABLE [ARGS...] (explicit CLI, not automatic hook support).")
		return 0
	}
	wanted := map[string]bool{}
	for _, name := range args {
		if name == "dsh" {
			name = "deepseek"
		}
		for _, unsupported := range unsupportedHosts(user) {
			if name == unsupported.name {
				fmt.Fprintf(errOut, "%s: %s No hosts updated.\n", name, unsupported.detail)
				return 1
			}
		}
		wanted[name] = true
	}
	if len(args) == 0 {
		reportUnsupportedHosts(user, out)
	}
	// Removed native client folders can leave a shared owned adapter behind.
	// Include known receipt owners in an unfiltered removal, without treating
	// them as present clients for installation/discovery.
	staleOwned := map[string]bool{}
	if !install && len(args) == 0 {
		if err := validateNativeStatePath(user); err != nil {
			fmt.Fprintln(errOut, err)
			return 1
		}
		path := filepath.Join(user, agentFolder, ".lodecut-install.json")
		if err := checkConfigDirs(user, filepath.Dir(path)); err != nil {
			fmt.Fprintln(errOut, err)
			return 1
		}
		data, err := readRegular(path)
		if err != nil {
			fmt.Fprintln(errOut, err)
			return 1
		}
		if data != nil {
			var receipt struct {
				Version int
				Agents  []string
			}
			if json.Unmarshal(data, &receipt) != nil || receipt.Version != 1 {
				fmt.Fprintln(errOut, "Invalid shared adapter ownership receipt:", path)
				return 1
			}
			for _, name := range receipt.Agents {
				staleOwned[name] = true
			}
		}
	}
	var chosen []setupHost
	missing := false
	for _, h := range hosts {
		if len(args) > 0 && !wanted[h.name] {
			continue
		}
		delete(wanted, h.name)
		fmt.Fprintf(out, "%s: %s\n", h.name, setupHostDescription(h))
		// An explicit host may be a Desktop or custom profile without a
		// PATH CLI. Automatic install must not treat stale profile folders
		// or inherited Windows executables as verified native clients.
		if install && len(args) == 0 && !h.nativeCLI {
			fmt.Fprintf(out, "%s: automatic install skipped; use explicit setup install %s only for the intended active native profile.\n", h.name, h.name)
			continue
		}
		if install && h.foreignCLI {
			fmt.Fprintf(errOut, "%s: only a foreign CLI is on PATH; select its native runtime or correct PATH first. No hosts updated.\n", h.name)
			missing = true
			continue
		}
		if !h.present && (install || len(args) == 0 && !staleOwned[h.name]) {
			if len(args) > 0 && install {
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
		fmt.Fprintln(out, "No matching supported native CLI/profile selected. Review setup hosts, then choose the actual native host.")
		if install && !plan {
			return 1
		}
		return 0
	}
	for i, h := range chosen {
		for _, other := range chosen[:i] {
			left, right := filepath.Clean(h.home), filepath.Clean(other.home)
			if runtime.GOOS == "windows" {
				left, right = strings.ToLower(left), strings.ToLower(right)
			}
			a, aErr := os.Stat(h.home)
			b, bErr := os.Stat(other.home)
			if left == right || aErr == nil && bErr == nil && os.SameFile(a, b) {
				fmt.Fprintf(errOut, "%s and %s resolve to the same profile; choose separate native profiles. No hosts updated.\n", h.name, other.name)
				return 1
			}
		}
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
