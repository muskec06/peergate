//go:build install

package lab

import (
	"archive/tar"
	"io"
	"os"
	"strings"
	"testing"

	"github.com/muskec06/peergate/internal/backup"
)

// TestInstalledBackup is run by scripts/install-test.sh with a backup of the
// deployment under test.
func TestInstalledBackup(t *testing.T) {
	key, err := backup.LoadKey(os.Getenv("INSTALL_BACKUP_KEY"))
	if err != nil {
		t.Fatal(err)
	}
	sizes := map[string]int64{}
	m, err := backup.Read(os.Getenv("INSTALL_BACKUP"), key, func(_ backup.Manifest, p backup.Part, r io.Reader) error {
		sizes[p.Name] = p.Size
		if !strings.HasSuffix(p.Name, ".tar") {
			return nil
		}
		for tr := tar.NewReader(r); ; {
			h, err := tr.Next()
			if err == io.EOF {
				return nil
			}
			if err != nil {
				return err
			}
			t.Logf("%s: %s, %d bytes", p.Name, h.Name, h.Size)
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("images %v, sizes %v", m.Images, sizes)
	for _, name := range []string{
		"databases/netbird.dump", "databases/netbird_idp.dump", "databases/netbird_activity.dump",
		"netbird_data.tar", "deployment/.env", "deployment/certs/privkey.pem",
	} {
		if sizes[name] == 0 {
			t.Errorf("%s is missing or empty", name)
		}
	}
	if len(m.Images) != 2 {
		t.Errorf("images: %v", m.Images)
	}
}
