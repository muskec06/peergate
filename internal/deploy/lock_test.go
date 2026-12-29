//go:build unix

package deploy

import (
	"os"
	"path/filepath"
	"testing"
)

// Who waited for a restore must not get the lock of the directory it moved away.
func TestLockAfterAReplacement(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "peergate")
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	first, err := Lock(t.Context(), dir)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok, err := TryLock(dir); ok || err != nil {
		t.Fatalf("locked twice: %v, %v", ok, err)
	}
	if err := os.Rename(dir, dir+".old"); err != nil {
		t.Fatal(err)
	}
	if _, ok, err := TryLock(dir); ok || !os.IsNotExist(err) {
		t.Errorf("without a directory: %v, %v", ok, err)
	}
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	second, err := Lock(t.Context(), dir)
	if err != nil {
		t.Fatal(err)
	}
	first()
	if _, ok, _ := TryLock(dir); ok {
		t.Error("the end of the first lock has ended the second")
	}
	second()
}
