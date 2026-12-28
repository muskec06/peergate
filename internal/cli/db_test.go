package cli

import (
	"errors"
	"path/filepath"
	"testing"
)

func TestDefaultDatabase(t *testing.T) {
	home := func() (string, error) { return "home", nil }
	none := func() (string, error) { return "", errors.New("no home") }
	own := filepath.Join("home", "peergate", "peergate.db")
	for _, tc := range []struct {
		uid  int
		dir  func() (string, error)
		want string
	}{{0, home, defaultDB}, {1000, home, own}, {-1, home, own}, {1000, none, defaultDB}} {
		if got := dbFor(tc.uid, tc.dir); got != tc.want {
			t.Errorf("user %d: %s, want %s", tc.uid, got, tc.want)
		}
	}
}
