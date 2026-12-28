package deploy

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"time"
)

// Activation is the decision of a human whether the server of a deployment
// directory is the active one, which runs NetBird.
type Activation struct {
	Active bool      `json:"active"`
	Since  time.Time `json:"since,omitzero"`
}

const activationName = "activation.json"

// LoadActivation reads the decision. Without one (decided is false) a primary
// is active and a standby is not.
func LoadActivation(dir string) (a Activation, decided bool, err error) {
	data, err := os.ReadFile(filepath.Join(dir, activationName))
	if errors.Is(err, fs.ErrNotExist) {
		info, err := Load(dir)
		return Activation{Active: info.Role == Primary}, false, err
	}
	if err == nil {
		err = json.Unmarshal(data, &a)
	}
	if err != nil {
		return a, true, fmt.Errorf("%s: %w", activationName, err)
	}
	return a, true, nil
}

// SaveActivation records the decision and tells Traefik.
func SaveActivation(dir string, active bool, now time.Time) error {
	info, err := Load(dir)
	if err != nil {
		return err
	}
	// The routes depend on these options only.
	files, err := render(Options{Role: info.Role, Domain: info.Domain, TLS: info.TLS, Relays: info.Relays}, active)
	if err != nil {
		return err
	}
	if err := WriteFile(dir, routesName, files[routesName]); err != nil {
		return err
	}
	data, err := json.Marshal(Activation{active, now.UTC().Truncate(time.Second)})
	if err != nil {
		return err
	}
	return writeFile(filepath.Join(dir, activationName), append(data, '\n'), 0o644)
}
