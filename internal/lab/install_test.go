//go:build install

package lab

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/muskec06/peergate/internal/netbird"
)

type noAudit struct{}

func (noAudit) Begin(context.Context, netbird.Change) (func(netbird.Result), error) {
	return func(netbird.Result) {}, nil
}

// TestInstalledAPI is run by scripts/install-test.sh against a deployment made
// by "peergate init", through its reverse proxy.
func TestInstalledAPI(t *testing.T) {
	c, err := netbird.New(netbird.Config{
		BaseURL: os.Getenv("INSTALL_API_URL"), Token: os.Getenv("INSTALL_API_TOKEN"), Auditor: noAudit{},
	})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()

	peers, err := c.ListPeers(ctx)
	if err != nil {
		t.Fatal(err)
	}
	connected := 0
	for _, p := range peers {
		if p.Connected {
			connected++
		}
	}
	if len(peers) != 2 || connected != 2 {
		t.Errorf("%d peers, %d connected, want 2 and 2", len(peers), connected)
	}
	group, err := c.CreateGroup(ctx, netbird.GroupRequest{Name: "install-test"})
	if err != nil {
		t.Fatal(err)
	}
	if err := c.DeleteGroup(ctx, group.ID); err != nil {
		t.Error(err)
	}
}
