// Package store keeps peergate's own state in one SQLite file: console users,
// sessions and the audit log. What NetBird knows stays in NetBird.
package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"time"

	_ "modernc.org/sqlite" // driver "sqlite", without cgo
)

// ErrNotFound is returned if there is no such row.
var ErrNotFound = errors.New("not found")

// Store is an open database. It is safe for concurrent use.
type Store struct {
	db  *sql.DB
	now func() time.Time
}

// migrations bring the schema from version i to i+1. Never change one that was
// released; add another.
var migrations = []string{
	`CREATE TABLE users (
		id       INTEGER PRIMARY KEY,
		name     TEXT NOT NULL UNIQUE,
		password TEXT NOT NULL,
		role     TEXT NOT NULL CHECK (role IN ('viewer', 'operator')),
		disabled INTEGER NOT NULL DEFAULT 0,
		created  INTEGER NOT NULL
	) STRICT;
	CREATE TABLE sessions (
		hash    BLOB PRIMARY KEY,
		user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
		created INTEGER NOT NULL,
		used    INTEGER NOT NULL
	) STRICT, WITHOUT ROWID;
	CREATE INDEX sessions_user ON sessions(user_id);
	CREATE TABLE audit (
		seq     INTEGER PRIMARY KEY AUTOINCREMENT,
		time    INTEGER NOT NULL,
		id      TEXT NOT NULL,
		event   TEXT NOT NULL,
		actor   TEXT NOT NULL,
		server  TEXT NOT NULL,
		action  TEXT NOT NULL,
		method  TEXT NOT NULL,
		path    TEXT NOT NULL,
		request TEXT NOT NULL,
		object  TEXT NOT NULL,
		error   TEXT NOT NULL,
		unclear INTEGER NOT NULL
	) STRICT;
	CREATE INDEX audit_time ON audit(time);
	CREATE TRIGGER audit_no_update BEFORE UPDATE ON audit BEGIN SELECT RAISE(ABORT, 'the audit log cannot be changed'); END;
	CREATE TRIGGER audit_no_delete BEFORE DELETE ON audit BEGIN SELECT RAISE(ABORT, 'the audit log cannot be changed'); END;`,

	`CREATE TABLE snapshot (
		id   INTEGER PRIMARY KEY CHECK (id = 1),
		data TEXT NOT NULL
	) STRICT;
	-- One row for each time a device was connected or lost.
	CREATE TABLE connections (
		device    TEXT NOT NULL,
		time      INTEGER NOT NULL,
		connected INTEGER NOT NULL,
		PRIMARY KEY (device, time)
	) STRICT, WITHOUT ROWID;
	CREATE INDEX connections_time ON connections(time);`,

	`CREATE TABLE problems (
		id       INTEGER PRIMARY KEY AUTOINCREMENT,
		source   TEXT NOT NULL,
		code     TEXT NOT NULL,
		object   TEXT NOT NULL,
		name     TEXT NOT NULL,
		severity TEXT NOT NULL,
		detail   TEXT NOT NULL,
		since    INTEGER NOT NULL,
		open     INTEGER NOT NULL, -- it has lasted long enough
		gone     INTEGER,          -- since when it is not seen any more
		closed   INTEGER
	) STRICT;
	CREATE UNIQUE INDEX problems_now ON problems(source, code, object) WHERE closed IS NULL;
	CREATE INDEX problems_closed ON problems(closed) WHERE closed IS NOT NULL;`,

	`CREATE TABLE relay_counter ( -- the last reading
		id       INTEGER PRIMARY KEY CHECK (id = 1),
		sent     INTEGER NOT NULL,
		received INTEGER NOT NULL
	) STRICT;
	CREATE TABLE relay_traffic (
		day      TEXT PRIMARY KEY, -- in UTC
		sent     INTEGER NOT NULL,
		received INTEGER NOT NULL
	) STRICT, WITHOUT ROWID;`,

	`CREATE TABLE alerts ( -- what a channel was told
		channel TEXT NOT NULL,
		problem INTEGER NOT NULL REFERENCES problems(id) ON DELETE CASCADE,
		told    INTEGER NOT NULL, -- when, for the last time
		ended   INTEGER NOT NULL, -- it knows that the problem is over
		PRIMARY KEY (channel, problem)
	) STRICT, WITHOUT ROWID;
	CREATE INDEX alerts_problem ON alerts(problem);`,

	// When the password was typed for the last time.
	`ALTER TABLE sessions ADD COLUMN confirmed INTEGER NOT NULL DEFAULT 0;`,

	// What was told: a warning that became critical is told again.
	`ALTER TABLE alerts ADD COLUMN severity TEXT NOT NULL DEFAULT '';`,
}

// Open opens the database, creates it if needed and updates its schema.
func Open(ctx context.Context, path string) (*Store, error) {
	// A new server has no directory for it yet.
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, err
	}
	// SQLite would create the file readable for others.
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, err
	}
	info, err := f.Stat()
	if err := errors.Join(err, f.Close()); err != nil {
		return nil, err
	}
	// A copy that was brought here may have another mode.
	if info.Mode().Perm()&0o077 != 0 {
		return nil, fmt.Errorf("%s can be read by others; run: chmod 600 %s", path, path)
	}
	options := url.Values{
		// synchronous(FULL): an audit entry is on the disk before the change is sent.
		"_pragma": {"busy_timeout(5000)", "journal_mode(WAL)", "synchronous(FULL)", "foreign_keys(ON)"},
		"_txlock": {"immediate"},
	}
	db, err := sql.Open("sqlite", (&url.URL{Scheme: "file", Opaque: url.PathEscape(path), RawQuery: options.Encode()}).String())
	if err != nil {
		return nil, err
	}
	s := &Store{db: db, now: time.Now}
	if err := s.migrate(ctx); err != nil {
		db.Close()
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return s, nil
}

// Close closes the database.
func (s *Store) Close() error { return s.db.Close() }

func (s *Store) migrate(ctx context.Context) error {
	return s.tx(ctx, func(tx *sql.Tx) error {
		var version int
		if err := tx.QueryRowContext(ctx, "PRAGMA user_version").Scan(&version); err != nil {
			return err
		}
		if version > len(migrations) {
			return fmt.Errorf("the database has schema %d, this peergate knows only %d; use the newer peergate", version, len(migrations))
		}
		for i := version; i < len(migrations); i++ {
			if _, err := tx.ExecContext(ctx, migrations[i]); err != nil {
				return fmt.Errorf("schema %d: %w", i+1, err)
			}
		}
		_, err := tx.ExecContext(ctx, fmt.Sprintf("PRAGMA user_version = %d", len(migrations)))
		return err
	})
}

func (s *Store) tx(ctx context.Context, f func(*sql.Tx) error) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := f(tx); err != nil {
		return err
	}
	return tx.Commit()
}
