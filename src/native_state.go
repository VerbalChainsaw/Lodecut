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
			resolved, err := physicalPath(at)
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

// The real folder behind a path. Go leaves a Windows junction as it is and
// can't look below one, so ask Windows itself there.
func physicalPath(path string) (string, error) {
	resolved, err := filepath.EvalSymlinks(path)
	if err == nil {
		info, statErr := os.Lstat(resolved)
		if statErr != nil {
			return "", statErr
		}
		if info.Mode()&os.ModeIrregular == 0 {
			return resolved, nil
		}
		if target, statErr := os.Stat(resolved); statErr != nil || !target.IsDir() {
			return resolved, nil
		}
	}
	if final, finalErr := finalPath(path); finalErr == nil {
		return final, nil
	} else if err == nil {
		err = finalErr
	}
	return "", err
}
