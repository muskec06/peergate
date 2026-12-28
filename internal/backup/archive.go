package backup

import (
	"archive/tar"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"filippo.io/age"
)

const (
	maxManifest = 1 << 20
	tempPattern = ".peergate-tmp-*"
)

// writeArchive writes the encrypted tar file and returns its size.
func writeArchive(path string, m Manifest, parts map[string]string, recipient age.Recipient) (int64, error) {
	removeLeftovers(filepath.Dir(path), tempPattern)
	return writeAtomic(path, func(w io.Writer) error {
		enc, err := age.Encrypt(w, recipient)
		if err != nil {
			return err
		}
		tw := tar.NewWriter(enc)
		data, err := json.MarshalIndent(m, "", "  ")
		if err != nil {
			return err
		}
		header := func(name string, size int64) error {
			return tw.WriteHeader(&tar.Header{Name: name, Size: size, Mode: 0o600, ModTime: m.Created})
		}
		if err := header(manifestName, int64(len(data))); err != nil {
			return err
		}
		if _, err := tw.Write(data); err != nil {
			return err
		}
		for _, p := range m.Parts {
			if err := header(p.Name, p.Size); err != nil {
				return err
			}
			f, err := os.Open(parts[p.Name])
			if err != nil {
				return err
			}
			_, err = io.Copy(tw, f)
			f.Close()
			if err != nil {
				return err
			}
		}
		return errors.Join(tw.Close(), enc.Close())
	})
}

// writeAtomic creates path with mode 0600, or leaves nothing behind.
func writeAtomic(path string, fill func(io.Writer) error) (int64, error) {
	f, err := os.CreateTemp(filepath.Dir(path), tempPattern)
	if err != nil {
		return 0, err
	}
	defer os.Remove(f.Name()) // fails after the rename, as it should
	defer f.Close()
	if err := fill(f); err != nil {
		return 0, err
	}
	st, err := f.Stat()
	if err != nil {
		return 0, err
	}
	if err := errors.Join(f.Sync(), f.Close()); err != nil {
		return 0, err
	}
	if err := os.Rename(f.Name(), path); err != nil {
		return 0, err
	}
	// Make the rename itself durable; not every file system supports this.
	if dir, err := os.Open(filepath.Dir(path)); err == nil {
		dir.Sync()
		dir.Close()
	}
	return st.Size(), nil
}

// Read decrypts a backup and checks every part against the manifest. visit, if
// not nil, gets each part in archive order; what it reads is only proven
// intact when Read returns without an error.
func Read(path string, key age.Identity, visit func(Manifest, Part, io.Reader) error) (Manifest, error) {
	var m Manifest
	f, err := os.Open(path)
	if err != nil {
		return m, err
	}
	defer f.Close()
	dec, err := age.Decrypt(f, key)
	if err != nil {
		var noMatch *age.NoIdentityMatchError
		if errors.As(err, &noMatch) {
			return m, errors.New("the key does not belong to this backup")
		}
		return m, fmt.Errorf("not a readable backup: %w", err)
	}
	tr := tar.NewReader(dec)
	h, err := tr.Next()
	if err != nil {
		return m, fmt.Errorf("damaged backup: %w", err)
	}
	if h.Name != manifestName || h.Size > maxManifest {
		return m, errors.New("damaged backup: no manifest")
	}
	if err := json.NewDecoder(tr).Decode(&m); err != nil {
		return m, fmt.Errorf("damaged backup: manifest: %w", err)
	}
	if m.Format != formatVersion {
		return m, fmt.Errorf("backup format %d is not supported by this version of peergate", m.Format)
	}
	for _, p := range m.Parts {
		h, err := tr.Next()
		if err != nil {
			return m, fmt.Errorf("damaged backup: %s: %w", p.Name, err)
		}
		if h.Name != p.Name || h.Size != p.Size {
			return m, fmt.Errorf("damaged backup: expected %s with %d bytes, found %s with %d", p.Name, p.Size, h.Name, h.Size)
		}
		sum := sha256.New()
		r := io.TeeReader(tr, sum)
		if visit != nil {
			if err := visit(m, p, r); err != nil {
				return m, fmt.Errorf("%s: %w", p.Name, err)
			}
		}
		if _, err := io.Copy(io.Discard, r); err != nil {
			return m, fmt.Errorf("damaged backup: %s: %w", p.Name, err)
		}
		if hex.EncodeToString(sum.Sum(nil)) != p.SHA256 {
			return m, fmt.Errorf("damaged backup: checksum of %s does not match", p.Name)
		}
	}
	if _, err := tr.Next(); err != io.EOF {
		return m, errors.New("damaged backup: unexpected data after the last part")
	}
	// Reach the end of the encrypted file, which proves that it is complete.
	if _, err := io.Copy(io.Discard, dec); err != nil {
		return m, fmt.Errorf("damaged backup: %w", err)
	}
	return m, nil
}
