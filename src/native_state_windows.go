package main

import (
	"errors"
	"path/filepath"
	"strings"
	"syscall"
	"unsafe"
)

func nativeFilesystem(path string) error {
	// Reject UNC/WSL paths, including mapped network drives.
	volume := filepath.VolumeName(path)
	if strings.HasPrefix(volume, `\\`) && !strings.HasPrefix(volume, `\\?\`) {
		return errors.New("Lodecut state/profile must be on a native local Windows volume")
	}
	if strings.HasPrefix(strings.ToLower(volume), `\\?\unc\`) {
		return errors.New("Lodecut state/profile cannot use a UNC share")
	}
	root, err := syscall.UTF16PtrFromString(volume + `\`)
	if err != nil {
		return err
	}
	drive, _, _ := kernel32.NewProc("GetDriveTypeW").Call(uintptr(unsafe.Pointer(root)))
	if drive == 0 || drive == 1 || drive == 4 {
		return errors.New("Lodecut state/profile must be on a native local Windows volume")
	}
	return nil
}
