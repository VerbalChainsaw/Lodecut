package main

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sync"
)

// Codex runs commands in a sandbox that may only write to the project and the
// temporary folder, so a wrapped command cannot reach the usual store there.
// It then keeps its outputs in the temporary folder. Hooks run outside the
// sandbox and use the usual store. Reading looks in both.

// The name is from when this was RTK-Codex: it marks the format, and stores
// from then are still used.
const storeMarker = ".rtk-codex-recall-v1"

var (
	// Set for commands that Codex may run in its sandbox.
	mayBeSandboxed bool

	storeChosen sync.Map // the usual folder to the one this process can write to

	// This process created the temporary store. Nothing shows yet that a later
	// command will find it again, so do not leave anything out of an output.
	storeUnproven bool

	storeWritable = writableStore
)

func temporaryStore() string { return temporaryStoreOf(ourState, recallDir()) }

func temporaryStoreOf(name, usual string) string {
	hash := sha256.Sum256([]byte(usual))
	return filepath.Join(os.TempDir(), fmt.Sprintf("%s-%x", name, hash[:8]))
}

func storeDir() string {
	usual := recallDir()
	if validateNativeStatePath(usual) != nil {
		return usual
	} // fail raw rather than silently use an unsafe shared store
	if !mayBeSandboxed {
		return usual
	}
	if chosen, ok := storeChosen.Load(usual); ok {
		return chosen.(string)
	}
	chosen := usual
	if !storeWritable(usual) {
		chosen = temporaryStore()
	}
	storeChosen.Store(usual, chosen)
	return chosen
}

// Ask the closest folder that exists, and leave nothing behind.
func writableStore(dir string) bool {
	for at := filepath.Join(dir, "entries"); ; at = filepath.Dir(at) {
		if info, err := os.Stat(at); err != nil {
			if !errors.Is(err, os.ErrNotExist) || at == filepath.Dir(at) {
				return false
			}
			continue
		} else if !info.IsDir() {
			return true // not for lack of permission: fail as before
		}
		probe, err := os.CreateTemp(at, "probe-")
		if err != nil {
			return false
		}
		_ = probe.Close()
		_ = os.Remove(probe.Name())
		return true
	}
}

// Everyone can write to /tmp. On Windows the folder belongs to one user.
func privateFolder(info os.FileInfo) bool {
	return runtime.GOOS == "windows" || info.Mode().Perm()&0077 == 0
}

// The other folder with outputs, if there is one.
func otherStore() string {
	other := temporaryStore()
	if storeDir() == other {
		other = recallDir()
	}
	if validateNativeStatePath(other) != nil {
		return ""
	}
	dir := filepath.Join(other, "entries")
	for _, check := range []string{other, dir} {
		if info, err := os.Lstat(check); err != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 || other != recallDir() && !privateFolder(info) {
			return ""
		}
	}
	if info, err := os.Lstat(filepath.Join(dir, storeMarker)); err != nil || !info.Mode().IsRegular() {
		return ""
	}
	return dir
}
