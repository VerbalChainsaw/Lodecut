//go:build linux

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
	// WSL DrvFS is 9p on WSL2; reject it and common cross-OS/network
	// filesystems. Linux project files may be on those filesystems; the
	// state and installed native profiles must not be.
	switch uint32(fs.Type) {
	case 0x01021997, 0x5346544e, 0xff534d42, 0xfe534d42, 0x6969, 0x4d44, 0x2011bab0:
		return errors.New("Lodecut state/profile must be on a native local Linux filesystem; use a separate Linux home, not a Windows-mounted or network store")
	}
	return nil
}
