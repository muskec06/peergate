package cli

import (
	"flag"
	"fmt"
	"io"
	"path/filepath"
	"strings"

	"github.com/muskec06/peergate/internal/deploy"
)

func runInit(args []string, stdout, stderr io.Writer) int {
	var o deploy.Options
	fs := flag.NewFlagSet("init", flag.ContinueOnError)
	fs.Usage = func() {
		fmt.Fprintln(fs.Output(), "Usage: peergate init --role primary|standby --domain <name> --out <dir>")
		fmt.Fprintln(fs.Output(), "         --acme-email <address> | --tls files  [--relays <name>,<name>]")
		fmt.Fprintln(fs.Output(), "         [--secrets <file>] [--force]")
		fmt.Fprintln(fs.Output())
		fmt.Fprintln(fs.Output(), "Renders the deployment directory of a server. It starts nothing and connects to nothing.")
		fmt.Fprintln(fs.Output())
		fs.PrintDefaults()
	}
	fs.StringVar((*string)(&o.Role), "role", "", "`role` of this server: primary or standby")
	fs.StringVar(&o.Domain, "domain", "", "public DNS `name` of the NetBird server, the same for both servers")
	fs.StringVar(&o.Dir, "out", "", "`directory` to render into")
	fs.StringVar((*string)(&o.TLS), "tls", string(deploy.TLSACME), "certificate `source`: acme (Let's Encrypt, DNS at Cloudflare) or files (your own)")
	fs.StringVar(&o.ACMEEmail, "acme-email", "", "contact `address` for Let's Encrypt; needed for --tls acme")
	fs.Func("relays", "DNS `names` of the relays on primary and standby, separated by a comma, the same for both servers (recommended with a standby)", func(s string) error {
		o.Relays = strings.Split(s, ",")
		return nil
	})
	fs.StringVar(&o.SecretsFile, "secrets", "", "existing secrets `file` to take over; needed for a standby (.env of the primary)")
	fs.BoolVar(&o.Force, "force", false, "overwrite rendered files that differ (secrets are never replaced)")
	if code, ok := parseFlags(fs, args, stdout, stderr); !ok {
		return code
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
	if o.TLS == deploy.TLSFiles {
		fmt.Fprintf(stdout, "Put the certificate chain and key into %s as %s and %s.\n",
			filepath.Join(o.Dir, deploy.CertDir), deploy.CertFile, deploy.KeyFile)
	} else if deploy.CheckSecretsFile(o.Dir, o.TLS) != nil {
		fmt.Fprintf(stdout, "Set %s in %s before starting.\n", deploy.DNSTokenKey, deploy.SecretsName)
	}
	return 0
}
