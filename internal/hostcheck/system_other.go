//go:build !linux

package hostcheck

import "errors"

var errUnsupported = errors.New("not supported on this operating system")

func freeDisk(string) (uint64, error) { return 0, errUnsupported }

func clockSynced() (bool, error) { return false, errUnsupported }
