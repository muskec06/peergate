package store

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"database/sql"
	"encoding/base64"
	"errors"
	"fmt"
	"regexp"
	"time"
	"unicode/utf8"

	"golang.org/x/crypto/argon2"
)

// Role says what a user may do in the console.
type Role string

const (
	Viewer   Role = "viewer"   // sees everything
	Operator Role = "operator" // also changes things
)

// User is somebody who can log in to the console.
type User struct {
	ID       int64
	Name     string
	Role     Role
	Disabled bool
	Created  time.Time
}

// A session ends after this time without use, and at the latest after maxAge.
const (
	sessionIdle   = 12 * time.Hour
	sessionMaxAge = 7 * 24 * time.Hour
	// lastUse is written at most this often.
	sessionTouch = 5 * time.Minute
)

const minPassword = 12

var userName = regexp.MustCompile(`^[a-z0-9][a-z0-9._@-]{0,63}$`)

// ErrLogin is returned for a wrong name or password and for a disabled user.
// It does not say which.
var ErrLogin = errors.New("wrong name or password")

// Parameters of argon2id, as recommended by OWASP. They are stored with each
// hash, so they can be raised later.
const (
	argonMemory  = 19 * 1024 // KiB
	argonTime    = 2
	argonThreads = 1
)

// hashing limits how many passwords are hashed at the same time, and so the
// memory that logins can use.
var hashing = make(chan struct{}, 4)

func derive(password string, salt []byte, time, memory uint32, threads uint8) []byte {
	hashing <- struct{}{}
	defer func() { <-hashing }()
	return argon2.IDKey([]byte(password), salt, time, memory, threads, 32)
}

func hashPassword(password string) string {
	salt := make([]byte, 16)
	rand.Read(salt)
	hash := derive(password, salt, argonTime, argonMemory, argonThreads)
	enc := base64.RawStdEncoding.EncodeToString
	return fmt.Sprintf("argon2id:%d:%d:%d:%s:%s", argonMemory, argonTime, argonThreads, enc(salt), enc(hash))
}

var hashFormat = regexp.MustCompile(`^argon2id:(\d+):(\d+):(\d+):([^:]+):([^:]+)$`)

func checkPassword(password, stored string) bool {
	m := hashFormat.FindStringSubmatch(stored)
	if m == nil {
		return false
	}
	var memory, time uint32
	var threads uint8
	if _, err := fmt.Sscan(m[1]+" "+m[2]+" "+m[3], &memory, &time, &threads); err != nil {
		return false
	}
	salt, err1 := base64.RawStdEncoding.DecodeString(m[4])
	hash, err2 := base64.RawStdEncoding.DecodeString(m[5])
	if err1 != nil || err2 != nil {
		return false
	}
	return subtle.ConstantTimeCompare(derive(password, salt, time, memory, threads), hash) == 1
}

func validPassword(password string) error {
	if utf8.RuneCountInString(password) < minPassword || len(password) > 1024 {
		return fmt.Errorf("a password needs at least %d characters", minPassword)
	}
	return nil
}

// AddUser creates a user.
func (s *Store) AddUser(ctx context.Context, name, password string, role Role) error {
	if !userName.MatchString(name) {
		return errors.New("a user name has 1 to 64 lower-case letters, digits and . _ @ -")
	}
	if role != Viewer && role != Operator {
		return fmt.Errorf("the role is %s or %s", Viewer, Operator)
	}
	if err := validPassword(password); err != nil {
		return err
	}
	res, err := s.db.ExecContext(ctx, "INSERT INTO users (name, password, role, created) VALUES (?, ?, ?, ?) ON CONFLICT (name) DO NOTHING",
		name, hashPassword(password), string(role), s.now().Unix())
	if err != nil {
		return err
	}
	if n, err := res.RowsAffected(); err != nil || n == 0 {
		return errors.Join(fmt.Errorf("user %s exists already", name), err)
	}
	return nil
}

// SetPassword changes a password and ends all sessions of the user.
func (s *Store) SetPassword(ctx context.Context, name, password string) error {
	if err := validPassword(password); err != nil {
		return err
	}
	return s.changeUser(ctx, name, "UPDATE users SET password = ? WHERE name = ?", hashPassword(password), name)
}

// SetDisabled locks a user out, at once, or lets them in again.
func (s *Store) SetDisabled(ctx context.Context, name string, disabled bool) error {
	return s.changeUser(ctx, name, "UPDATE users SET disabled = ? WHERE name = ?", disabled, name)
}

func (s *Store) changeUser(ctx context.Context, name, query string, args ...any) error {
	return s.tx(ctx, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx, query, args...)
		if err != nil {
			return err
		}
		if n, err := res.RowsAffected(); err != nil || n == 0 {
			return errors.Join(fmt.Errorf("user %s: %w", name, ErrNotFound), err)
		}
		_, err = tx.ExecContext(ctx, "DELETE FROM sessions WHERE user_id = (SELECT id FROM users WHERE name = ?)", name)
		return err
	})
}

// Users lists all users by name.
func (s *Store) Users(ctx context.Context) ([]User, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT id, name, role, disabled, created FROM users ORDER BY name")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []User
	for rows.Next() {
		u, err := scanUser(rows.Scan)
		if err != nil {
			return nil, err
		}
		out = append(out, u)
	}
	return out, rows.Err()
}

// scanUser reads id, name, role, disabled and created, and more behind them.
func scanUser(scan func(...any) error, more ...any) (User, error) {
	var u User
	var created int64
	err := scan(append([]any{&u.ID, &u.Name, &u.Role, &u.Disabled, &created}, more...)...)
	u.Created = time.Unix(created, 0).UTC()
	return u, err
}

// sessionsPerUser is how many places one user can be logged in at.
const sessionsPerUser = 20

// noUser is compared for unknown names, so that they take as long as known ones.
var noUser = hashPassword(rand.Text())

// Login checks name and password and starts a session. The token is shown to
// the browser only; the database has its hash. If the name exists, the user is
// returned with ErrLogin too.
func (s *Store) Login(ctx context.Context, name, password string) (User, string, error) {
	if len(password) > 1024 {
		return User{}, "", ErrLogin
	}
	stored := noUser
	u, err := scanUser(s.db.QueryRowContext(ctx, "SELECT id, name, role, disabled, created, password FROM users WHERE name = ?", name).Scan, &stored)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return User{}, "", err
	}
	if !checkPassword(password, stored) || err != nil || u.Disabled {
		return u, "", ErrLogin
	}
	token := rand.Text() + rand.Text()
	now := s.now().Unix()
	err = s.tx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, "DELETE FROM sessions WHERE used < ? OR created < ?",
			now-int64(sessionIdle/time.Second), now-int64(sessionMaxAge/time.Second)); err != nil {
			return err
		}
		// The password or the lock may have changed while it was compared.
		res, err := tx.ExecContext(ctx, `INSERT INTO sessions (hash, user_id, created, used, confirmed)
			SELECT ?, id, ?, ?, ? FROM users WHERE id = ? AND password = ? AND NOT disabled`, hashToken(token), now, now, now, u.ID, stored)
		if err != nil {
			return err
		}
		if n, err := res.RowsAffected(); err != nil || n == 0 {
			return errors.Join(ErrLogin, err)
		}
		_, err = tx.ExecContext(ctx, `DELETE FROM sessions WHERE user_id = ?1 AND hash NOT IN
			(SELECT hash FROM sessions WHERE user_id = ?1 ORDER BY hash = ?2 DESC, used DESC LIMIT ?3)`, u.ID, hashToken(token), sessionsPerUser)
		return err
	})
	if err != nil {
		return User{}, "", err
	}
	return u, token, nil
}

// SessionUser returns the user of a session, or ErrNotFound. The session counts
// as used only if active is true.
func (s *Store) SessionUser(ctx context.Context, token string, active bool) (User, error) {
	now := s.now().Unix()
	var used int64
	u, err := scanUser(s.db.QueryRowContext(ctx, `SELECT u.id, u.name, u.role, u.disabled, u.created, s.used
		FROM sessions s JOIN users u ON u.id = s.user_id
		WHERE s.hash = ? AND s.used >= ? AND s.created >= ? AND NOT u.disabled`,
		hashToken(token), now-int64(sessionIdle/time.Second), now-int64(sessionMaxAge/time.Second)).Scan, &used)
	if errors.Is(err, sql.ErrNoRows) {
		return User{}, ErrNotFound
	}
	if err != nil {
		return User{}, err
	}
	if active && now-used >= int64(sessionTouch/time.Second) {
		if _, err := s.db.ExecContext(ctx, "UPDATE sessions SET used = ? WHERE hash = ?", now, hashToken(token)); err != nil {
			return User{}, err
		}
	}
	return u, nil
}

// Confirmed returns when the password of a session was typed for the last time.
func (s *Store) Confirmed(ctx context.Context, token string) (time.Time, error) {
	var at int64
	err := s.db.QueryRowContext(ctx, "SELECT confirmed FROM sessions WHERE hash = ?", hashToken(token)).Scan(&at)
	return time.Unix(at, 0).UTC(), err
}

// Confirm notes that the user of a session has typed the password again. It
// returns ErrLogin if the password is wrong.
func (s *Store) Confirm(ctx context.Context, token, password string) error {
	if len(password) > 1024 {
		return ErrLogin
	}
	var stored string
	err := s.db.QueryRowContext(ctx, `SELECT u.password FROM sessions s JOIN users u ON u.id = s.user_id
		WHERE s.hash = ? AND NOT u.disabled`, hashToken(token)).Scan(&stored)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	if err != nil || !checkPassword(password, stored) {
		return ErrLogin
	}
	// The password may have changed while it was compared.
	res, err := s.db.ExecContext(ctx, `UPDATE sessions SET confirmed = ? WHERE hash = ? AND user_id IN
		(SELECT id FROM users WHERE password = ? AND NOT disabled)`, s.now().Unix(), hashToken(token), stored)
	if err != nil {
		return err
	}
	if n, err := res.RowsAffected(); err != nil || n == 0 {
		return errors.Join(ErrLogin, err)
	}
	return nil
}

// Logout ends a session.
func (s *Store) Logout(ctx context.Context, token string) error {
	_, err := s.db.ExecContext(ctx, "DELETE FROM sessions WHERE hash = ?", hashToken(token))
	return err
}

func hashToken(token string) []byte {
	h := sha256.Sum256([]byte(token))
	return h[:]
}
