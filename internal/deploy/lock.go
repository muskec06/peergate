package deploy

import (
	"context"
	"errors"
	"fmt"
	"time"
)

// lockTimeout is longer than a start or stop takes, and shorter than a person waits.
const lockTimeout = time.Minute

// Lock keeps apart the commands that start, stop or replace the deployment in dir.
// Each of them looks first and acts seconds later; what it saw must still be true.
func Lock(ctx context.Context, dir string) (unlock func(), err error) {
	ctx, cancel := context.WithTimeoutCause(ctx, lockTimeout, errors.New("it did not end within a minute"))
	defer cancel()
	for {
		unlock, ok, err := TryLock(dir)
		if ok || err != nil {
			return unlock, err
		}
		select {
		case <-ctx.Done():
			return nil, fmt.Errorf("another peergate command works on %s: %w", dir, context.Cause(ctx))
		case <-time.After(200 * time.Millisecond):
		}
	}
}
