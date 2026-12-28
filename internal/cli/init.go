package cli

import (
	"errors"
	"flag"
	"fmt"
	"io"

	"github.com/muskec06/peergate/internal/deploy"
)

func runInit(args []string, stdout, stderr io.Writer) int {
	var o deploy.Options
	fs := flag.NewFlagSet("init", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.Usage = func() {
		fmt.Fprintln(fs.Output(), "Usage: peergate init --role primary|standby --domain <name> --out <dir> [--secrets <file>] [--force]")
		fmt.Fprintln(fs.Output())
		fmt.Fprintln(fs.Output(), "Renders the deployment directory of a server. It starts nothing and connects to nothing.")
		fmt.Fprintln(fs.Output())
		fs.PrintDefaults()
	}
	fs.StringVar((*string)(&o.Role), "role", "", "`role` of this server: primary or standby")
	fs.StringVar(&o.Domain, "domain", "", "public DNS `name` of the NetBird server, the same for both servers")
	fs.StringVar(&o.Dir, "out", "", "`directory` to render into")
	fs.StringVar(&o.SecretsFile, "secrets", "", "existing secrets `file` to take over; needed for a standby (.env of the primary)")
	fs.BoolVar(&o.Force, "force", false, "overwrite rendered files that differ (secrets are never replaced)")
	if len(args) == 1 && (args[0] == "-h" || args[0] == "--help") {
		fs.SetOutput(stdout)
	}
	if err := fs.Parse(args); errors.Is(err, flag.ErrHelp) {
		return 0
	} else if err != nil {
		return 2
	}
	if fs.NArg() > 0 {
		fmt.Fprintf(stderr, "peergate init: unexpected argument %q\n", fs.Arg(0))
		return 2
	}
	if o.Role == "" || o.Domain == "" || o.Dir == "" {
		fmt.Fprintln(stderr, "peergate init: --role, --domain and --out are required")
		return 2
	}

	results, err := deploy.Init(o)
	for _, r := range results {
		fmt.Fprintf(stdout, "%-9s  %s\n", r.State, r.Name)
	}
	if err != nil {
		fmt.Fprintf(stderr, "peergate init: %v\n", err)
		return 1
	}
	fmt.Fprintf(stdout, "\nThe %s deployment is in %s.\n", o.Role, o.Dir)
	fmt.Fprintf(stdout, "Keep a copy of %s in a safe place: the database cannot be used without it.\n", deploy.SecretsName)
	return 0
}
