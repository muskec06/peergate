// Package version holds build information set at link time.
package version

// Version is overridden with -ldflags "-X .../internal/version.Version=...".
var Version = "0.0.0-dev"

// String returns the version string shown by the CLI.
func String() string { return "peergate " + Version }
