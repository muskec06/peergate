// Package cli implements the peergate command line.
package cli

import (
	"fmt"
	"io"
	"maps"
	"slices"

	"github.com/muskec06/peergate/internal/version"
)

// planned lists subcommands that exist in the plan but are not built yet.
var planned = map[string]string{
	"plan":  "validate, diff and export the network plan",
	"serve": "run the API and web console",
}

// commands lists the subcommands that work.
var commands = map[string]struct {
	help string
	run  func(args []string, stdout, stderr io.Writer) int
}{
	"backup":   {"write an encrypted backup of the server", runBackup},
	"check":    {"check whether this host is fit for a deployment", runCheck},
	"failover": {"make this server the active one, with the data of a backup", runFailover},
	"start":    {"start the deployment, unless the other server is active", runStart},
	"stop":     {"stop NetBird here, so that the other server can take over", runStop},
	"init":     {"render the deployment for a primary or standby server", runInit},
	"restore":  {"rebuild a server from a backup, or prove that a backup is usable", runRestore},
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
		if c, ok := commands[cmd]; ok {
			return c.run(args[1:], stdout, stderr)
		}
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
	for _, name := range slices.Sorted(maps.Keys(commands)) {
		fmt.Fprintf(w, "  %-9s %s\n", name, commands[name].help)
	}
	for _, name := range slices.Sorted(maps.Keys(planned)) {
		fmt.Fprintf(w, "  %-9s %s (planned)\n", name, planned[name])
	}
	fmt.Fprintf(w, "  %-9s %s\n", "version", "print the version")
	fmt.Fprintf(w, "  %-9s %s\n", "help", "show this help")
}
