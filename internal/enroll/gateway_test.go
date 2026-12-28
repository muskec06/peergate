package enroll

import (
	"os/exec"
	"strings"
	"testing"

	"github.com/muskec06/peergate/internal/plan"
)

func TestGatewayScript(t *testing.T) {
	p, problems, err := plan.Load("../../examples/plan")
	if err != nil || plan.HasErrors(problems) {
		t.Fatal(problems, err)
	}
	const server = "https://netbird.example.com"
	script, err := GatewayScript(p, "konya", server)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"\n192.168.10.0/24 10.200.1.0/24\n", "\n192.168.20.0/24 -\n", "URL='" + server + "'", "OVERLAY='100.92.0.0/16'"} {
		if !strings.Contains(string(script), want) {
			t.Errorf("the script lacks %q", want)
		}
	}
	cmd := exec.Command("sh", "-n")
	cmd.Stdin = strings.NewReader(string(script))
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Errorf("sh -n: %v %s", err, out)
	}
	for name, tc := range map[string][2]string{
		"unknown site": {"izmir", server},
		"no server":    {"konya", ""},
		"no TLS":       {"konya", "http://netbird.example.com"},
		"quote":        {"konya", "https://x'$(reboot)'"},
		"path":         {"konya", server + "/api"},
	} {
		if _, err := GatewayScript(p, tc[0], tc[1]); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
}
