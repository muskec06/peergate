package cli

import (
	"fmt"
	"io"
	"os"

	"github.com/muskec06/peergate/internal/enroll"
)

const gatewayUsage = `Usage:
  NB_MANAGEMENT_URL=https://<domain> peergate gateway script <dir> <site>

Writes a shell script for a site of the network plan in <dir> to standard output.
It makes a Linux machine the gateway of that site and has no secret in it. This
command connects to nothing.
`

func runGateway(args []string, stdout, stderr io.Writer) int {
	if len(args) > 0 && (args[0] == "-h" || args[0] == "--help") {
		fmt.Fprint(stdout, gatewayUsage)
		return 0
	}
	if len(args) != 3 || args[0] != "script" {
		fmt.Fprint(stderr, gatewayUsage)
		return 2
	}
	// Problems must not mix with the script.
	p := loadPlan(args[1], stderr, stderr)
	if p == nil {
		return 1
	}
	script, err := enroll.GatewayScript(p, args[2], os.Getenv("NB_MANAGEMENT_URL"))
	if err == nil {
		_, err = stdout.Write(script)
	}
	if err != nil {
		fmt.Fprintf(stderr, "peergate gateway: %v\n", err)
		return 1
	}
	return 0
}
