package cli

import (
	"context"
	"flag"
	"fmt"
	"io"
	"maps"
	"os/signal"
	"slices"
	"syscall"

	"github.com/muskec06/peergate/internal/backup"
	"github.com/muskec06/peergate/internal/deploy"
)

func runRestore(args []string, stdout, stderr io.Writer) int {
	var o backup.RestoreOptions
	fs := flag.NewFlagSet("restore", flag.ContinueOnError)
	fs.Usage = func() {
		fmt.Fprintln(fs.Output(), "Usage: peergate restore --file <backup> --key <file> --out <dir> [--replace <domain>]")
		fmt.Fprintln(fs.Output(), "       peergate restore --file <backup> --key <file> --verify")
		fmt.Fprintln(fs.Output())
		fmt.Fprintln(fs.Output(), "Rebuilds a server from a backup. NetBird is not started. With --verify it only")
		fmt.Fprintln(fs.Output(), "loads the backup into a temporary database and changes nothing else.")
		fmt.Fprintln(fs.Output())
		fs.PrintDefaults()
	}
	fs.StringVar(&o.File, "file", "", "backup `file`")
	fs.StringVar(&o.KeyFile, "key", "", "private key `file` made by \"peergate backup keygen\"")
	fs.StringVar(&o.Dir, "out", "", "deployment `directory` to create")
	fs.StringVar(&o.Project, "project", backup.DefaultProject, "Compose project `name` of the deployment")
	fs.StringVar(&o.Replace, "replace", "", "delete the existing deployment for this `domain` first")
	verify := fs.Bool("verify", false, "only prove that the backup is usable")
	if code, ok := parseFlags(fs, args, stdout, stderr); !ok {
		return code
	}
	if o.File == "" || o.KeyFile == "" || (o.Dir == "") != *verify {
		fmt.Fprintln(stderr, "peergate restore: --file, --key and either --out or --verify are required")
		return 2
	}
	if *verify && o.Replace != "" {
		fmt.Fprintln(stderr, "peergate restore: --verify replaces nothing")
		return 2
	}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	action := backup.Restore
	if *verify {
		action = backup.Verify
	}
	c, err := action(ctx, o)
	if c.Replaced != "" {
		fmt.Fprintf(stdout, "The files of the replaced deployment are in %s.\n", c.Replaced)
	}
	if err != nil {
		fmt.Fprintf(stderr, "peergate restore: %v\n", err)
		return 1
	}
	m := c.Manifest
	fmt.Fprintf(stdout, "Backup of %s (%s) from %s: intact, %d peers.\n", m.Domain, m.Role, m.Created.Format("2006-01-02 15:04 UTC"), c.Peers)
	if *verify {
		return 0
	}
	current := deploy.Images()
	for _, service := range slices.Sorted(maps.Keys(m.Images)) {
		if m.Images[service] != current[service] {
			fmt.Fprintf(stdout, "Note: restored with %s; this version of peergate deploys %s.\n", m.Images[service], current[service])
		}
	}
	fmt.Fprintf(stdout, "Restored into %s. NetBird is not running yet.\n", o.Dir)
	fmt.Fprintln(stdout, "Make sure that no other server runs for this domain, then start it there with: docker compose up -d")
	return 0
}
