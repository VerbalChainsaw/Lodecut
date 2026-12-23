package main

import (
	"os"
	"os/exec"
	"syscall"
	"unsafe"
)

const onWindows = true

func hideWindow(cmd *exec.Cmd) { cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true} }

// shellIdle asks for PowerShell, which started this program itself: whether it
// has any other child than this one. A script such as npm.ps1 runs inside it.
func shellIdle() (gone, known bool) {
	snapshot, err := syscall.CreateToolhelp32Snapshot(syscall.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return false, false
	}
	defer syscall.CloseHandle(snapshot)
	var rows []processRow
	entry := syscall.ProcessEntry32{}
	entry.Size = uint32(unsafe.Sizeof(entry))
	for err = syscall.Process32First(snapshot, &entry); err == nil; err = syscall.Process32Next(snapshot, &entry) {
		switch syscall.UTF16ToString(entry.ExeFile[:]) {
		case "conhost.exe", "OpenConsole.exe": // the shell's own window
			continue
		}
		rows = append(rows, processRow{int(entry.ProcessID), int(entry.ParentProcessID), int(entry.ProcessID), syscall.UTF16ToString(entry.ExeFile[:])})
	}
	return neighbourGone(rows, os.Getpid())
}
