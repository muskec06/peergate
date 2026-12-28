//go:build !linux

package backup

import "math"

// The servers run Linux; elsewhere nobody keeps copies for a failover.
func freeBytes(string) (int64, error) { return math.MaxInt64, nil }
