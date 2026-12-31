//go:build !windows

// Package flock is a best-effort cross-process advisory file lock.
package flock

import (
	"os"
	"syscall"
)

// Lock takes an exclusive flock on path+".lock" and returns the unlock.
// Best-effort: on any failure it returns a no-op and the caller proceeds
// unlocked. The kernel drops the lock if the holder crashes.
func Lock(path string) func() {
	f, err := os.OpenFile(path+".lock", os.O_CREATE|os.O_RDWR, 0o600) //nolint:gosec // lock path chosen by caller
	if err != nil {
		return func() {}
	}
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX); err != nil {
		_ = f.Close()
		return func() {}
	}
	return func() {
		_ = syscall.Flock(int(f.Fd()), syscall.LOCK_UN)
		_ = f.Close()
	}
}
