package store

import (
	"context"
	"database/sql"
	"time"

	"github.com/muskec06/peergate/internal/alert"
	"github.com/muskec06/peergate/internal/health"
)

// PendingAlerts implements alert.Keeper.
func (s *Store) PendingAlerts(ctx context.Context, channel string, remind time.Time) (opened, closed, reminded []health.Problem, err error) {
	for _, q := range []struct {
		out   *[]health.Problem
		where string
		args  []any
	}{
		{&opened, `closed IS NULL AND open AND NOT EXISTS (SELECT 1 FROM alerts WHERE problem = problems.id AND channel = ?)`, []any{channel}},
		{&closed, `closed IS NOT NULL AND EXISTS (SELECT 1 FROM alerts WHERE problem = problems.id AND channel = ? AND NOT ended)`, []any{channel}},
		{&reminded, `closed IS NULL AND severity = ? AND EXISTS (SELECT 1 FROM alerts WHERE problem = problems.id AND channel = ? AND (told < ? OR alerts.severity <> problems.severity))`,
			[]any{health.Critical, channel, remind.Unix()}},
	} {
		rows, err := s.db.QueryContext(ctx, "SELECT "+problemColumns+" FROM problems WHERE "+q.where+" ORDER BY severity, since, id", q.args...)
		if err != nil {
			return nil, nil, nil, err
		}
		if *q.out, err = scanProblems(rows); err != nil {
			return nil, nil, nil, err
		}
	}
	return opened, closed, reminded, nil
}

// AlertsSent implements alert.Keeper.
func (s *Store) AlertsSent(ctx context.Context, channel string, m alert.Message) error {
	return s.tx(ctx, func(tx *sql.Tx) error {
		for _, list := range [][]health.Problem{m.Opened, m.Reminded, m.Closed} {
			for _, p := range list {
				if _, err := tx.ExecContext(ctx, `INSERT INTO alerts (channel, problem, told, ended, severity) VALUES (?1, ?2, ?3, ?4, ?5)
					ON CONFLICT DO UPDATE SET told = ?3, ended = ?4, severity = ?5`, channel, p.ID, m.Time.Unix(), p.Closed != nil, p.Severity); err != nil {
					return err
				}
			}
		}
		return nil
	})
}
