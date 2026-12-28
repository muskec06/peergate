package cli

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"

	"github.com/muskec06/peergate/internal/hostcheck"
)

func runCheck(args []string, stdout, stderr io.Writer) int {
	usage := func(w io.Writer) {
		fmt.Fprintln(w, "Usage: peergate check host [--dir <dir>]")
		fmt.Fprintln(w)
		fmt.Fprintln(w, "Checks this host and changes nothing. With --dir it also checks the secrets,")
		fmt.Fprintln(w, "certificate and domain of a deployment made by \"peergate init\".")
		fmt.Fprintln(w, "Exit code: 0 without failures, 1 with at least one, 2 for wrong usage.")
	}
	if len(args) > 0 && (args[0] == "-h" || args[0] == "--help") {
		usage(stdout)
		return 0
	}
	if len(args) == 0 || args[0] != "host" {
		usage(stderr)
		return 2
	}
	fs := flag.NewFlagSet("check host", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	dir := fs.String("dir", "", "")
	if err := fs.Parse(args[1:]); errors.Is(err, flag.ErrHelp) {
		usage(stdout)
		return 0
	} else if err != nil || fs.NArg() > 0 {
		usage(stderr)
		return 2
	}
	results := hostcheck.Run(context.Background(), hostcheck.Host(), *dir)
	for _, r := range results {
		fmt.Fprintf(stdout, "%s  %-13s %s\n", r.Level, r.Name, r.Detail)
	}
	if hostcheck.Failed(results) {
		return 1
	}
	return 0
}
