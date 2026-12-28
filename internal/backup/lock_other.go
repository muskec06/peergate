//go:build !unix

package backup

import "errors"

func lock(string) (func(), error) {
	return nil, errors.New("backups are not supported on this operating system")
}
