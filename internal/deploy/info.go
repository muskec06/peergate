package deploy

import (
	"encoding/json"
	"fmt"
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
