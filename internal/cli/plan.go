package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"os/user"
	"path/filepath"
	"syscall"

	"github.com/muskec06/peergate/internal/audit"
	"github.com/muskec06/peergate/internal/netbird"
	"github.com/muskec06/peergate/internal/plan"
)

const planUsage = `Usage:
  peergate plan check <dir>          check the network plan in a directory
  peergate plan export <dir> <file>  write it as OpenTofu configuration (.tf.json)
  peergate plan diff [--json] <dir>  show what applying it would change
  peergate plan apply --state <dir> [--confirm <code>] [--tofu <program>] <dir>
                                     change NetBird; without the code that belongs
                                     to the diff, only show it

check and export connect to nothing; exit code 0 if the plan can be used, 1 if
not. diff only reads from NetBird; exit code 0 if nothing would change, 2 if
something would, 1 for errors. diff and apply take the address of the server
from NB_MANAGEMENT_URL and an API token from NB_PAT. The state directory must be
kept: it has the state of OpenTofu and the audit log.
`

func runPlan(args []string, stdout, stderr io.Writer) int {
	if len(args) > 0 && (args[0] == "-h" || args[0] == "--help") {
		fmt.Fprint(stdout, planUsage)
		return 0
	}
	switch {
	case len(args) == 2 && args[0] == "check":
		p := loadPlan(args[1], stdout, stderr)
		if p == nil {
			return 1
		}
		lans, devices := 0, 0
		for _, s := range p.Sites {
			lans += len(s.LANs)
			for _, lan := range s.LANs {
				devices += len(lan.Devices)
			}
		}
		fmt.Fprintf(stdout, "%s: %d sites, %d LANs, %d devices, %d roles, %d access rules\n",
			p.Name, len(p.Sites), lans, devices, len(p.Roles), len(p.Access))
		return 0
	case len(args) == 3 && args[0] == "export":
		p := loadPlan(args[1], stdout, stderr)
		if p == nil {
			return 1
		}
		data, err := p.Export()
		if err == nil {
			err = os.WriteFile(args[2], data, 0o644)
		}
		if err != nil {
			fmt.Fprintf(stderr, "peergate plan: %v\n", err)
			return 1
		}
		return 0
	case len(args) >= 1 && args[0] == "apply":
		return planApply(args[1:], stdout, stderr)
	case len(args) >= 2 && args[0] == "diff":
		asJSON := args[1] == "--json"
		if rest := args[1:]; !asJSON && len(rest) == 1 || asJSON && len(rest) == 2 {
			return planDiff(rest[len(rest)-1], asJSON, stdout, stderr)
		}
		fmt.Fprint(stderr, planUsage)
		return 1
	}
	fmt.Fprint(stderr, planUsage)
	return 2
}

func planDiff(dir string, asJSON bool, stdout, stderr io.Writer) int {
	// Problems must not mix with the JSON.
	p := loadPlan(dir, stderr, stderr)
	if p == nil {
		return 1
	}
	var d *plan.Diff
	client, err := netbird.New(netbird.Config{BaseURL: os.Getenv("NB_MANAGEMENT_URL"), Token: os.Getenv("NB_PAT")})
	if err == nil {
		d, err = p.Compare(context.Background(), client)
	}
	if err != nil {
		fmt.Fprintf(stderr, "peergate plan: %v\n", err)
		return 1
	}
	if asJSON {
		enc := json.NewEncoder(stdout)
		enc.SetEscapeHTML(false)
		enc.SetIndent("", "  ")
		if err := enc.Encode(d); err != nil {
			fmt.Fprintf(stderr, "peergate plan: %v\n", err)
			return 1
		}
	} else {
		printDiff(stdout, d)
	}
	if len(d.Changes) > 0 {
		return 2
	}
	return 0
}

func planApply(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("plan apply", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	state := fs.String("state", "", "")
	code := fs.String("confirm", "", "")
	tofu := fs.String("tofu", "tofu", "")
	if err := fs.Parse(args); err != nil || fs.NArg() != 1 || *state == "" {
		fmt.Fprint(stderr, planUsage)
		return 2
	}
	fail := func(err error) int {
		fmt.Fprintf(stderr, "peergate plan: %v\n", err)
		return 1
	}
	p := loadPlan(fs.Arg(0), stdout, stderr)
	if p == nil {
		return 1
	}
	if err := os.MkdirAll(*state, 0o700); err != nil {
		return fail(err)
	}
	server := os.Getenv("NB_MANAGEMENT_URL")
	log, err := audit.Open(filepath.Join(*state, "audit.jsonl"))
	if err != nil {
		return fail(err)
	}
	defer log.Close()
	client, err := netbird.New(netbird.Config{BaseURL: server, Token: os.Getenv("NB_PAT"), Auditor: &audit.Log{Sink: log, Actor: systemUser(), Server: server}})
	if err != nil {
		return fail(err)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	d, err := p.Compare(ctx, client)
	if err != nil {
		return fail(err)
	}
	printDiff(stdout, d)
	if len(d.Changes) == 0 {
		return 0
	}
	if *code != d.Code(server) {
		if *code != "" {
			fmt.Fprintf(stderr, "peergate plan: %v\n", plan.ErrNotConfirmed)
		}
		fmt.Fprintf(stdout, "\nNothing was changed. To make these changes on %s, add: --confirm %s\n", server, d.Code(server))
		return 1
	}
	fmt.Fprintf(stdout, "\nApplying to %s ...\n", server)
	// A relative path would be looked up in the state directory.
	program, err := exec.LookPath(*tofu)
	if err == nil {
		program, err = filepath.Abs(program)
	}
	if err != nil {
		return fail(err)
	}
	var output bytes.Buffer
	err = p.Apply(ctx, plan.ApplyOptions{Client: client, Server: server, Code: *code, Dir: *state, Tofu: program, Log: &output})
	if err != nil {
		_, _ = output.WriteTo(stderr)
		return fail(err)
	}
	after, err := p.Compare(context.Background(), client)
	if err != nil {
		return fail(err)
	}
	if len(after.Changes) > 0 {
		printDiff(stdout, after)
		return fail(errors.New("applied, but NetBird still differs from the plan"))
	}
	fmt.Fprintln(stdout, "Done. NetBird matches the plan.")
	return 0
}

func printDiff(w io.Writer, d *plan.Diff) {
	signs := map[string]string{plan.Add: "+", plan.Modify: "~", plan.Remove: "-"}
	count := map[string]int{}
	for _, c := range d.Changes {
		count[c.Action]++
		fmt.Fprintf(w, "%s %s %s\n", signs[c.Action], c.Kind, c.Name)
		for _, f := range c.Fields {
			fmt.Fprintf(w, "    %s: %q -> %q\n", f.Name, f.Old, f.New)
		}
	}
	if len(d.Changes) == 0 {
		fmt.Fprintln(w, "NetBird matches the plan.")
	} else {
		fmt.Fprintf(w, "%d to add, %d to change, %d to remove\n", count[plan.Add], count[plan.Modify], count[plan.Remove])
	}
	if len(d.Outside) > 0 {
		fmt.Fprintln(w, "\nNot in the plan, stays as it is:")
		for _, o := range d.Outside {
			fmt.Fprintf(w, "  %s %s\n", o.Kind, o.Name)
		}
	}
	if len(d.Warnings) > 0 {
		fmt.Fprintln(w, "\nWarnings:")
		for _, text := range d.Warnings {
			fmt.Fprintf(w, "  %s\n", text)
		}
	}
}

// loadPlan prints what is wrong with the plan and returns nil if it cannot be
// used.
func loadPlan(dir string, stdout, stderr io.Writer) *plan.Plan {
	p, problems, err := plan.Load(dir)
	if err != nil {
		fmt.Fprintf(stderr, "peergate plan: %v\n", err)
		return nil
	}
	problems = append(problems, p.CheckAddresses()...)
	for _, problem := range problems {
		fmt.Fprintln(stdout, problem)
	}
	if plan.HasErrors(problems) {
		return nil
	}
	return p
}

// systemUser is the actor of what is done on the command line.
func systemUser() string {
	if u, err := user.Current(); err == nil {
		return u.Username
	}
	return "unknown"
}
