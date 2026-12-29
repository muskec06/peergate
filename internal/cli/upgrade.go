package cli

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"strings"
	"time"

	"github.com/muskec06/peergate/internal/backup"
	"github.com/muskec06/peergate/internal/deploy"
)

// freshBackup is how old the backup before an upgrade may be: it is the only way back.
const freshBackup = time.Hour

func runUpgrade(args []string, stdout, stderr io.Writer) int {
	return upgrade(args, time.Now(), stdout, stderr)
}

func upgrade(args []string, now time.Time, stdout, stderr io.Writer) int {
	f := flag.NewFlagSet("upgrade", flag.ContinueOnError)
	f.Usage = func() {
		fmt.Fprintln(f.Output(), "Usage: peergate upgrade --dir <dir> [--confirm]")
		fmt.Fprintln(f.Output())
		fmt.Fprintln(f.Output(), "Shows what this peergate would change in the deployment and, with --confirm, writes")
		fmt.Fprintln(f.Output(), "the files. It starts nothing. The way back is a restore, so the active server needs")
		fmt.Fprintln(f.Output(), "a backup of the last hour. See docs/deploy/upgrade.md.")
		fmt.Fprintln(f.Output())
		f.PrintDefaults()
	}
	dir := f.String("dir", "", "deployment `directory` of this server")
	confirm := f.Bool("confirm", false, "write the files")
	noBackup := f.Bool("without-backup", false, "go on without a fresh backup; there is no way back then")
	if code, ok := parseFlags(f, args, stdout, stderr); !ok {
		return code
	}
	if *dir == "" {
		fmt.Fprintln(stderr, "peergate upgrade: --dir is required")
		return 2
	}
	fail := func(err error) int {
		fmt.Fprintf(stderr, "peergate upgrade: %v\n", err)
		return 1
	}
	images, files, err := deploy.PlanUpgrade(*dir)
	if err != nil {
		return fail(err)
	}
	if len(files) == 0 {
		fmt.Fprintln(stdout, "The deployment is up to date.")
		return 0
	}
	for _, i := range images {
		fmt.Fprintf(stdout, "%-26s %s -> %s\n", i.Name, i.From, i.To)
	}
	fmt.Fprintf(stdout, "Files to be replaced: %s. Changes made in them by hand are lost.\n", strings.Join(files, ", "))
	info, err := deploy.Load(*dir)
	if err != nil {
		return fail(err)
	}
	a, decided, err := deploy.LoadActivation(*dir)
	if err != nil {
		return fail(err)
	}
	active := a.Active || (!decided && info.Role == deploy.Primary)
	if active && !*noBackup {
		st, err := backup.LoadState(*dir)
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return fail(err)
		}
		if age := now.Sub(st.LastSuccess); age > freshBackup || st.Error != "" {
			return fail(errors.New("this server is active and has no good backup of the last hour; make one first: systemctl start peergate-backup"))
		}
	}
	if !*confirm {
		fmt.Fprintln(stdout, "Nothing was changed. To write the files add --confirm.")
		return 0
	}
	unlock, err := deploy.Lock(context.Background(), *dir)
	if err != nil {
		return fail(err)
	}
	defer unlock()
	kept, err := deploy.Upgrade(*dir, now)
	if err != nil {
		return fail(err)
	}
	fmt.Fprintf(stdout, "Done. The old files are in %s.\n", kept)
	if active {
		fmt.Fprintf(stdout, "Now start the new versions: peergate start --dir %s\n", *dir)
	} else {
		fmt.Fprintf(stdout, "Now start the new versions: docker compose --project-directory %s up -d\n", *dir)
	}
	return 0
}
