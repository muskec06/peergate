package deploy

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

const infoName = "peergate.json"

// Info describes a rendered deployment directory.
type Info struct {
	Role   Role    `json:"role"`
	Domain string  `json:"domain"`
	TLS    TLSMode `json:"tls"`
	// Relays are the names of the relays on primary and standby, or empty.
	Relays []string `json:"relays,omitempty"`
	// ACMEEmail is only in the files of TLS mode acme.
	ACMEEmail string `json:"acme_email,omitempty"`
}

// OwnRelay is the DNS name of the relay on this server, or "".
func (i Info) OwnRelay() string {
	switch {
	case len(i.Relays) != 2:
		return ""
	case i.Role == Standby:
		return i.Relays[1]
	}
	return i.Relays[0]
}

// OtherRelay is the DNS name of the relay on the other server, or "". It leads
// to that server whichever of the two is active.
func (i Info) OtherRelay() string {
	switch {
	case len(i.Relays) != 2:
		return ""
	case i.Role == Standby:
		return i.Relays[0]
	}
	return i.Relays[1]
}

// Load reads what Init rendered into dir.
func Load(dir string) (Info, error) {
	var info Info
	data, err := os.ReadFile(filepath.Join(dir, infoName))
	if err != nil {
		return info, fmt.Errorf("not a deployment directory: %w", err)
	}
	if err := json.Unmarshal(data, &info); err != nil {
		return info, fmt.Errorf("%s: %w", infoName, err)
	}
	return info, nil
}

// CheckSecretsFile reports a problem with the secrets file in dir, among them a
// missing DNS token if the TLS mode needs one. Errors never hold a value.
func CheckSecretsFile(dir string, mode TLSMode) error {
	data, err := os.ReadFile(filepath.Join(dir, SecretsName))
	if err != nil {
		return err
	}
	if err := checkSecrets(data); err != nil {
		return err
	}
	if env, _ := parseEnv(data); mode == TLSACME && env[DNSTokenKey] == "" {
		return fmt.Errorf("%s is empty", DNSTokenKey)
	}
	return nil
}

// Files lists everything in dir that is needed to rebuild the deployment, as
// slash-separated relative paths: the rendered files, the secrets and the
// user's certificate, if there is one.
func Files(dir string) ([]string, error) {
	files := RequiredFiles()
	for _, name := range files {
		if _, err := os.Stat(filepath.Join(dir, name)); err != nil {
			return nil, err
		}
	}
	for _, name := range []string{CertFile, KeyFile} {
		if _, err := os.Stat(filepath.Join(dir, CertDir, name)); err == nil {
			files = append(files, CertDir+"/"+name)
		} else if !errors.Is(err, fs.ErrNotExist) {
			return nil, err
		}
	}
	return files, nil
}

// RequiredFiles lists the files every deployment directory has.
func RequiredFiles() []string { return append([]string{SecretsName}, fileOrder...) }

// WriteFile writes one of the files listed by Files into dir, with the mode it
// has in a deployment made by Init.
func WriteFile(dir, name string, data []byte) error {
	mode := fs.FileMode(0o644)
	if name == SecretsName || name == CertDir+"/"+KeyFile {
		mode = 0o600
	}
	path := filepath.Join(dir, filepath.FromSlash(name))
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	return writeFile(path, data, mode)
}

// Rebuild makes a deployment in dir, which must be empty, from the files of an
// earlier one. Only the secrets, the certificate and the choices in peergate.json
// are taken over. Everything that says what runs is rendered anew, because a
// backup does not prove who made it. Until SaveActivation says otherwise the server
// is not the active one: the timer for "peergate start" must not start NetBird
// before the data is there.
func Rebuild(dir string, files map[string][]byte) error {
	var info Info
	if err := json.Unmarshal(files[infoName], &info); err != nil {
		return fmt.Errorf("%s: %w", infoName, err)
	}
	env, err := parseEnv(files[SecretsName])
	if err != nil {
		return fmt.Errorf("%s: %w", SecretsName, err)
	}
	for name := range env {
		if name != DNSTokenKey && !slices.ContainsFunc(secretKeys, func(k secretKey) bool { return k.name == name }) {
			return fmt.Errorf("%s has the unknown entry %q", SecretsName, name)
		}
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	if err := WriteFile(dir, activationName, []byte("{\"active\":false,\"unfinished\":true}\n")); err != nil {
		return err
	}
	if err := WriteFile(dir, SecretsName, files[SecretsName]); err != nil {
		return err
	}
	if _, err := Init(Options{Role: info.Role, Domain: info.Domain, Dir: dir, TLS: info.TLS, ACMEEmail: info.ACMEEmail, Relays: info.Relays}); err != nil {
		return err
	}
	for _, name := range []string{CertDir + "/" + CertFile, CertDir + "/" + KeyFile} {
		if data, ok := files[name]; ok {
			if err := WriteFile(dir, name, data); err != nil {
				return err
			}
		}
	}
	return nil
}

// pinned returns an image with its digest, so that nobody can replace what a tag
// stands for.
func pinned(name, version string) (string, error) {
	for line := range strings.Lines(imagesText) {
		if line = strings.TrimSpace(line); strings.HasPrefix(line, name+":"+version+"@sha256:") {
			return line, nil
		}
	}
	return "", fmt.Errorf("images.txt has no digest of %s:%s", name, version)
}

// Images returns the images this version of peergate deploys, by service.
func Images() map[string]string {
	v, err := parseEnv(versionsEnv)
	if err != nil {
		panic(err) // embedded and covered by tests
	}
	out := map[string]string{}
	for service, image := range map[string][2]string{
		"netbird-server": {"netbirdio/netbird-server", v["NETBIRD_VERSION"]},
		"postgres":       {"postgres", v["POSTGRES_VERSION"]},
	} {
		if out[service], err = pinned(image[0], image[1]); err != nil {
			panic(err) // the same
		}
	}
	return out
}

// NetBirdVersion returns the version of NetBird that is deployed.
func NetBirdVersion() string {
	v, err := parseEnv(versionsEnv)
	if err != nil {
		panic(err) // embedded and covered by tests
	}
	return v["NETBIRD_VERSION"]
}
