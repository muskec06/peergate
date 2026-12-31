package cli

import (
	"context"
	"flag"
	"fmt"
	"io"
	"net"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/muskec06/peergate/internal/backup"
	"github.com/muskec06/peergate/internal/deploy"
	"github.com/muskec06/peergate/internal/failover"
)

func runFailover(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("failover", flag.ContinueOnError)
	fs.Usage = func() {
		fmt.Fprintln(fs.Output(), "Usage: peergate failover --dir <dir> --backups <dir> --key <file> [--confirm <domain>]")
		fmt.Fprintln(fs.Output())
		fmt.Fprintln(fs.Output(), "Makes this server the active one with the data of the newest backup. Without")
		fmt.Fprintln(fs.Output(), "--confirm it only shows what would happen; that needs no key.")
		fmt.Fprintln(fs.Output(), "Read docs/deploy/failover.md before.")
		fmt.Fprintln(fs.Output())
		fs.PrintDefaults()
	}
	dir := fs.String("dir", "", "deployment `directory` of this server")
	project := fs.String("project", backup.DefaultProject, "Compose project `name` of the deployment")
	backups := fs.String("backups", "", "`directory` with the copies of the backups")
	file := fs.String("file", "", "backup `file` to use instead of the newest one")
	key := fs.String("key", "", "private key `file` of the backups; /dev/stdin reads it from the input")
	confirm := fs.String("confirm", "", "do it; must be the `domain` of the deployment")
	isOff := fs.Bool("other-server-is-off", false, "go on although NetBird still answers somewhere; only if you made sure that the other server is cut off")
	if code, ok := parseFlags(fs, args, stdout, stderr); !ok {
		return code
	}
	if *dir == "" || (*backups == "") == (*file == "") || (*confirm != "" && *key == "") {
		fmt.Fprintln(stderr, "peergate failover: --dir, one of --backups and --file, and with --confirm also --key are required")
		return 2
	}
	fail := func(err error) int {
		fmt.Fprintf(stderr, "peergate failover: %v\n", err)
		return 1
	}
	ctx, stop := untilInterrupted()
	defer stop()
	s, err := failover.Open(*dir, *project)
	if err != nil {
		return fail(err)
	}
	if *confirm != "" && *confirm != s.Info.Domain {
		return fail(fmt.Errorf("--confirm says %q, but this deployment is for %q", *confirm, s.Info.Domain))
	}
	plan, err := s.Plan(*backups, *file)
	if err != nil {
		return fail(err)
	}
	fmt.Fprintf(stdout, "Domain:  %s\n", s.Info.Domain)
	fmt.Fprintf(stdout, "Backup:  %s\n", plan.Backup)
	fmt.Fprintf(stdout, "Made:    %s, %s ago. Every change since then will be lost.\n",
		plan.Created.Format("2006-01-02 15:04 UTC"), plan.Age.Round(time.Minute))
	if err := s.CheckReady(ctx, *isOff); err != nil {
		return fail(err)
	}
	if *confirm == "" {
		fmt.Fprintln(stdout, "\nNetBird does not answer on the other server. That does not prove that it is off:")
		fmt.Fprintln(stdout, "make sure of it, for example in the panel of the provider.")
		fmt.Fprintf(stdout, "Nothing was changed. To take over, add: --confirm %s\n", s.Info.Domain)
		return 0
	}

	r, err := s.Failover(ctx, plan, *key, *isOff)
	if err != nil {
		return fail(err)
	}
	fmt.Fprintf(stdout, "\nThis server is active: %d peers, data loaded after %.0fs, API after %.0fs.\n",
		r.Content.Peers, r.Restore.Seconds(), r.API.Seconds())
	if r.Again > 0 {
		fmt.Fprintf(stdout, "NetBird ended by itself while it started and was started again (%d). Why: docker compose logs netbird-server\n", r.Again)
	}
	if r.CertErr != nil {
		fmt.Fprintf(stdout, "WARNING: devices will not accept the certificate: %v\n", r.CertErr)
	}
	printDNSChange(ctx, stdout, s.Info)
	return 0
}

// printDNSChange shows what a human has to change at the DNS provider.
func printDNSChange(ctx context.Context, stdout io.Writer, info deploy.Info) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	lookup := func(name string) string {
		if name == "" {
			return ""
		}
		found, _ := net.DefaultResolver.LookupHost(ctx, name)
		return strings.Join(found, ", ")
	}
	here := lookup(info.OwnRelay())
	if here == "" {
		here = "<the public address of this server>"
	}
	fmt.Fprintf(stdout, "\nNow change the DNS record; until then the devices do not find this server:\n")
	fmt.Fprintf(stdout, "  %s -> %s (\"DNS only\", TTL 60)\n", info.Domain, here)
	if now := lookup(info.Domain); now != "" {
		fmt.Fprintf(stdout, "  it leads to %s now\n", now)
	}
	fmt.Fprintln(stdout, "Leave the records of the relays as they are.")
	fmt.Fprintln(stdout, "Devices keep the old address for some minutes: all are back about 10 minutes after the change.")
	fmt.Fprintln(stdout, "The console has to be started here, too: systemctl enable --now peergate-serve")
}

func runStart(args []string, stdout, stderr io.Writer) int {
	var o failover.StartOptions
	fs := flag.NewFlagSet("start", flag.ContinueOnError)
	fs.Usage = func() {
		fmt.Fprintln(fs.Output(), "Usage: peergate start --dir <dir> [--if-down | --activate]")
		fmt.Fprintln(fs.Output())
		fmt.Fprintln(fs.Output(), "Starts the deployment on the active server, unless NetBird answers on the other one.")
		fmt.Fprintln(fs.Output())
		fs.PrintDefaults()
	}
	dir := fs.String("dir", "", "deployment `directory` of this server")
	project := fs.String("project", backup.DefaultProject, "Compose project `name` of the deployment")
	fs.BoolVar(&o.IfDown, "if-down", false, "do nothing if NetBird runs or this server is not the active one; for a timer")
	fs.BoolVar(&o.Activate, "activate", false, "take back a \"peergate stop\": active again, with the data this server has")
	if code, ok := parseFlags(fs, args, stdout, stderr); !ok {
		return code
	}
	if *dir == "" || (o.IfDown && o.Activate) {
		fmt.Fprintln(stderr, "peergate start: --dir is required, and --if-down and --activate exclude each other")
		return 2
	}
	return withServer("start", *dir, *project, stderr, func(ctx context.Context, s *failover.Server) error {
		started, err := s.Start(ctx, o)
		if started {
			fmt.Fprintln(stdout, "started")
		}
		return err
	})
}

func runStop(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("stop", flag.ContinueOnError)
	fs.Usage = func() {
		fmt.Fprintln(fs.Output(), "Usage: peergate stop --dir <dir>")
		fmt.Fprintln(fs.Output())
		fmt.Fprintln(fs.Output(), "Stops NetBird on this server for good, so that the other one can take over.")
		fmt.Fprintln(fs.Output(), "The relay and the database go on, the relay after a short interruption.")
		fmt.Fprintln(fs.Output())
		fs.PrintDefaults()
	}
	dir := fs.String("dir", "", "deployment `directory` of this server")
	project := fs.String("project", backup.DefaultProject, "Compose project `name` of the deployment")
	if code, ok := parseFlags(fs, args, stdout, stderr); !ok {
		return code
	}
	if *dir == "" {
		fmt.Fprintln(stderr, "peergate stop: --dir is required")
		return 2
	}
	return withServer("stop", *dir, *project, stderr, func(ctx context.Context, s *failover.Server) error {
		err := s.Stop(ctx)
		if err == nil {
			fmt.Fprintln(stdout, "NetBird is stopped and will not start here by itself.")
		}
		return err
	})
}

// untilInterrupted is for commands that must not stop halfway because the SSH
// connection they were called over is gone. Ctrl-C still ends them.
func untilInterrupted() (context.Context, context.CancelFunc) {
	signal.Ignore(syscall.SIGHUP, syscall.SIGPIPE)
	return signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
}

func withServer(name, dir, project string, stderr io.Writer, do func(context.Context, *failover.Server) error) int {
	ctx, stop := untilInterrupted()
	defer stop()
	s, err := failover.Open(dir, project)
	if err == nil {
		err = do(ctx, s)
	}
	if err != nil {
		fmt.Fprintf(stderr, "peergate %s: %v\n", name, err)
		return 1
	}
	return 0
}

// inactive tells whether a human stopped the server in dir or never activated it.
func inactive(dir string) (bool, error) {
	a, _, err := deploy.LoadActivation(dir)
	return !a.Active, err
}
