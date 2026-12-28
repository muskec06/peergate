package hostcheck

import "syscall"

func freeDisk(path string) (uint64, error) {
	var st syscall.Statfs_t
	if err := syscall.Statfs(path, &st); err != nil {
		return 0, err
	}
	return st.Bavail * uint64(st.Bsize), nil
}

func clockSynced() (bool, error) {
	var t syscall.Timex // Modes 0: read only
	state, err := syscall.Adjtimex(&t)
	const timeError, unsynced = 5, 0x40 // TIME_ERROR, STA_UNSYNC
	return state != timeError && t.Status&unsynced == 0, err
}
