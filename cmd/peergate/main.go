// Command peergate is the operations CLI and server for a self-hosted NetBird network.
package main

import (
	"os"

	"github.com/muskec06/peergate/internal/cli"
)

func main() {
	os.Exit(cli.Run(os.Args[1:], os.Stdout, os.Stderr))
}
