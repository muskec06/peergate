//go:build unix

package deploy

import (
	"errors"
	"os"
	"syscall"
)

// TryLock locks the directory itself, so that no file is left behind and none is
// needed. The kernel releases it when the process ends, however that happens.
func TryLock(dir string) (unlock func(), ok bool, err error) {
	for {
		f, err := os.Open(dir)
		if err != nil {
			return nil, false, err
		}
		if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
			f.Close()
			if errors.Is(err, syscall.EWOULDBLOCK) {
				return nil, false, nil
			}
			return nil, false, err
		}
		// A restore moves the directory away and makes another one.
		mine, err := f.Stat()
		if err == nil {
			var now os.FileInfo
			if now, err = os.Stat(dir); err == nil && os.SameFile(mine, now) {
				return func() { f.Close() }, true, nil
			}
		}
		f.Close()
		if err != nil {
			return nil, false, err
		}
	}
}
