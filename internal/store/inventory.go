package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"

	"github.com/muskec06/peergate/internal/inventory"
)

// historyAge is how long changes of a connection are kept.
const historyAge = 90 * 24 * time.Hour

// SaveSnapshot replaces the last state and adds what has changed to the history
// of connections. It implements inventory.Keeper.
func (s *Store) SaveSnapshot(ctx context.Context, snapshot *inventory.Snapshot) error {
	data, err := json.Marshal(snapshot)
	if err != nil {
		return err
	}
	return s.tx(ctx, func(tx *sql.Tx) error {
		before, err := loadSnapshot(ctx, tx)
		if err != nil {
			return err
		}
		was := map[string]bool{}
		if before != nil {
			for _, d := range before.Devices {
				was[d.ID] = d.Connected
			}
		}
		now := snapshot.Time.Unix()
		for _, d := range snapshot.Devices {
			connected, known := was[d.ID]
			if known && connected == d.Connected {
				continue
			}
			if _, err := tx.ExecContext(ctx, "INSERT INTO connections (device, time, connected) VALUES (?, ?, ?) ON CONFLICT DO UPDATE SET connected = excluded.connected",
				d.ID, now, d.Connected); err != nil {
				return err
			}
		}
		// The newest change of a device stays: it says since when it is so.
		if _, err := tx.ExecContext(ctx, `DELETE FROM connections WHERE time < ? AND EXISTS (
			SELECT 1 FROM connections newer WHERE newer.device = connections.device AND newer.time > connections.time)`,
			now-int64(historyAge/time.Second)); err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, "INSERT INTO snapshot (id, data) VALUES (1, ?) ON CONFLICT DO UPDATE SET data = excluded.data", string(data))
		return err
	})
}

// LoadSnapshot returns the last state, or nil. It implements inventory.Keeper.
func (s *Store) LoadSnapshot(ctx context.Context) (*inventory.Snapshot, error) {
	return loadSnapshot(ctx, s.db)
}

func loadSnapshot(ctx context.Context, db interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}) (*inventory.Snapshot, error) {
	var data []byte
	err := db.QueryRowContext(ctx, "SELECT data FROM snapshot").Scan(&data)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	out := new(inventory.Snapshot)
	return out, json.Unmarshal(data, out)
}

// ConnectionChange is a time at which a device was connected or lost.
type ConnectionChange struct {
	Time      time.Time `json:"time"`
	Connected bool      `json:"connected"`
}

// Connections returns the history of a device, the newest change first.
func (s *Store) Connections(ctx context.Context, device string, limit int) ([]ConnectionChange, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT time, connected FROM connections WHERE device = ? ORDER BY time DESC LIMIT ?", device, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ConnectionChange{}
	for rows.Next() {
		var c ConnectionChange
		var t int64
		if err := rows.Scan(&t, &c.Connected); err != nil {
			return nil, err
		}
		c.Time = time.Unix(t, 0).UTC()
		out = append(out, c)
	}
	return out, rows.Err()
}
