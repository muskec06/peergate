//go:build !linux

package health

import "errors"

// The servers run Linux; elsewhere peergate is only a command line tool.
func freeShare(string) (float64, error) { return 0, errors.ErrUnsupported }
