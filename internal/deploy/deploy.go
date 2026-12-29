// Package deploy renders the deployment directory of a NetBird server.
package deploy

import (
	"bytes"
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"net/netip"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"text/template"
)

// Role tells which of the two servers a directory is for.
type Role string

const (
	Primary Role = "primary"
	Standby Role = "standby"
)

// TLSMode tells where the certificate comes from.
type TLSMode string

const (
	TLSACME  TLSMode = "acme"  // Let's Encrypt through a DNS-01 challenge at Cloudflare
	TLSFiles TLSMode = "files" // provided by the user in CertDir
)

// Files the user provides in TLSFiles mode, and the token for TLSACME mode.
const (
	CertDir     = "certs"
	CertFile    = "fullchain.pem"
	KeyFile     = "privkey.pem"
	DNSTokenKey = "CF_DNS_API_TOKEN"
)

const (
	// EdgeSubnet is the Docker network of a server; the network plan avoids it.
	EdgeSubnet = "172.30.0.0/24"
	proxyIP    = "172.30.0.10"
)

//go:embed templates
var templateFS embed.FS

//go:embed images.txt
var imagesText string

//go:embed versions.env
var versionsEnv []byte

// Options describes the wanted deployment.
type Options struct {
	Role   Role
	Domain string // public DNS name, the same for both servers
	Dir    string // directory to render into
	TLS    TLSMode
	// ACMEEmail is the contact address of the Let's Encrypt account (TLSACME only).
	ACMEEmail string
	// Relays are the DNS names of the relays on the primary and on the standby,
	// in this order and the same for both servers. Without them NetBird uses the
	// relay built into its server, which is lost together with it.
	Relays []string
	// SecretsFile is an existing secrets file to take over. A standby needs the
	// one of the primary; a primary without one gets new secrets.
	SecretsFile string
	Force       bool // overwrite rendered files that differ; never the secrets
}

// FileState tells what Init did with a file.
type FileState string

const (
	Created   FileState = "created"
	Updated   FileState = "updated"
	Unchanged FileState = "unchanged"
)

// FileResult is the outcome for one file, named relative to Options.Dir.
type FileResult struct {
	Name  string
	State FileState
}

var domainPattern = regexp.MustCompile(`^([a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?\.)+[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?$`)

// The address ends up in a Compose file, so only plain characters are allowed.
var emailPattern = regexp.MustCompile(`^[A-Za-z0-9._+-]+@[A-Za-z0-9.-]+\.[A-Za-z0-9-]+$`)

func checkName(what, name string) error {
	if _, err := netip.ParseAddr(name); err == nil {
		return fmt.Errorf("%s must be a DNS name, not an IP address", what)
	}
	if len(name) > 253 || !domainPattern.MatchString(name) {
		return fmt.Errorf("%s %q must be a lower-case DNS name such as netbird.example.com, without scheme, port or path", what, name)
	}
	return nil
}

func (o Options) validate() error {
	if o.Role != Primary && o.Role != Standby {
		return fmt.Errorf("role must be %s or %s, not %q", Primary, Standby, o.Role)
	}
	if err := checkName("domain", o.Domain); err != nil {
		return err
	}
	if len(o.Relays) != 0 {
		if len(o.Relays) != 2 {
			return errors.New("relays need two DNS names: the one of the primary and the one of the standby")
		}
		for _, name := range o.Relays {
			if err := checkName("relay", name); err != nil {
				return err
			}
		}
		if o.Relays[0] == o.Relays[1] || slices.Contains(o.Relays, o.Domain) {
			return errors.New("the domain and the two relays need three different DNS names")
		}
	}
	switch o.TLS {
	case TLSACME:
		if !emailPattern.MatchString(o.ACMEEmail) {
			return fmt.Errorf("TLS mode %s needs a valid contact e-mail address, not %q", TLSACME, o.ACMEEmail)
		}
	case TLSFiles:
		if o.ACMEEmail != "" {
			return fmt.Errorf("TLS mode %s does not use an e-mail address", TLSFiles)
		}
	default:
		return fmt.Errorf("TLS mode must be %s or %s, not %q", TLSACME, TLSFiles, o.TLS)
	}
	if o.Dir == "" {
		return errors.New("output directory is empty")
	}
	return nil
}

// routesName is the only rendered file that depends on whether the server is the
// active one.
const routesName = "traefik/routes.yaml"

// render returns the content of every file except the secrets file, by name.
func render(o Options, active bool) (map[string][]byte, error) {
	versions, err := parseEnv(versionsEnv)
	if err != nil {
		return nil, fmt.Errorf("versions.env: %w", err)
	}
	data := map[string]any{
		"Role":       string(o.Role),
		"Standby":    o.Role == Standby,
		"Domain":     o.Domain,
		"TLS":        string(o.TLS),
		"ACME":       o.TLS == TLSACME,
		"ACMEEmail":  o.ACMEEmail,
		"EdgeSubnet": EdgeSubnet,
		"ProxyIP":    proxyIP,
		"Active":     active,
		"Relays":     o.Relays,
		"OwnRelay":   Info{Role: o.Role, Relays: o.Relays}.OwnRelay(),
		"Versions": map[string]string{
			"NetBird":   versions["NETBIRD_VERSION"],
			"Dashboard": versions["DASHBOARD_VERSION"],
			"Postgres":  versions["POSTGRES_VERSION"],
			"Traefik":   versions["TRAEFIK_VERSION"],
		},
	}
	tmpl, err := template.New("").Option("missingkey=error").Funcs(template.FuncMap{"image": pinned}).ParseFS(templateFS, "templates/*")
	if err != nil {
		return nil, err
	}
	files := map[string][]byte{}
	for _, t := range tmpl.Templates() {
		if t.Name() == "" {
			continue
		}
		var buf bytes.Buffer
		if err := t.Execute(&buf, data); err != nil {
			return nil, err
		}
		name := t.Name()
		if name == "traefik.yaml" {
			name = routesName
		}
		files[name] = buf.Bytes()
	}
	return files, nil
}

// fileOrder is also the order of the results.
var fileOrder = []string{"docker-compose.yml", "config.yaml", routesName, "dashboard.env", "postgres-init.sql", infoName}

// Init renders the deployment into o.Dir. It checks everything before it writes
// anything, and can be repeated: existing secrets are always kept.
func Init(o Options) ([]FileResult, error) {
	if err := o.validate(); err != nil {
		return nil, err
	}
	a, decided, err := LoadActivation(o.Dir)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	files, err := render(o, a.Active || (!decided && o.Role == Primary))
	if err != nil {
		return nil, err
	}

	states := map[string]FileState{}
	var changed []string
	rendered := false // the directory was rendered before
	for _, name := range fileOrder {
		old, err := os.ReadFile(filepath.Join(o.Dir, name))
		switch {
		case errors.Is(err, fs.ErrNotExist):
			states[name] = Created
			continue
		case err != nil:
			return nil, err
		case bytes.Equal(old, files[name]):
			states[name] = Unchanged
		default:
			states[name] = Updated
			changed = append(changed, name)
		}
		rendered = true
	}
	secrets, secretsState, err := prepareSecrets(o, rendered)
	if err != nil {
		return nil, err
	}
	if len(changed) > 0 && !o.Force {
		return nil, fmt.Errorf("these files in %s differ from what would be written: %s; use --force to overwrite them",
			o.Dir, strings.Join(changed, ", "))
	}

	if err := os.MkdirAll(o.Dir, 0o700); err != nil {
		return nil, err
	}
	if o.TLS == TLSFiles {
		// Otherwise Docker would create it, readable for everyone.
		if err := os.MkdirAll(filepath.Join(o.Dir, CertDir), 0o700); err != nil {
			return nil, err
		}
	}
	// Secrets first: if a later write fails, the next run still finds them.
	secretsPath := filepath.Join(o.Dir, SecretsName)
	if secretsState == Created {
		err = writeFile(secretsPath, secrets, 0o600)
	} else {
		err = os.Chmod(secretsPath, 0o600)
	}
	if err != nil {
		return nil, err
	}
	results := []FileResult{{SecretsName, secretsState}}
	for _, name := range fileOrder {
		if states[name] != Unchanged {
			// Readable for all: containers read these under other user IDs.
			if err := WriteFile(o.Dir, name, files[name]); err != nil {
				return results, err
			}
		}
		results = append(results, FileResult{name, states[name]})
	}
	return results, nil
}

// writeFile replaces a file atomically. The mode does not depend on the umask.
func writeFile(path string, data []byte, mode fs.FileMode) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), ".peergate-*") // mode 0600
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name()) // fails after the rename, as it should
	_, err = tmp.Write(data)
	err = errors.Join(err, tmp.Chmod(mode), tmp.Sync(), tmp.Close())
	if err != nil {
		return err
	}
	if err := os.Rename(tmp.Name(), path); err != nil {
		return err
	}
	// Or a power cut could take back a "peergate stop" that has said it is done.
	// Not every file system supports this.
	if dir, err := os.Open(filepath.Dir(path)); err == nil {
		dir.Sync()
		dir.Close()
	}
	return nil
}
