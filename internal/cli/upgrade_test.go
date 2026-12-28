package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/muskec06/peergate/internal/backup"
	"github.com/muskec06/peergate/internal/deploy"
)

func TestUpgradeNeedsBackup(t *testing.T) {
	now := time.Date(2027, 1, 15, 3, 0, 0, 0, time.UTC)
	dir := t.TempDir()
	if _, err := deploy.Init(deploy.Options{Role: deploy.Primary, Domain: "netbird.example.com", Dir: dir, TLS: deploy.TLSFiles}); err != nil {
		t.Fatal(err)
	}
	compose := filepath.Join(dir, "docker-compose.yml")
	data, err := os.ReadFile(compose)
	if err != nil {
		t.Fatal(err)
	}
	old := bytes.Replace(data, []byte("netbird-server:"+deploy.NetBirdVersion()), []byte("netbird-server:0.1.0"), 1)
	if err := os.WriteFile(compose, old, 0o600); err != nil {
		t.Fatal(err)
	}
	try := func(code int, text string, args ...string) {
		t.Helper()
		var out, errOut bytes.Buffer
		if got := upgrade(append([]string{"--dir", dir}, args...), now, &out, &errOut); got != code || !strings.Contains(out.String()+errOut.String(), text) {
			t.Errorf("%v: code %d, %s%s", args, got, out.String(), errOut.String())
		}
	}
	state := func(age time.Duration, problem string) {
		t.Helper()
		b, _ := json.Marshal(backup.State{LastSuccess: now.Add(-age), Error: problem})
		if err := os.WriteFile(filepath.Join(dir, "backup-state.json"), b, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	try(1, "no good backup", "--confirm")
	state(2*time.Hour, "")
	try(1, "no good backup", "--confirm")
	state(time.Minute, "disk full")
	try(1, "no good backup", "--confirm")
	state(time.Minute, "")
	try(0, "Nothing was changed")
	if got, _ := os.ReadFile(compose); !bytes.Equal(got, old) {
		t.Error("changed without --confirm")
	}
	try(0, "0.1.0 -> "+deploy.NetBirdVersion(), "--confirm")
	try(0, "up to date")
}
