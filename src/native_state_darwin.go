//go:build darwin

package main

import (
	"errors"
	"syscall"
)

func nativeFilesystem(path string) error {
	var fs syscall.Statfs_t
	if err := syscall.Statfs(path, &fs); err != nil {
		return err
	}
	name := make([]byte, 0, len(fs.Fstypename))
	for _, b := range fs.Fstypename {
		if b == 0 {
			break
		}
		name = append(name, byte(b))
	}
	switch string(name) {
	case "smbfs", "msdos", "exfat", "ntfs", "nfs", "webdav", "afpfs":
		return errors.New("Lodecut state/profile must be on a native local macOS filesystem")
	}
	return nil
}
