package health

import "syscall"

// freeShare returns which part of a file system is free for normal programs.
func freeShare(dir string) (float64, error) {
	var s syscall.Statfs_t
	if err := syscall.Statfs(dir, &s); err != nil {
		return 0, err
	}
	// What is kept for root counts neither as free nor as part of the whole.
	usable := s.Blocks - s.Bfree + s.Bavail
	if usable == 0 {
		return 1, nil // not a real file system
	}
	return float64(s.Bavail) / float64(usable), nil
}
