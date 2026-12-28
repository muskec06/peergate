// Package audit keeps the log of all changes that peergate makes in NetBird.
package audit

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"sync"
	"time"

	"github.com/muskec06/peergate/internal/netbird"
)

// Entry is a line of the log. A change has two with the same ID: one before it
// is sent and one with the outcome. If the second is missing, peergate was
// interrupted and the change may or may not have happened.
type Entry struct {
	Time    time.Time       `json:"time"` // UTC
	ID      string          `json:"id"`
	Event   string          `json:"event"` // begin, done or failed
	Actor   string          `json:"actor"`
	Server  string          `json:"server"`
	Action  string          `json:"action"`
	Method  string          `json:"method,omitempty"`
	Path    string          `json:"path,omitempty"`
	Request json.RawMessage `json:"request,omitempty"`
	Object  string          `json:"object,omitempty"` // ID in NetBird, for done
	Error   string          `json:"error,omitempty"`
	// Unclear tells that NetBird may have applied a failed change.
	Unclear bool `json:"unclear,omitempty"`
}

// Entry.Event values.
const (
	eventBegin  = "begin"
	eventDone   = "done"
	eventFailed = "failed"
)

// Sink stores entries. When WriteAudit returns, the entry is on the disk.
type Sink interface {
	WriteAudit(ctx context.Context, e Entry) error
}

// Log writes the changes of one actor on one NetBird server to a sink. It
// implements netbird.Auditor.
type Log struct {
	Sink          Sink
	Actor, Server string
}

// Begin implements netbird.Auditor.
func (l *Log) Begin(ctx context.Context, c netbird.Change) (func(netbird.Result), error) {
	e := Entry{
		Time: time.Now().UTC(), ID: rand.Text(), Event: eventBegin, Actor: l.Actor, Server: l.Server,
		Action: c.Action, Method: c.Method, Path: c.Path, Request: c.Request,
	}
	if err := l.Sink.WriteAudit(ctx, e); err != nil {
		return nil, err
	}
	return func(r netbird.Result) {
		end := Entry{Time: time.Now().UTC(), ID: e.ID, Event: eventDone, Actor: e.Actor, Server: e.Server, Action: e.Action, Object: r.ID}
		if r.Err != nil {
			end.Event, end.Error = eventFailed, r.Err.Error()
			var answer *netbird.APIError
			end.Unclear = !errors.As(r.Err, &answer)
		}
		// Also when the caller has given up.
		if err := l.Sink.WriteAudit(context.WithoutCancel(ctx), end); err != nil {
			// The change has happened; the begin entry is on the disk.
			fmt.Fprintf(os.Stderr, "peergate: audit log: %v\n", err)
		}
	}, nil
}

// Record writes something that happened in peergate itself, such as a login.
// failure is empty if it succeeded.
func Record(ctx context.Context, s Sink, actor, action, object, failure string) error {
	e := Entry{Time: time.Now().UTC(), ID: rand.Text(), Event: eventDone, Actor: actor, Action: action, Object: object, Error: failure}
	if failure != "" {
		e.Event = eventFailed
	}
	return s.WriteAudit(ctx, e)
}

// File is a Sink with one JSON object per line.
type File struct {
	mu sync.Mutex
	f  *os.File
}

// Open opens a file for appending and creates it if needed.
func Open(path string) (*File, error) {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return nil, err
	}
	return &File{f: f}, nil
}

// Close closes the file.
func (f *File) Close() error { return f.f.Close() }

// WriteAudit implements Sink.
func (f *File) WriteAudit(_ context.Context, e Entry) error {
	line, err := json.Marshal(e)
	if err != nil {
		return err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if _, err := f.f.Write(append(line, '\n')); err != nil {
		return err
	}
	return f.f.Sync()
}
