package cli

import (
	"context"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"syscall"

	"github.com/muskec06/peergate/internal/audit"
	"github.com/muskec06/peergate/internal/netbird"
	"github.com/muskec06/peergate/internal/store"
)

func runSetup(args []string, stdout, stderr io.Writer) int {
	return setUp(args, os.Stdin, stdout, stderr)
}

func setUp(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("setup", flag.ContinueOnError)
	fs.Usage = func() {
		fmt.Fprintln(fs.Output(), "Usage: peergate setup --url https://<domain> --email <address> --name <name>")
		fmt.Fprintln(fs.Output())
		fmt.Fprintln(fs.Output(), "Creates the first administrator of a new server and asks for the password.")
		fmt.Fprintln(fs.Output())
		fs.PrintDefaults()
	}
	var admin netbird.FirstAdmin
	url := fs.String("url", "", "`address` of the server")
	db := fs.String("db", defaultDB, "database `file` of peergate with the audit log")
	fs.StringVar(&admin.Email, "email", "", "`address` the administrator logs in with")
	fs.StringVar(&admin.Name, "name", "", "`name` of the administrator")
	fs.BoolVar(&admin.WithToken, "token", false, "also write an API token for one day to standard output; the server\nmust have been started with NB_SETUP_PAT_ENABLED=true")
	if code, ok := parseFlags(fs, args, stdout, stderr); !ok {
		return code
	}
	if *url == "" || admin.Email == "" || admin.Name == "" {
		fmt.Fprintln(stderr, "peergate setup: --url, --email and --name are required")
		return 2
	}
	fail := func(err error) int {
		fmt.Fprintf(stderr, "peergate setup: %v\n", err)
		return 1
	}
	var err error
	if admin.Password, err = readPassword(stdin, stderr); err != nil {
		return fail(err)
	}
	if len(admin.Password) < 12 {
		return fail(fmt.Errorf("the password needs at least 12 characters"))
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	s, err := store.Open(ctx, *db)
	if err != nil {
		return fail(err)
	}
	defer s.Close()
	token, err := netbird.SetUp(ctx, netbird.Config{
		BaseURL: *url, Auditor: &audit.Log{Sink: s, Actor: systemUser(), Server: *url},
	}, admin)
	if err != nil {
		return fail(err)
	}
	if token != "" {
		fmt.Fprintln(stdout, token)
	}
	fmt.Fprintf(stderr, "%s can log in at %s now.\n", admin.Email, *url)
	return 0
}
