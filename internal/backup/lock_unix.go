//go:build unix

package backup

import (
	"errors"
	"os"
	"syscall"
)

// lock keeps two runs from working in the same directory. The kernel releases
// it when the process ends, however that happens.
func lock(path string) (unlock func(), err error) {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, err
	}
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		f.Close()
		return nil, errors.New("another backup is running")
	}
	return func() { f.Close() }, nil
}
