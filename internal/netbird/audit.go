package netbird

import (
	"context"
	"encoding/json"
	"errors"
)

// ErrNoAuditor is returned by state-changing methods of a client without an Auditor.
var ErrNoAuditor = errors.New("netbird: client has no auditor and is read-only")

// Change describes a state-changing call before it is sent.
type Change struct {
	Action  string          // for example "group.create"
	Method  string          // HTTP method
	Path    string          // request path; holds the target ID for updates and deletes
	Request json.RawMessage // request body, nil for deletes; never holds credentials
}

// Result is the outcome of a Change.
type Result struct {
	ID string // ID of the created or updated object, if the call succeeded
	// Err is the error the caller gets. Unless it is an *APIError, NetBird may
	// still have applied the change.
	Err error
}

// Auditor records state-changing calls.
type Auditor interface {
	// Begin is called before a change is sent. If it returns an error the change
	// is not sent. Otherwise done is called exactly once with the outcome, even
	// when ctx has been cancelled in the meantime.
	Begin(ctx context.Context, change Change) (done func(Result), err error)
}

type identified interface{ objectID() string }
