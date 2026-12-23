package main

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// Until version 1.3.0 this program was called RTK-Codex. An installation takes
// over from it: its hooks and rules go, the outputs it kept move along.
const (
	rtkName        = "RTK-Codex"
	rtkProgram     = "rtk-codex.exe"
	rtkRecord      = ".rtk-install.json"
	rtkAgentFolder = ".rtk-codex"
	rtkFolder      = "rtk-output"
	rtkState       = "rtk-output-state"

	agentFolder = ".lodecut"
	ourFolder   = "lodecut-output"
	ourState    = "lodecut-output-state"
)

// Settings made for the old name still count, unless the new name is set too.
func adoptEnvironment() {
	for _, item := range os.Environ() {
		key, value, _ := strings.Cut(item, "=")
		if name, old := strings.CutPrefix(strings.ToUpper(key), "CODEX_RTK_"); old {
			if _, set := os.LookupEnv("LODECUT_" + name); !set {
				_ = os.Setenv("LODECUT_"+name, value)
			}
		}
	}
}

// Where RTK-Codex kept the outputs that now belong in this folder.
func rtkStore(dir string) string {
	parent := filepath.Dir(dir)
	switch filepath.Base(dir) {
	case ourState:
		return filepath.Join(parent, rtkState)
	case "." + ourState:
		switch filepath.Base(parent) {
		case ourFolder:
			parent = filepath.Join(filepath.Dir(parent), rtkFolder)
		case agentFolder:
			parent = filepath.Join(filepath.Dir(parent), rtkAgentFolder)
		}
		return filepath.Join(parent, "."+rtkState)
	}
	return ""
}

func adoptOutputs(app string) error {
	usual := recallDirOf(app)
	old := rtkStore(usual)
	if old == "" {
		return nil
	}
	err := adoptFolder(old, usual)
	return errors.Join(err, adoptFolder(temporaryStoreOf(rtkState, old), temporaryStoreOf(ourState, usual)))
}

func adoptFolder(old, dir string) error {
	if info, err := os.Lstat(old); err != nil || !info.IsDir() {
		return nil
	}
	if _, err := os.Lstat(dir); errors.Is(err, fs.ErrNotExist) {
		if err := os.MkdirAll(filepath.Dir(dir), 0700); err != nil {
			return err
		}
		if err := os.Rename(old, dir); err != nil {
			return fmt.Errorf("the outputs that %s kept stay in %s: %w", rtkName, old, err)
		}
		return nil
	}
	// Both exist: the outputs themselves have unique names.
	entries, err := os.ReadDir(filepath.Join(old, "entries"))
	if err != nil {
		return nil
	}
	if err := os.MkdirAll(filepath.Join(dir, "entries"), 0700); err != nil {
		return err
	}
	var failed error
	for _, entry := range entries {
		from, to := filepath.Join(old, "entries", entry.Name()), filepath.Join(dir, "entries", entry.Name())
		if !entryName.MatchString(entry.Name()) || !entry.Type().IsRegular() {
			continue
		}
		if _, err := os.Lstat(to); err == nil {
			continue
		}
		if err := os.Rename(from, to); err != nil {
			failed = fmt.Errorf("some outputs that %s kept stay in %s: %w", rtkName, old, err)
		}
	}
	return failed
}

type rtkInstall struct {
	Version int      `json:"version"`
	SHA256  string   `json:"sha256"`
	Before  string   `json:"before"`
	Script  string   `json:"script,omitempty"`
	Rules   []string `json:"rules,omitempty"`
	Agents  []string `json:"agents,omitempty"`
	found   bool
	folder  string
}

func readRtkInstall(folder string) (old rtkInstall, err error) {
	old.folder = folder
	recorded, err := readRegular(filepath.Join(folder, rtkRecord))
	if err != nil || recorded == nil {
		return old, err
	}
	if json.Unmarshal(recorded, &old) != nil || old.Version != 1 {
		return old, fmt.Errorf("%s has an unknown form", filepath.Join(folder, rtkRecord))
	}
	old.found = true
	return old, nil
}

// Delete what RTK-Codex installed, unless someone changed it, and take its
// outputs. The new hooks are in place already, so a problem is only reported.
func (old rtkInstall) finish(app string) string {
	if !old.found {
		return ""
	}
	note := " It replaces " + rtkName + "."
	if err := adoptOutputs(app); err != nil {
		note += " But " + err.Error() + "."
	}
	sweepOldPrograms(old.folder)
	left := false
	for _, file := range []struct {
		name   string
		hashes []string
	}{{rtkProgram, []string{old.SHA256, old.Before}}, {claudeViewName, []string{old.Script}}} {
		path := filepath.Join(old.folder, file.name)
		data, err := readRegular(path)
		if err == nil && data == nil {
			continue
		}
		if err != nil || !slices.Contains(file.hashes, fmt.Sprintf("%x", sha256.Sum256(data))) || removeProgram(path) != nil {
			note += " " + path + " is no longer used, and was left because it changed or is in use."
			left = true
		}
	}
	if !left {
		_ = os.Remove(filepath.Join(old.folder, rtkRecord))
		_ = os.Remove(old.folder) // only when nothing else is in it
	}
	return note
}
