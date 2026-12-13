//go:build !(linux || darwin || freebsd || netbsd || openbsd || dragonfly)

package opsruntime

import (
	"fmt"
	"os"
	"path/filepath"
	"time"
)

// fileLock is the last-resort O_EXCL spin lock, mirroring
// mission_queue.file_lock's fallback path (5s timeout, 20ms poll).
func fileLock(lockPath string) (func(), error) {
	if err := os.MkdirAll(filepath.Dir(lockPath), 0o777); err != nil {
		return nil, err
	}
	deadline := time.Now().Add(5 * time.Second)
	for {
		f, err := os.OpenFile(lockPath, os.O_CREATE|os.O_EXCL|os.O_RDWR, 0o666)
		if err == nil {
			return func() {
				f.Close()
				os.Remove(lockPath)
			}, nil
		}
		if !os.IsExist(err) {
			return nil, err
		}
		if time.Now().After(deadline) {
			return nil, fmt.Errorf("timed out acquiring lock %q", lockPath)
		}
		time.Sleep(20 * time.Millisecond)
	}
}
