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
	// Unfinished means that a restore into this directory has begun and not ended.
	// Its database may be empty, which NetBird would take for a new network.
	Unfinished bool `json:"unfinished,omitempty"`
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

// SaveActivation records the decision and tells Traefik. If it is interrupted, the
// server is passive in both cases. Only becoming active ends an unfinished restore.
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
	a := Activation{Active: active, Since: now.UTC().Truncate(time.Second)}
	if old, _, err := LoadActivation(dir); err == nil && !active {
		a.Unfinished = old.Unfinished
	}
	data, err := json.Marshal(a)
	if err != nil {
		return err
	}
	files[activationName] = append(data, '\n')
	first, second := activationName, routesName
	if active {
		first, second = second, first
	}
	if err := WriteFile(dir, first, files[first]); err != nil {
		return err
	}
	return WriteFile(dir, second, files[second])
}
