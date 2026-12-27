package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// An inspection of the existing immutable output objects, not a second index.
// Verification is explicit and read-only: do not refresh age, prune, or create
// a store just because the operator asks how much state is being retained.
type storageReport struct {
	native, legacy, expired, unsafe, pending, unknown, verified, corrupt int
	bytes, verifiedRaw                                                   int64
}

func inspectStorage(root string, verify bool) (storageReport, bool, error) {
	var r storageReport
	if _, err := os.Lstat(root); os.IsNotExist(err) {
		return r, false, nil
	}
	if err := validateNativeStatePath(root); err != nil {
		return r, false, err
	}
	dir := filepath.Join(root, "entries")
	for _, path := range []string{root, dir} {
		info, err := os.Lstat(path)
		if os.IsNotExist(err) {
			return r, false, nil
		}
		if err != nil {
			return r, false, err
		}
		if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
			return r, false, errors.New("invalid state directory")
		}
	}
	marker, err := os.Lstat(filepath.Join(dir, storeMarker))
	if err != nil || !marker.Mode().IsRegular() {
		return r, false, errors.New("unrecognized recall directory")
	}
	err = withRecallLock(dir, func() error {
		entries, err := os.ReadDir(dir)
		if err != nil {
			return err
		}
		now, policy := time.Now(), retentionPolicy()
		for _, e := range entries {
			name := e.Name()
			if name == storeMarker || name == savedIndexName || name == ".lodecut-recall.lock" {
				continue
			}
			if pendingName.MatchString(name) && e.IsDir() {
				r.pending++
				continue
			}
			if !entryName.MatchString(name) {
				r.unknown++
				continue
			}
			info, err := e.Info()
			if err != nil || !info.Mode().IsRegular() {
				r.unsafe++
				continue
			}
			r.bytes += info.Size()
			if now.Sub(info.ModTime()) > policy.age {
				r.expired++
			}
			if strings.HasSuffix(name, ".db") {
				r.legacy++
				continue // only the legacy engine can verify its payload format
			}
			r.native++
			if verify {
				raw, err := readNative(filepath.Join(dir, name), strings.TrimSuffix(name, ".gz"))
				if err != nil {
					r.corrupt++
					continue
				}
				r.verified++
				r.verifiedRaw += int64(len(raw))
			}
		}
		return nil
	})
	return r, true, err
}

func runStorage(args []string, out, errOut io.Writer) int {
	verify := len(args) == 1 && args[0] == "--verify"
	if len(args) != 0 && !verify {
		fmt.Fprintln(errOut, "usage: lodecut storage [--verify]")
		return 2
	}
	policy := retentionPolicy()
	fmt.Fprintf(out, "Lodecut recovery objects (per-store caps: %d objects, %d bytes, %d days; age since last use)\n", policy.entries, policy.bytes, int(policy.age.Hours()/24))
	fmt.Fprintln(out, "APP  STORE  native  legacy  stored-B  expired  unsafe  pending  other  verified-native  corrupt-native  verified-original-B")
	bad := false
	for i, root := range metricsRoots() {
		r, exists, err := inspectStorage(root.path, verify)
		if err != nil {
			fmt.Fprintf(out, "%s  %d  unavailable: %s\n", root.app, i+1, "state inspection failed")
			bad = true
			continue
		}
		if !exists {
			fmt.Fprintf(out, "%s  %d  absent\n", root.app, i+1)
			continue
		}
		fmt.Fprintf(out, "%s  %d  %d  %d  %d  %d  %d  %d  %d  %d  %d  %d\n", root.app, i+1, r.native, r.legacy, r.bytes, r.expired, r.unsafe, r.pending, r.unknown, r.verified, r.corrupt, r.verifiedRaw)
		bad = bad || r.corrupt > 0 || r.unsafe > 0
	}
	if !verify {
		fmt.Fprintln(out, "Payload integrity not checked; storage --verify validates native gzip content hashes.")
	}
	fmt.Fprintln(out, "Legacy databases are counted, not integrity-verified. Counts exclude metadata and pending files' bytes. Separate stores may contain the same hash. No contents, paths, payload changes, or age refresh; Unix may initialize the normal lock.")
	if bad {
		return 1
	}
	return 0
}
