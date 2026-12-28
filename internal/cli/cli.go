// Package cli implements the peergate command line.
package cli

import (
	"fmt"
	"io"
	"sort"

	"github.com/muskec06/peergate/internal/version"
)

// planned lists subcommands that exist in the plan but are not built yet.
var planned = map[string]string{
	"init":     "render the deployment for a primary or standby server",
	"backup":   "back up the NetBird database, data directory and config",
	"restore":  "restore a backup and verify it",
	"failover": "bring the standby server into service",
	"plan":     "validate, diff and export the network plan",
	"serve":    "run the API and web console",
}

// Run executes the CLI and returns the process exit code.
func Run(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		usage(stdout)
		return 0
	}
	switch cmd := args[0]; cmd {
	case "help", "-h", "--help":
		usage(stdout)
		return 0
	case "version", "--version":
		fmt.Fprintln(stdout, version.String())
		return 0
	default:
		if _, ok := planned[cmd]; ok {
			fmt.Fprintf(stderr, "peergate %s: not implemented yet\n", cmd)
			return 2
		}
		fmt.Fprintf(stderr, "peergate: unknown command %q\n\n", cmd)
		usage(stderr)
		return 2
	}
}

func usage(w io.Writer) {
	fmt.Fprintln(w, "Usage: peergate <command> [arguments]")
	fmt.Fprintln(w)
	fmt.Fprintln(w, "Commands:")
	names := make([]string, 0, len(planned))
	for name := range planned {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		fmt.Fprintf(w, "  %-9s %s (planned)\n", name, planned[name])
	}
	fmt.Fprintf(w, "  %-9s %s\n", "version", "print the version")
	fmt.Fprintf(w, "  %-9s %s\n", "help", "show this help")
}
