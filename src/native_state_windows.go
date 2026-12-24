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

var finalPathName = kernel32.NewProc("GetFinalPathNameByHandleW")

// Follow every junction and link, as Windows does when it opens the path.
func finalPath(path string) (string, error) {
	name, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		return "", err
	}
	handle, err := syscall.CreateFile(name, 0, syscall.FILE_SHARE_READ|syscall.FILE_SHARE_WRITE|syscall.FILE_SHARE_DELETE,
		nil, syscall.OPEN_EXISTING, syscall.FILE_FLAG_BACKUP_SEMANTICS, 0)
	if err != nil {
		return "", err
	}
	defer syscall.CloseHandle(handle)
	buffer := make([]uint16, 32768)
	n, _, err := finalPathName.Call(uintptr(handle), uintptr(unsafe.Pointer(&buffer[0])), uintptr(len(buffer)), 0)
	if n == 0 || int(n) >= len(buffer) {
		return "", err
	}
	return plainFinalPath(syscall.UTF16ToString(buffer[:n])), nil
}

func plainFinalPath(path string) string {
	if share, found := strings.CutPrefix(path, `\\?\UNC\`); found {
		return `\\` + share
	}
	return strings.TrimPrefix(path, `\\?\`)
}
