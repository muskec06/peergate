package cli

import (
	"bufio"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"

	"golang.org/x/term"

	"github.com/muskec06/peergate/internal/alert"
	"github.com/muskec06/peergate/internal/api"
	"github.com/muskec06/peergate/internal/audit"
	"github.com/muskec06/peergate/internal/backup"
	"github.com/muskec06/peergate/internal/deploy"
	"github.com/muskec06/peergate/internal/health"
	"github.com/muskec06/peergate/internal/inventory"
	"github.com/muskec06/peergate/internal/netbird"
	"github.com/muskec06/peergate/internal/readiness"
	"github.com/muskec06/peergate/internal/relay"
	"github.com/muskec06/peergate/internal/store"
)

const defaultDB = "/var/lib/peergate/peergate.db"

func runServe(args []string, stdout, stderr io.Writer) int {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	return serve(ctx, args, stdout, stderr)
}

// serve runs until ctx ends. It prints the address, so that port 0 can be used.
func serve(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("serve", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.Usage = func() {
		fmt.Fprintln(stderr, "Usage: peergate serve [options]")
		fmt.Fprintln(stderr)
		fmt.Fprintln(stderr, "Runs the API of the console. It only answers on this machine; to reach it from")
		fmt.Fprintln(stderr, "another one: ssh -L 8480:127.0.0.1:8480 <server>, then http://localhost:8480")
		fs.PrintDefaults()
	}
	path := fs.String("db", defaultDB, "database `file` of peergate")
	listen := fs.String("listen", "127.0.0.1:8480", "loopback `address` and port")
	netbirdURL := fs.String("netbird-url", "", "`address` of NetBird, for example https://netbird.example.com")
	tokenFile := fs.String("netbird-token", "", "`file` with an API token of a service user with the role auditor")
	dir := fs.String("dir", "", "deployment `directory` on this server, to show the state of backups and standby")
	backups := fs.String("backups", "/var/backups/peergate", "`directory` with the backups of this server")
	planDir := fs.String("plan", "", "`directory` with the network plan, to offer the scripts of gateways to operators")
	actionToken := fs.String("netbird-action-token", "", "`file` with an API token of a service user with the role admin, to offer keys to operators")
	recipient := fs.String("backup-recipient", "", "public `key` (age1...), to offer backups to operators; needs --dir")
	project := fs.String("project", backup.DefaultProject, "Compose project `name` of the deployment")
	interval := fs.Duration("interval", 30*time.Second, "time between two looks at NetBird")
	relayURL := fs.String("relay-metrics", "", "`address` of the metrics of the relay (default with --dir "+relay.DefaultURL+")")
	alerts := fs.String("alerts", "", "configuration `file` of e-mail and webhook, see docs/alerts.md")
	delay := fs.Duration("problem-delay", 2*time.Minute, "how long something must be wrong before it counts as a problem")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if fs.NArg() > 0 || (*netbirdURL == "") != (*tokenFile == "") || *actionToken != "" && *netbirdURL == "" || *recipient != "" && *dir == "" || *interval < time.Second || *delay < 0 {
		fs.Usage()
		return 2
	}
	host, _, err := net.SplitHostPort(*listen)
	if ip := net.ParseIP(host); err != nil || ip == nil || !ip.IsLoopback() {
		fmt.Fprintln(stderr, "peergate serve: --listen needs a loopback address such as 127.0.0.1:8480, because the API has no TLS of its own")
		return 2
	}
	fail := func(err error) int {
		fmt.Fprintf(stderr, "peergate serve: %v\n", err)
		return 1
	}
	s, err := store.Open(ctx, *path)
	if err != nil {
		return fail(err)
	}
	defer s.Close()
	log := slog.New(slog.NewTextHandler(stderr, nil))
	var syncer *inventory.Syncer
	if *dir != "" {
		if _, err := deploy.Load(*dir); err != nil {
			return fail(err)
		}
	}
	if *netbirdURL != "" {
		token, err := readSecret(*tokenFile)
		if err != nil {
			return fail(err)
		}
		client, err := netbird.New(netbird.Config{BaseURL: *netbirdURL, Token: token})
		if err != nil {
			return fail(err)
		}
		if syncer, err = inventory.NewSyncer(ctx, client, s, log); err != nil {
			return fail(err)
		}
	}
	actions := api.Actions{Plan: *planDir, Server: *netbirdURL}
	if *actionToken != "" {
		token, err := readSecret(*actionToken)
		if err != nil {
			return fail(err)
		}
		actions.NetBird = func(actor string) (*netbird.Client, error) {
			return netbird.New(netbird.Config{BaseURL: *netbirdURL, Token: token, Auditor: &audit.Log{Sink: s, Actor: actor, Server: *netbirdURL}})
		}
		if _, err := actions.NetBird(""); err != nil {
			return fail(err)
		}
	}
	if *recipient != "" {
		if err := backup.CheckRecipient(*recipient); err != nil {
			return fail(err)
		}
		actions.Backup = func(ctx context.Context) error {
			if skip, err := inactive(*dir); err != nil {
				return err
			} else if skip {
				return api.ErrInactive
			}
			// The timer knows for how long backups are kept, this does not.
			_, err := backup.Run(ctx, backup.Options{Dir: *dir, Out: *backups, Project: *project, Recipient: *recipient, KeepAll: true, Keep: backup.DefaultRetention})
			return err
		}
	}
	var sender *alert.Sender
	if *alerts != "" {
		if sender, err = alert.Load(*alerts, readSecret, log); err != nil {
			return fail(err)
		}
		sender.Keeper = s
	}
	listener, err := net.Listen("tcp", *listen)
	if err != nil {
		return fail(err)
	}
	// The database is closed only after the last sync.
	var running sync.WaitGroup
	defer running.Wait()
	watching, cancel := context.WithCancel(ctx)
	defer cancel()
	actions.Run = func(f func(context.Context)) { running.Go(func() { f(watching) }) }
	if syncer != nil {
		running.Go(func() { syncer.Run(watching, *interval) })
	}
	var ready *readiness.Watcher
	if *dir != "" {
		ready = readiness.New(*dir, *backups)
		running.Go(func() { ready.Run(watching, time.Minute) })
	}
	var traffic *relay.Watcher
	if *relayURL == "" && *dir != "" {
		*relayURL = relay.DefaultURL
	}
	if *relayURL != "" {
		traffic = &relay.Watcher{URL: *relayURL, Keeper: s, Log: log}
		running.Go(func() { traffic.Run(watching, *interval) })
	}
	checker := &health.Checker{Keeper: s, Disks: []string{filepath.Dir(*path)}, Delay: *delay, MaxAge: 2**interval + time.Minute, Log: log}
	// Not the nil pointers themselves: an interface with one inside is not nil.
	if syncer != nil {
		checker.Network = syncer
	}
	if ready != nil {
		checker.Readiness = ready
		checker.Disks = append(checker.Disks, *backups)
	}
	if sender != nil {
		checker.Alerts = sender
		sender.Alive = func() bool { return time.Since(checker.Saved()) < 2**interval+time.Minute }
		running.Go(func() { sender.Run(watching, *interval) })
	}
	if traffic != nil {
		checker.Relay = traffic
	}
	running.Go(func() { checker.Run(watching, *interval) })
	server := &http.Server{
		Handler:           api.New(s, syncer, ready, traffic, actions, log),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      60 * time.Second,
		IdleTimeout:       2 * time.Minute,
		ErrorLog:          slog.NewLogLogger(log.Handler(), slog.LevelWarn),
	}
	done := make(chan error, 1)
	go func() {
		<-ctx.Done()
		shutdown, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		done <- server.Shutdown(shutdown)
	}()
	fmt.Fprintf(stdout, "peergate listens on http://%s\n", listener.Addr())
	if err := server.Serve(listener); !errors.Is(err, http.ErrServerClosed) {
		return fail(err)
	}
	if err := <-done; err != nil {
		return fail(err)
	}
	return 0
}

// readSecret reads a file that nobody else may read.
func readSecret(path string) (string, error) {
	info, err := os.Stat(path)
	if err != nil {
		return "", err
	}
	if info.Mode().Perm()&0o077 != 0 {
		return "", fmt.Errorf("%s can be read by others; run: chmod 600 %s", path, path)
	}
	data, err := os.ReadFile(path)
	return strings.TrimSpace(string(data)), err
}

const userUsage = `Usage:
  peergate user [--db <file>] list
  peergate user [--db <file>] add <name> viewer|operator
  peergate user [--db <file>] passwd <name>
  peergate user [--db <file>] disable|enable <name>

A viewer sees everything, an operator can also change things. add and passwd ask
for the password, or read it as one line from standard input.
`

func runUser(args []string, stdout, stderr io.Writer) int {
	return manageUsers(args, os.Stdin, stdout, stderr)
}

func manageUsers(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("user", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	path := fs.String("db", defaultDB, "")
	if err := fs.Parse(args); errors.Is(err, flag.ErrHelp) {
		fmt.Fprint(stdout, userUsage)
		return 0
	} else if err != nil {
		fmt.Fprint(stderr, userUsage)
		return 2
	}
	want := map[string]int{"list": 1, "add": 3, "passwd": 2, "disable": 2, "enable": 2}
	command := fs.Arg(0)
	if n, ok := want[command]; !ok || fs.NArg() != n {
		fmt.Fprint(stderr, userUsage)
		return 2
	}
	fail := func(err error) int {
		fmt.Fprintf(stderr, "peergate user: %v\n", err)
		return 1
	}
	ctx := context.Background()
	s, err := store.Open(ctx, *path)
	if err != nil {
		return fail(err)
	}
	defer s.Close()
	name := fs.Arg(1)
	password := ""
	if command == "add" || command == "passwd" {
		if password, err = readPassword(stdin, stderr); err != nil {
			return fail(err)
		}
	}
	switch command {
	case "list":
		users, err := s.Users(ctx)
		if err != nil {
			return fail(err)
		}
		for _, u := range users {
			state := ""
			if u.Disabled {
				state = "  disabled"
			}
			fmt.Fprintf(stdout, "%-24s %-9s since %s%s\n", u.Name, u.Role, u.Created.Format(time.DateOnly), state)
		}
		return 0
	case "add":
		err = s.AddUser(ctx, name, password, store.Role(fs.Arg(2)))
	case "passwd":
		err = s.SetPassword(ctx, name, password)
	case "disable", "enable":
		err = s.SetDisabled(ctx, name, command == "disable")
	}
	if err != nil {
		return fail(err)
	}
	if err := audit.Record(ctx, s, systemUser(), "user."+command, name, ""); err != nil {
		return fail(fmt.Errorf("done, but not in the audit log: %w", err))
	}
	return 0
}

func readPassword(stdin io.Reader, prompt io.Writer) (string, error) {
	f, ok := stdin.(*os.File)
	if !ok || !term.IsTerminal(int(f.Fd())) {
		line, err := bufio.NewReader(stdin).ReadString('\n')
		if err != nil && !(errors.Is(err, io.EOF) && line != "") {
			return "", fmt.Errorf("read the password: %w", err)
		}
		return strings.TrimRight(line, "\r\n"), nil
	}
	var typed [2]string
	for i, text := range []string{"Password: ", "Again: "} {
		fmt.Fprint(prompt, text)
		b, err := term.ReadPassword(int(f.Fd()))
		fmt.Fprintln(prompt)
		if err != nil {
			return "", err
		}
		typed[i] = string(b)
	}
	if typed[0] != typed[1] {
		return "", errors.New("the two passwords differ")
	}
	return typed[0], nil
}
