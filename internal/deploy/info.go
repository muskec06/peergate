package deploy

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

const infoName = "peergate.json"

// Info describes a rendered deployment directory.
type Info struct {
	Role   Role    `json:"role"`
	Domain string  `json:"domain"`
	TLS    TLSMode `json:"tls"`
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
	files := append([]string{SecretsName}, fileOrder...)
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
