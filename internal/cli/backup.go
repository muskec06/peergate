package cli

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"syscall"

	"github.com/muskec06/peergate/internal/backup"
)

func runBackup(args []string, stdout, stderr io.Writer) int {
	if len(args) > 0 {
		switch args[0] {
		case "keygen":
			return runBackupKeygen(args[1:], stdout, stderr)
		case "pull":
			return runBackupPull(args[1:], stdout, stderr)
		case "serve":
			return runBackupServe(args[1:], os.Stdin, stdout, stderr)
		}
	}
	o := backup.Options{Keep: backup.DefaultRetention}
	fs := flag.NewFlagSet("backup", flag.ContinueOnError)
	fs.Usage = func() {
		fmt.Fprintln(fs.Output(), "Usage: peergate backup --dir <dir> --out <dir> --recipient <public key> [options]")
		fmt.Fprintln(fs.Output(), "       peergate backup keygen --out <file>")
		fmt.Fprintln(fs.Output(), "       peergate backup pull --dir <dir> --out <dir> --from <user@host> --ssh-key <file>")
		fmt.Fprintln(fs.Output(), "       peergate backup serve --out <dir> --domain <name>")
		fmt.Fprintln(fs.Output())
		fmt.Fprintln(fs.Output(), "Writes one encrypted file with everything needed to rebuild the server, then")
		fmt.Fprintln(fs.Output(), "removes backups that are no longer needed. The server keeps running.")
		fmt.Fprintln(fs.Output(), "keygen makes the key pair. Do that on your own computer, not on the server.")
		fmt.Fprintln(fs.Output(), "pull runs on the standby and copies new backups from the primary, where its SSH")
		fmt.Fprintln(fs.Output(), "key is bound to serve.")
		fmt.Fprintln(fs.Output())
		fs.PrintDefaults()
	}
	fs.StringVar(&o.Dir, "dir", "", "deployment `directory` made by \"peergate init\"")
	fs.StringVar(&o.Out, "out", "", "`directory` for the backups")
	fs.StringVar(&o.Recipient, "recipient", "", "public `key` (age1...) to encrypt to")
	fs.StringVar(&o.Project, "project", backup.DefaultProject, "Compose project `name` of the deployment")
	ifActive := fs.Bool("if-active", false, "do nothing if this server is not the active one; for a timer")
	keepFlags(fs, &o.Keep)
	if code, ok := parseFlags(fs, args, stdout, stderr); !ok {
		return code
	}
	if o.Dir == "" || o.Out == "" || o.Recipient == "" {
		fmt.Fprintln(stderr, "peergate backup: --dir, --out and --recipient are required")
		return 2
	}
	if *ifActive {
		if skip, err := inactive(o.Dir); err != nil {
			fmt.Fprintf(stderr, "peergate backup: %v\n", err)
			return 1
		} else if skip {
			fmt.Fprintln(stdout, "not the active server: no backup made")
			return 0
		}
	}
	// Stopped by hand or by systemd: clean up instead of dying in the middle.
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	st, err := backup.Run(ctx, o)
	if st.File != "" {
		fmt.Fprintf(stdout, "written  %s (%d bytes)\n", st.File, st.Size)
	}
	for _, name := range st.Removed {
		fmt.Fprintf(stdout, "removed  %s\n", name)
	}
	if err != nil {
		fmt.Fprintf(stderr, "peergate backup: %v\n", err)
		return 1
	}
	return 0
}

func keepFlags(fs *flag.FlagSet, keep *backup.Retention) {
	fs.IntVar(&keep.Daily, "keep-daily", keep.Daily, "number of days to keep a backup of")
	fs.IntVar(&keep.Weekly, "keep-weekly", keep.Weekly, "number of weeks to keep a backup of")
	fs.IntVar(&keep.Monthly, "keep-monthly", keep.Monthly, "number of months to keep a backup of")
}

func runBackupPull(args []string, stdout, stderr io.Writer) int {
	o := backup.PullOptions{Keep: backup.DefaultRetention}
	fs := flag.NewFlagSet("backup pull", flag.ContinueOnError)
	fs.Usage = func() {
		fmt.Fprintln(fs.Output(), "Usage: peergate backup pull --dir <dir> --out <dir> --from <user@host> --ssh-key <file> [options]")
		fmt.Fprintln(fs.Output())
		fs.PrintDefaults()
	}
	fs.StringVar(&o.Dir, "dir", "", "deployment `directory` of the standby")
	fs.StringVar(&o.Out, "out", "", "`directory` for the copies")
	fs.StringVar(&o.From, "from", "", "SSH `user@host` of the primary")
	fs.IntVar(&o.Port, "port", 22, "SSH `port` of the primary")
	fs.StringVar(&o.KeyFile, "ssh-key", "", "private SSH key `file` for the primary")
	fs.StringVar(&o.KnownHosts, "known-hosts", "", "`file` with the host key of the primary (default: the one of ssh)")
	keepFlags(fs, &o.Keep)
	if code, ok := parseFlags(fs, args, stdout, stderr); !ok {
		return code
	}
	if o.Dir == "" || o.Out == "" || o.From == "" || o.KeyFile == "" {
		fmt.Fprintln(stderr, "peergate backup pull: --dir, --out, --from and --ssh-key are required")
		return 2
	}
	// The active server makes the backups; after a failover the timer goes on.
	if standby, err := inactive(o.Dir); err != nil {
		fmt.Fprintf(stderr, "peergate backup pull: %v\n", err)
		return 1
	} else if !standby {
		fmt.Fprintln(stdout, "this is the active server: nothing to copy")
		return 0
	}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	st, copied, err := backup.Pull(ctx, o)
	for _, name := range copied {
		fmt.Fprintf(stdout, "copied   %s\n", name)
	}
	for _, name := range st.Removed {
		fmt.Fprintf(stdout, "removed  %s\n", name)
	}
	if err != nil {
		fmt.Fprintf(stderr, "peergate backup pull: %v\n", err)
		return 1
	}
	fmt.Fprintf(stdout, "newest   %s\n", st.LastSuccess.Format("2006-01-02 15:04 UTC"))
	return 0
}

func runBackupServe(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("backup serve", flag.ContinueOnError)
	fs.Usage = func() {
		fmt.Fprintln(fs.Output(), "Usage: peergate backup serve --out <dir> --domain <name>")
		fmt.Fprintln(fs.Output())
		fmt.Fprintln(fs.Output(), "Answers \"peergate backup pull\" on standard input and output. Meant as the only")
		fmt.Fprintln(fs.Output(), "command an SSH key of the standby can run; see docs/deploy/backup.md.")
		fmt.Fprintln(fs.Output())
		fs.PrintDefaults()
	}
	out := fs.String("out", "", "`directory` with the backups")
	domain := fs.String("domain", "", "`domain` of the deployment")
	if code, ok := parseFlags(fs, args, stdout, stderr); !ok {
		return code
	}
	if *out == "" || *domain == "" {
		fmt.Fprintln(stderr, "peergate backup serve: --out and --domain are required")
		return 2
	}
	if err := backup.Serve(*out, *domain, stdin, stdout); err != nil {
		fmt.Fprintf(stderr, "peergate backup serve: %v\n", err)
		return 1
	}
	return 0
}

func runBackupKeygen(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("backup keygen", flag.ContinueOnError)
	fs.Usage = func() {
		fmt.Fprintln(fs.Output(), "Usage: peergate backup keygen --out <file>")
		fmt.Fprintln(fs.Output())
		fs.PrintDefaults()
	}
	out := fs.String("out", "", "`file` for the private key")
	if code, ok := parseFlags(fs, args, stdout, stderr); !ok {
		return code
	}
	if *out == "" {
		fmt.Fprintln(stderr, "peergate backup keygen: --out is required")
		return 2
	}
	public, err := backup.NewKey(*out)
	if err != nil {
		fmt.Fprintf(stderr, "peergate backup keygen: %v\n", err)
		return 1
	}
	fmt.Fprintf(stdout, "Private key: %s\n", *out)
	fmt.Fprintln(stdout, "Keep it off the servers and keep a second copy: without it no backup can be read.")
	fmt.Fprintf(stdout, "Public key for --recipient: %s\n", public)
	return 0
}

// parseFlags handles help, wrong flags and left-over arguments. If ok is false
// the command ends with code.
func parseFlags(fs *flag.FlagSet, args []string, stdout, stderr io.Writer) (code int, ok bool) {
	fs.SetOutput(stderr)
	if len(args) == 1 && (args[0] == "-h" || args[0] == "--help") {
		fs.SetOutput(stdout)
	}
	if err := fs.Parse(args); errors.Is(err, flag.ErrHelp) {
		return 0, false
	} else if err != nil {
		return 2, false
	}
	if fs.NArg() > 0 {
		fmt.Fprintf(stderr, "peergate %s: unexpected argument %q\n", fs.Name(), fs.Arg(0))
		return 2, false
	}
	return 0, true
}
