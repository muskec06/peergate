package cli

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"time"

	"github.com/muskec06/peergate/internal/backup"
	"github.com/muskec06/peergate/internal/deploy"
	"github.com/muskec06/peergate/internal/hostcheck"
)

func runCheck(args []string, stdout, stderr io.Writer) int {
	usage := func(w io.Writer) {
		fmt.Fprintln(w, "Usage: peergate check host [--dir <dir>]")
		fmt.Fprintln(w, "       peergate check backups --dir <dir> --out <dir> [--max-age 13h]")
		fmt.Fprintln(w)
		fmt.Fprintln(w, "Checks this host and changes nothing. With --dir it also checks the secrets,")
		fmt.Fprintln(w, "certificate and domain of a deployment made by \"peergate init\".")
		fmt.Fprintln(w, "backups checks that the newest backup in --out is recent, on the primary and on")
		fmt.Fprintln(w, "the standby. It does not open it; see: peergate restore --verify")
		fmt.Fprintln(w, "Exit code: 0 without failures, 1 with at least one, 2 for wrong usage.")
	}
	if len(args) > 0 && (args[0] == "-h" || args[0] == "--help") {
		usage(stdout)
		return 0
	}
	if len(args) > 0 && args[0] == "backups" {
		return runCheckBackups(args[1:], usage, stdout, stderr)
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
	return report(hostcheck.Run(context.Background(), hostcheck.Host(), *dir), stdout)
}

func report(results []hostcheck.Result, stdout io.Writer) int {
	for _, r := range results {
		fmt.Fprintf(stdout, "%s  %-13s %s\n", r.Level, r.Name, r.Detail)
	}
	if hostcheck.Failed(results) {
		return 1
	}
	return 0
}

// defaultMaxAge lets one of the runs every six hours fail without an alarm.
const defaultMaxAge = 13 * time.Hour

func runCheckBackups(args []string, usage func(io.Writer), stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("check backups", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	dir := flags.String("dir", "", "")
	out := flags.String("out", "", "")
	maxAge := flags.Duration("max-age", defaultMaxAge, "")
	if err := flags.Parse(args); errors.Is(err, flag.ErrHelp) {
		usage(stdout)
		return 0
	} else if err != nil || flags.NArg() > 0 || *dir == "" || *out == "" || *maxAge <= 0 {
		usage(stderr)
		return 2
	}
	return report(checkBackups(*dir, *out, *maxAge, time.Now()), stdout)
}

func checkBackups(dir, out string, maxAge time.Duration, now time.Time) []hostcheck.Result {
	info, err := deploy.Load(dir)
	if err != nil {
		return []hostcheck.Result{{Name: "deployment", Level: hostcheck.Fail, Detail: err.Error()}}
	}
	newest := hostcheck.Result{Name: "newest backup", Level: hostcheck.Pass}
	h, err := backup.Look(out, info.Domain)
	age := now.Sub(h.Created).Round(time.Minute)
	switch {
	case err != nil:
		newest.Level, newest.Detail = hostcheck.Fail, err.Error()
	case h.Count == 0:
		newest.Level, newest.Detail = hostcheck.Fail, "there is none for "+info.Domain+" in "+out
	default:
		newest.Detail = fmt.Sprintf("%s old, %d bytes, %d in total", age, h.Size, h.Count)
		if age > maxAge {
			newest.Level = hostcheck.Fail
			newest.Detail += fmt.Sprintf("; older than %s", maxAge)
		} else if h.Size < h.Previous/2 {
			newest.Level = hostcheck.Warn
			newest.Detail += fmt.Sprintf("; the one before had %d bytes: check that no data was lost", h.Previous)
		}
	}
	last := hostcheck.Result{Name: "last run", Level: hostcheck.Pass}
	switch st, err := backup.LoadState(dir); {
	case errors.Is(err, fs.ErrNotExist):
		last.Level, last.Detail = hostcheck.Warn, "none recorded in "+dir
	case err != nil:
		last.Level, last.Detail = hostcheck.Warn, err.Error()
	case st.Error != "":
		last.Level, last.Detail = hostcheck.Fail, st.Finished.Format("2006-01-02 15:04 UTC")+": "+st.Error
	default:
		last.Detail = st.Finished.Format("2006-01-02 15:04 UTC")
	}
	return []hostcheck.Result{newest, last}
}
