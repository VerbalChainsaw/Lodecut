package main

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"os/exec"
	"runtime"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

func programName() string           { return "lodecut.exe" }
func hideChildWindow(cmd *exec.Cmd) { cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true} }

var kernel32 = syscall.NewLazyDLL("kernel32.dll")
var createMutex = kernel32.NewProc("CreateMutexW")
var waitMutex = kernel32.NewProc("WaitForSingleObject")
var releaseMutex = kernel32.NewProc("ReleaseMutex")
var closeMutex = kernel32.NewProc("CloseHandle")

// Keep the established Windows mutex identity and abandoned-mutex behavior.
func acquirePlatformLock(dir, kind string, timeout time.Duration) (func(), error) {
	if err := validateNativeStatePath(dir); err != nil {
		return nil, err
	}
	hash := sha256.Sum256([]byte(strings.ToLower(dir)))
	name, err := syscall.UTF16PtrFromString(fmt.Sprintf("Local\\Lodecut%s-%x", kind, hash[:16]))
	if err != nil {
		return nil, err
	}
	runtime.LockOSThread()
	handle, _, err := createMutex.Call(0, 0, uintptr(unsafe.Pointer(name)))
	if handle == 0 {
		runtime.UnlockOSThread()
		return nil, err
	}
	result, _, _ := waitMutex.Call(handle, uintptr(timeout/time.Millisecond))
	if result != 0 && result != 0x80 {
		closeMutex.Call(handle)
		runtime.UnlockOSThread()
		return nil, errors.New("Lodecut store busy")
	}
	return func() { releaseMutex.Call(handle); closeMutex.Call(handle); runtime.UnlockOSThread() }, nil
}
