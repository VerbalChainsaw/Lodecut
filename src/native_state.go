package main

import (
	"errors"
	"os"
	"path/filepath"
)

// A state directory can be created later. Inspect the physical filesystem of
// the closest existing ancestor, including symlink/junction destinations.
func validateNativeStatePath(path string) error {
	if !filepath.IsAbs(path) {
		return errors.New("Lodecut requires an absolute local state or profile path")
	}
	for at := filepath.Clean(path); ; at = filepath.Dir(at) {
		_, err := os.Stat(at)
		if err == nil {
			resolved, err := filepath.EvalSymlinks(at)
			if err != nil {
				return err
			}
			return nativeFilesystem(resolved)
		}
		if !os.IsNotExist(err) {
			return err
		}
		if at == filepath.Dir(at) {
			return err
		}
	}
}
