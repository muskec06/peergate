//go:build !unix

package deploy

// TryLock never succeeds: no server runs on this operating system.
func TryLock(string) (unlock func(), ok bool, err error) { return nil, false, nil }
