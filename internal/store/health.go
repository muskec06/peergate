package store

import (
	"context"
	"database/sql"
	"slices"
	"time"

	"github.com/muskec06/peergate/internal/health"
)

const problemColumns = "id, source, code, object, name, severity, detail, since, closed"

// problemAge is how long closed problems are kept.
const problemAge = 90 * 24 * time.Hour

// SaveFindings implements health.Keeper.
func (s *Store) SaveFindings(ctx context.Context, now time.Time, delay time.Duration, looked []health.Source, found []health.Finding) error {
	type key struct {
		source       health.Source
		code, object string
	}
	type state struct {
		id, since int64
		open      bool
		gone      sql.NullInt64
	}
	return s.tx(ctx, func(tx *sql.Tx) error {
		rows, err := tx.QueryContext(ctx, "SELECT id, source, code, object, since, open, gone FROM problems WHERE closed IS NULL")
		if err != nil {
			return err
		}
		defer rows.Close()
		known := map[key]state{}
		for rows.Next() {
			var k key
			var p state
			if err := rows.Scan(&p.id, &k.source, &k.code, &k.object, &p.since, &p.open, &p.gone); err != nil {
				return err
			}
			if slices.Contains(looked, k.source) {
				known[k] = p
			}
		}
		if err := rows.Err(); err != nil {
			return err
		}
		lasted := func(since int64) bool { return now.Sub(time.Unix(since, 0)) >= delay }
		for _, f := range found {
			k := key{f.Source, f.Code, f.Object}
			p, ok := known[k]
			delete(known, k)
			if ok {
				_, err = tx.ExecContext(ctx, "UPDATE problems SET name = ?, severity = ?, detail = ?, open = ?, gone = NULL WHERE id = ?",
					f.Name, f.Severity, f.Detail, p.open || lasted(p.since), p.id)
			} else {
				_, err = tx.ExecContext(ctx, "INSERT INTO problems (source, code, object, name, severity, detail, since, open) VALUES (?, ?, ?, ?, ?, ?, ?, ?)",
					f.Source, f.Code, f.Object, f.Name, f.Severity, f.Detail, now.Unix(), delay <= 0)
			}
			if err != nil {
				return err
			}
		}
		for _, p := range known {
			switch {
			case !p.open: // it was too short to be a problem
				_, err = tx.ExecContext(ctx, "DELETE FROM problems WHERE id = ?", p.id)
			case !p.gone.Valid && delay > 0:
				_, err = tx.ExecContext(ctx, "UPDATE problems SET gone = ? WHERE id = ?", now.Unix(), p.id)
			case !p.gone.Valid || lasted(p.gone.Int64):
				_, err = tx.ExecContext(ctx, "UPDATE problems SET closed = coalesce(gone, ?) WHERE id = ?", now.Unix(), p.id)
			}
			if err != nil {
				return err
			}
		}
		_, err = tx.ExecContext(ctx, "DELETE FROM problems WHERE closed < ?", now.Add(-problemAge).Unix())
		return err
	})
}

// Problems returns the open problems, critical ones first, or up to limit closed
// ones, the last one first.
func (s *Store) Problems(ctx context.Context, open bool, limit int) ([]health.Problem, error) {
	query := "SELECT " + problemColumns + " FROM problems WHERE closed IS NULL AND open ORDER BY severity, since DESC, id DESC LIMIT ?"
	if !open {
		query = "SELECT " + problemColumns + " FROM problems WHERE closed IS NOT NULL ORDER BY closed DESC, id DESC LIMIT ?"
	}
	rows, err := s.db.QueryContext(ctx, query, limit)
	if err != nil {
		return nil, err
	}
	return scanProblems(rows)
}

func scanProblems(rows *sql.Rows) ([]health.Problem, error) {
	defer rows.Close()
	out := []health.Problem{}
	for rows.Next() {
		var p health.Problem
		var since int64
		var closed sql.NullInt64
		if err := rows.Scan(&p.ID, &p.Source, &p.Code, &p.Object, &p.Name, &p.Severity, &p.Detail, &since, &closed); err != nil {
			return nil, err
		}
		p.Since = time.Unix(since, 0).UTC()
		if closed.Valid {
			t := time.Unix(closed.Int64, 0).UTC()
			p.Closed = &t
		}
		out = append(out, p)
	}
	return out, rows.Err()
}
