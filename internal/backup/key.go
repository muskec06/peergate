package backup

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"time"

	"filippo.io/age"
)

// NewKey writes a new private key to path, which must not exist, and returns
// the public key. The format is the one of the age tool.
func NewKey(path string) (string, error) {
	key, err := age.GenerateX25519Identity()
	if err != nil {
		return "", err
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if errors.Is(err, fs.ErrExist) {
		return "", fmt.Errorf("%s exists; a key is never overwritten", path)
	}
	if err != nil {
		return "", err
	}
	_, err = fmt.Fprintf(f, "# created: %s\n# public key: %s\n%s\n", time.Now().UTC().Format(time.RFC3339), key.Recipient(), key)
	if err := errors.Join(err, f.Sync(), f.Close()); err != nil {
		os.Remove(path)
		return "", err
	}
	return key.Recipient().String(), nil
}

// LoadKey reads a private key file. Errors never hold its content.
func LoadKey(path string) (age.Identity, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	keys, err := age.ParseIdentities(f)
	if err != nil || len(keys) != 1 {
		return nil, fmt.Errorf("%s must hold exactly one private key (AGE-SECRET-KEY-1...)", path)
	}
	return keys[0], nil
}
