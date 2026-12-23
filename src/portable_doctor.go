package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"os"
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

func isDoctorJSONObject(data []byte) bool {
	_, err := readMembers(bytes.TrimPrefix(data, []byte{0xef, 0xbb, 0xbf}))
	return err == nil
}

// Compare the installed executable to the receipt rather than trusting a filename.
func doctorBinaryReceipt(t doctorTarget) bool {
	folder := filepath.Dir(t.binary)
	record := ".lodecut-install.json"
	if t.name == "codex" && runtime.GOOS != "windows" {
		record = ".lodecut-linux-install.json"
	}
	b, err := readRegular(filepath.Join(folder, record))
	if err != nil || len(b) == 0 || len(b) > 1024*1024 {
		return false
	}
	var receipt struct {
		Version int               `json:"version"`
		SHA256  string            `json:"sha256"`
		Binary  string            `json:"binary"`
		Files   map[string]string `json:"files"`
		Agents  []string          `json:"agents"`
	}
	if json.Unmarshal(b, &receipt) != nil || receipt.Version != 1 {
		return false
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
			return false
		}
	}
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

// Read-only and intentionally does not echo paths, settings, credentials,
// hook commands, recall entries or observed output.
func runDoctor(args []string, out, errOut io.Writer) int {
	if len(args) != 0 {
		fmt.Fprintln(errOut, "usage: lodecut doctor")
		return 2
	}
	fmt.Fprintf(out, "Lodecut doctor: %s/%s; local only, no agent calls\n", runtime.GOOS, runtime.GOARCH)
	issues := 0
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
	for _, t := range doctorTargets() {
		fmt.Fprintf(out, "%s: ", t.name)
		p, err := os.Lstat(t.profile)
		if os.IsNotExist(err) {
			fmt.Fprintln(out, "profile absent (not installed or not initialized); open the app once before setup.")
			continue
		}
		if err != nil || !p.IsDir() || p.Mode()&os.ModeSymlink != 0 || validateNativeStatePath(t.profile) != nil {
			fmt.Fprintln(out, "profile inaccessible, linked or non-native; use a separate native profile.")
			issues++
			continue
		}
		before, err := os.Lstat(t.config)
		if os.IsNotExist(err) {
			fmt.Fprintln(out, "no Lodecut configuration; run lodecut setup to preview, then setup install.")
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
		if strings.EqualFold(filepath.Ext(t.config), ".json") && !isDoctorJSONObject(data) {
			fmt.Fprintln(out, "configuration is not valid JSON. Restore/fix it before setup; no changes made.")
			issues++
			continue
		}
		if !bytes.Contains(bytes.ToLower(data), []byte("lodecut")) {
			fmt.Fprintln(out, "no Lodecut marker detected. Run lodecut setup to preview, then setup install.")
			continue
		}
		info, err := os.Lstat(t.binary)
		if err != nil || !info.Mode().IsRegular() || info.Size() == 0 || runtime.GOOS != "windows" && info.Mode().Perm()&0111 == 0 {
			fmt.Fprintln(out, "Lodecut marker found but native executable missing/not executable. Use matching package and lodecut setup install.")
			issues++
			continue
		}
		if !doctorBinaryReceipt(t) {
			fmt.Fprintln(out, "Lodecut marker and binary present, but installation receipt or hash is missing/mismatched. Preserve edits; use the matching package setup preview.")
			issues++
			continue
		}
		fmt.Fprintln(out, "Lodecut marker and native executable match the installation receipt; check app hook enable/trust status and open a fresh session. Marker is not proof of active native hooks.")
	}
	coverage := metricsCoverage{}
	for _, root := range metricsRoots() {
		for _, ledger := range []string{"hook-observations", portableLedger} {
			readMetricsRows(root.path, ledger, observationDays, &coverage, func(_ []byte, _ string) {})
		}
	}
	// The CLI's data report applies strict row validation; doctor only scans
	// bounded file coverage, then recommends savings for rejected rows.
	fmt.Fprintf(out, "Receipt files readable: %d; unsafe/inaccessible: %d; near daily cap: %d. Run lodecut savings for actual accounting.\n", coverage.files, coverage.rejected, coverage.clipped)
	if coverage.rejected > 0 || coverage.clipped > 0 {
		fmt.Fprintln(out, "Coverage warnings: preserve existing logs, use native local state, and check permissions/cap. Missing receipts do not imply a failed producer.")
		issues++
	}
	if issues > 0 {
		fmt.Fprintf(out, "%d item(s) need attention. No files changed.\n", issues)
		return 1
	}
	fmt.Fprintln(out, "No local configuration or receipt-file problems detected. No files changed.")
	return 0
}
