//go:build linux || darwin

package main

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"
)

func programName() string           { return "lodecut" }
func hideChildWindow(cmd *exec.Cmd) {}

// flock is held by the open descriptor and is released by the kernel even
// after termination. The small owned lock file remains to prevent inode races.
func acquirePlatformLock(dir, kind string, timeout time.Duration) (func(), error) {
	if err := validateNativeStatePath(dir); err != nil {
		return nil, err
	}
	path := filepath.Join(dir, ".lodecut-"+strings.ToLower(kind)+".lock")
	fd, err := syscall.Open(path, syscall.O_CREAT|syscall.O_RDWR|syscall.O_NOFOLLOW|syscall.O_CLOEXEC, 0600)
	if err != nil {
		return nil, err
	}
	f := os.NewFile(uintptr(fd), path)
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Mode().Perm()&0077 != 0 {
		f.Close()
		return nil, errors.New("Lodecut lock is not private regular file")
	}
	stat, ok := info.Sys().(*syscall.Stat_t)
	if !ok || stat.Uid != uint32(os.Geteuid()) {
		f.Close()
		return nil, errors.New("Lodecut lock has a different owner")
	}
	deadline := time.Now().Add(timeout)
	for {
		err = syscall.Flock(fd, syscall.LOCK_EX|syscall.LOCK_NB)
		if err == nil {
			return func() { _ = syscall.Flock(fd, syscall.LOCK_UN); _ = f.Close() }, nil
		}
		if !errors.Is(err, syscall.EWOULDBLOCK) && !errors.Is(err, syscall.EINTR) {
			f.Close()
			return nil, err
		}
		if time.Now().After(deadline) {
			f.Close()
			return nil, errors.New("Lodecut store busy")
		}
		time.Sleep(min(10*time.Millisecond, max(time.Until(deadline), 0)))
	}
}
