package cli

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/muskec06/peergate/internal/alert"
)

const alertUsage = `Usage:
  peergate alert test <file>  send a test message over every channel in the file

The file is the one of "peergate serve --alerts"; see docs/alerts.md.
`

func runAlert(args []string, stdout, stderr io.Writer) int {
	if len(args) > 0 && (args[0] == "-h" || args[0] == "--help") {
		fmt.Fprint(stdout, alertUsage)
		return 0
	}
	if len(args) != 2 || args[0] != "test" {
		fmt.Fprint(stderr, alertUsage)
		return 2
	}
	sender, err := alert.Load(args[1], readSecret, slog.New(slog.DiscardHandler))
	if err != nil {
		fmt.Fprintf(stderr, "peergate alert: %v\n", err)
		return 1
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	code := 0
	for _, c := range sender.Channels {
		sending, cancel := context.WithTimeout(ctx, 30*time.Second)
		err := c.Send(sending, alert.Message{Time: time.Now().UTC(), Test: true})
		cancel()
		if err != nil {
			fmt.Fprintf(stderr, "%s: %v\n", c.Name(), err)
			code = 1
			continue
		}
		fmt.Fprintf(stdout, "%s: sent\n", c.Name())
	}
	return code
}
