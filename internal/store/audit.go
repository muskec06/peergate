package store

import (
	"context"
	"encoding/json"
	"time"

	"github.com/muskec06/peergate/internal/audit"
)

// WriteAudit appends an entry to the audit log. It implements audit.Sink.
func (s *Store) WriteAudit(ctx context.Context, e audit.Entry) error {
	_, err := s.db.ExecContext(ctx, `INSERT INTO audit (time, id, event, actor, server, action, method, path, request, object, error, unclear)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		e.Time.UnixMilli(), e.ID, e.Event, e.Actor, e.Server, e.Action, e.Method, e.Path, string(e.Request), e.Object, e.Error, e.Unclear)
	return err
}

// Audit returns up to limit entries, the newest first, that are older than the
// entry with the number before; 0 begins with the newest. The numbers are
// returned with the entries.
func (s *Store) Audit(ctx context.Context, before int64, limit int) ([]audit.Entry, []int64, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT seq, time, id, event, actor, server, action, method, path, request, object, error, unclear
		FROM audit WHERE ? = 0 OR seq < ? ORDER BY seq DESC LIMIT ?`, before, before, limit)
	if err != nil {
		return nil, nil, err
	}
	defer rows.Close()
	var entries []audit.Entry
	var numbers []int64
	for rows.Next() {
		var e audit.Entry
		var seq, ms int64
		var request string
		if err := rows.Scan(&seq, &ms, &e.ID, &e.Event, &e.Actor, &e.Server, &e.Action, &e.Method, &e.Path, &request, &e.Object, &e.Error, &e.Unclear); err != nil {
			return nil, nil, err
		}
		e.Time = time.UnixMilli(ms).UTC()
		if request != "" {
			e.Request = json.RawMessage(request)
		}
		entries, numbers = append(entries, e), append(numbers, seq)
	}
	return entries, numbers, rows.Err()
}
