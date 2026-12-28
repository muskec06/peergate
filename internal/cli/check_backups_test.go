package cli

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/muskec06/peergate/internal/deploy"
	"github.com/muskec06/peergate/internal/hostcheck"
	"github.com/muskec06/peergate/internal/readiness"
)

func TestCheckBackups(t *testing.T) {
	const pass, warn, fail = hostcheck.Pass, hostcheck.Warn, hostcheck.Fail
	now := time.Date(2027, 1, 15, 12, 0, 0, 0, time.UTC)
	cases := map[string]struct {
		files        map[string]int // time in the name to size
		state        string
		newest, last hostcheck.Level
	}{
		"good":       {map[string]int{"20270115T060000Z": 90, "20270115T000000Z": 100}, `{"finished":"2027-01-15T06:00:05Z"}`, pass, pass},
		"old":        {map[string]int{"20270114T060000Z": 100}, `{"finished":"2027-01-14T06:00:05Z"}`, fail, pass},
		"none":       {nil, "", fail, warn},
		"shrunk":     {map[string]int{"20270115T060000Z": 40, "20270115T000000Z": 100}, `{}`, warn, pass},
		"failed run": {map[string]int{"20270115T060000Z": 100}, `{"error":"no space"}`, pass, fail},
	}
	for name, tc := range cases {
		dir, out := t.TempDir(), t.TempDir()
		_, err := deploy.Init(deploy.Options{Role: deploy.Primary, Domain: "nb.example.com", Dir: dir, TLS: deploy.TLSFiles})
		if err != nil {
			t.Fatal(err)
		}
		for at, size := range tc.files {
			if err := os.WriteFile(filepath.Join(out, "peergate-backup-nb.example.com-"+at+".tar.age"), make([]byte, size), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		if tc.state != "" {
			if err := os.WriteFile(filepath.Join(dir, "backup-state.json"), []byte(tc.state), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		r := checkBackups(dir, out, readiness.BackupAge, now)
		if len(r) != 2 || r[0].Level != tc.newest || r[1].Level != tc.last {
			t.Errorf("%s: %+v", name, r)
		}
	}
	if code, _, _ := run("check", "backups"); code != 2 {
		t.Errorf("no arguments: code=%d", code)
	}
	if code, _, _ := run("backup", "pull"); code != 2 {
		t.Errorf("pull without arguments: code=%d", code)
	}
	if code, _, _ := run("backup", "serve"); code != 2 {
		t.Errorf("serve without arguments: code=%d", code)
	}
}
