//go:build linux || darwin || freebsd || netbsd || openbsd || dragonfly

package opsruntime

import (
	"fmt"
	"os"
	"path/filepath"
	"syscall"
	"time"
)

// fileLock mirrors mission_queue.file_lock's POSIX path: flock with a
// 5s timeout and 20ms poll. The lock file is left in place after
// release, exactly as Python's fcntl implementation leaves it, so a
// state directory created by the Python companion (with its lingering
// ".<name>.lock" files) stays appendable from Go and vice versa.
func fileLock(lockPath string) (func(), error) {
	if err := os.MkdirAll(filepath.Dir(lockPath), 0o777); err != nil {
		return nil, err
	}
	f, err := os.OpenFile(lockPath, os.O_CREATE|os.O_RDWR, 0o666)
	if err != nil {
		return nil, err
	}
	deadline := time.Now().Add(5 * time.Second)
	for {
		err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
		if err == nil {
			break
		}
		if err != syscall.EWOULDBLOCK {
			f.Close()
			return nil, err
		}
		if time.Now().After(deadline) {
			f.Close()
			return nil, fmt.Errorf("timed out acquiring lock %q", lockPath)
		}
		time.Sleep(20 * time.Millisecond)
	}
	return func() {
		syscall.Flock(int(f.Fd()), syscall.LOCK_UN)
		f.Close()
	}, nil
}
