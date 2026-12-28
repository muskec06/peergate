package cli

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"text/tabwriter"

	"github.com/muskec06/peergate/internal/audit"
	"github.com/muskec06/peergate/internal/enroll"
	"github.com/muskec06/peergate/internal/netbird"
	"github.com/muskec06/peergate/internal/store"
)

const keyUsage = `Usage:
  peergate key gateway [options] <site>  make a key for the gateway of a site
  peergate key role [options] <role>     make a key for the device of a person
  peergate key list [options]            show all setup keys
  peergate key revoke [options] <id>     end a key made by peergate

The site or role must be in the network plan and applied. The key is written once
to standard output and nowhere else. Address of the server and API token come from
NB_MANAGEMENT_URL and NB_PAT.

Options:
  --days <n>   how long the key can be used, 1 to 30 (default 1)
  --uses <n>   for how many devices, 1 to 100 (default 1)
  --db <file>  database of peergate with the audit log
               (default for root ` + defaultDB + `,
               for others peergate/peergate.db where programs keep settings)
`

func runKey(args []string, stdout, stderr io.Writer) int {
	usage := func() int { fmt.Fprint(stderr, keyUsage); return 2 }
	if len(args) == 0 {
		return usage()
	}
	action := args[0]
	fs := flag.NewFlagSet("key", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	db := fs.String("db", ownDB(), "")
	days := fs.Int("days", 1, "")
	uses := fs.Int("uses", 1, "")
	err := fs.Parse(args[1:])
	if action == "-h" || action == "--help" || errors.Is(err, flag.ErrHelp) {
		fmt.Fprint(stdout, keyUsage)
		return 0
	}
	wanted, ok := map[string]int{"gateway": 1, "role": 1, "revoke": 1, "list": 0}[action]
	if err != nil || !ok || fs.NArg() != wanted {
		return usage()
	}
	fail := func(err error) int {
		fmt.Fprintf(stderr, "peergate key: %v\n", err)
		return 1
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	config := netbird.Config{BaseURL: os.Getenv("NB_MANAGEMENT_URL"), Token: os.Getenv("NB_PAT")}
	if action != "list" {
		s, err := store.Open(ctx, *db)
		if err != nil {
			return fail(err)
		}
		defer s.Close()
		config.Auditor = &audit.Log{Sink: s, Actor: systemUser(), Server: config.BaseURL}
	}
	client, err := netbird.New(config)
	if err != nil {
		return fail(err)
	}
	switch action {
	case "list":
		keys, err := enroll.Keys(ctx, client)
		if err != nil {
			return fail(err)
		}
		w := tabwriter.NewWriter(stdout, 0, 0, 2, ' ', 0)
		fmt.Fprintln(w, "ID\tSTATE\tUSED\tEXPIRES\tGROUPS\tNAME")
		for _, k := range keys {
			limit := fmt.Sprint(k.Limit)
			if k.Limit == 0 {
				limit = "any"
			}
			fmt.Fprintf(w, "%s\t%s\t%d of %s\t%s\t%s\t%s\n", k.ID, k.State, k.Used, limit, k.Expires.Format("2006-01-02 15:04 UTC"), strings.Join(k.Groups, ","), k.Name)
		}
		if err := w.Flush(); err != nil {
			return fail(err)
		}
	case "revoke":
		k, err := enroll.Revoke(ctx, client, fs.Arg(0))
		if err != nil {
			return fail(err)
		}
		fmt.Fprintf(stderr, "Revoked: %s. Devices that used it stay connected.\n", k.Name)
	default:
		secret, k, err := enroll.NewKey(ctx, client, enroll.Kind(action), fs.Arg(0), systemUser(), *days, *uses)
		if err != nil {
			return fail(err)
		}
		// Only the key goes to stdout, so that it can be piped.
		fmt.Fprintln(stdout, secret)
		fmt.Fprintf(stderr, "Key %s for %d device(s), until %s. Group: %s. It is not shown again.\n",
			k.ID, k.Limit, k.Expires.Format("2006-01-02 15:04 UTC"), strings.Join(k.Groups, ", "))
	}
	return 0
}
