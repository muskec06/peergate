//go:build lab

// Package lab holds tests that need the local container lab (scripts/lab.sh up).
package lab

import (
	"context"
	"encoding/json"
	"net/netip"
	"os/exec"
	"strings"
	"testing"
	"time"
)

const (
	clientA = "peergate-lab-client-a-1"
	clientB = "peergate-lab-client-b-1"
)

type clientStatus struct {
	NetbirdIP string `json:"netbirdIp"`
	Peers     struct {
		Total     int `json:"total"`
		Connected int `json:"connected"`
	} `json:"peers"`
}

// dockerExec runs a command in a lab container and returns its stdout.
func dockerExec(t *testing.T, container string, args ...string) string {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "docker", append([]string{"exec", container}, args...)...)
	var stderr strings.Builder
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("%s: %s: %v (is the lab up? scripts/lab.sh up)\n%s%s",
			container, strings.Join(args, " "), err, out, stderr.String())
	}
	return string(out)
}

func status(t *testing.T, container string) clientStatus {
	t.Helper()
	var s clientStatus
	if err := json.Unmarshal([]byte(dockerExec(t, container, "netbird", "status", "--json")), &s); err != nil {
		t.Fatalf("%s: parse netbird status: %v", container, err)
	}
	return s
}

func overlayIP(t *testing.T, container string) string {
	t.Helper()
	raw := status(t, container).NetbirdIP
	// The client reports the address with its prefix length.
	addr, _, _ := strings.Cut(raw, "/")
	if _, err := netip.ParseAddr(addr); err != nil {
		t.Fatalf("%s: overlay address %q: %v", container, raw, err)
	}
	return addr
}

func TestPeersConnectAndPing(t *testing.T) {
	a, b := overlayIP(t, clientA), overlayIP(t, clientB)
	if a == b {
		t.Fatalf("both clients have overlay address %s", a)
	}
	// Ping first: NetBird connects peers lazily, so without recent traffic they
	// are idle, not connected. ping exits non-zero if no reply arrives.
	dockerExec(t, clientA, "ping", "-c", "5", "-W", "5", b)
	for _, c := range []string{clientA, clientB} {
		if s := status(t, c); s.Peers.Total != 1 || s.Peers.Connected != 1 {
			t.Errorf("%s: %d of %d peers connected, want 1 of 1", c, s.Peers.Connected, s.Peers.Total)
		}
	}
}
