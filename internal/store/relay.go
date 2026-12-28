package store

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/muskec06/peergate/internal/relay"
)

// SaveRelay adds what has gone over the relay since the last reading to the
// current day. It implements relay.Keeper.
func (s *Store) SaveRelay(ctx context.Context, now time.Time, r relay.Reading) error {
	return s.tx(ctx, func(tx *sql.Tx) error {
		var sent, received int64
		err := tx.QueryRowContext(ctx, "SELECT sent, received FROM relay_counter").Scan(&sent, &received)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		known := err == nil
		if _, err := tx.ExecContext(ctx, `INSERT INTO relay_counter (id, sent, received) VALUES (1, ?1, ?2)
			ON CONFLICT DO UPDATE SET sent = ?1, received = ?2`, r.Sent, r.Received); err != nil {
			return err
		}
		if !known {
			return nil // nobody knows on which days this was
		}
		// The relay counts from zero after a restart.
		if r.Sent < sent || r.Received < received {
			sent, received = 0, 0
		}
		_, err = tx.ExecContext(ctx, `INSERT INTO relay_traffic (day, sent, received) VALUES (?1, ?2, ?3)
			ON CONFLICT DO UPDATE SET sent = sent + ?2, received = received + ?3`, now.UTC().Format(time.DateOnly), r.Sent-sent, r.Received-received)
		return err
	})
}

// RelayMonths returns the traffic of the last months, the newest first.
func (s *Store) RelayMonths(ctx context.Context, limit int) ([]relay.Month, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT substr(day, 1, 7) AS month, sum(sent), sum(received) FROM relay_traffic
		GROUP BY month ORDER BY month DESC LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []relay.Month{}
	for rows.Next() {
		var m relay.Month
		if err := rows.Scan(&m.Month, &m.Sent, &m.Received); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}
