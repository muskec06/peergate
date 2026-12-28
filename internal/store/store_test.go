package store

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/muskec06/peergate/internal/audit"
)

const password = "correct horse battery"

func open(t *testing.T, path string) *Store {
	t.Helper()
	s, err := Open(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return s
}

func newStore(t *testing.T) *Store {
	return open(t, filepath.Join(t.TempDir(), "a b?.db"))
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func TestOpen(t *testing.T) {
	path := filepath.Join(t.TempDir(), "peer gate?x=%41.db")
	s := open(t, path)
	must(t, s.AddUser(t.Context(), "ayse", password, Viewer))
	info, err := os.Stat(path)
	must(t, err)
	if info.Mode().Perm() != 0o600 {
		t.Errorf("mode %v", info.Mode())
	}
	for pragma, want := range map[string]string{"journal_mode": "wal", "synchronous": "2", "foreign_keys": "1"} {
		var got string
		must(t, s.db.QueryRow("PRAGMA "+pragma).Scan(&got))
		if got != want {
			t.Errorf("%s = %s", pragma, got)
		}
	}
	must(t, s.Close())

	s = open(t, path)
	if users, err := s.Users(t.Context()); err != nil || len(users) != 1 {
		t.Errorf("after opening again: %v, %v", users, err)
	}
	_, err = s.db.Exec("PRAGMA user_version = 99")
	must(t, err)
	must(t, s.Close())
	if _, err := Open(t.Context(), path); err == nil || !strings.Contains(err.Error(), "newer peergate") {
		t.Errorf("schema of the future: %v", err)
	}
}

func TestUsers(t *testing.T) {
	s, ctx := newStore(t), t.Context()
	must(t, s.AddUser(ctx, "mehmet", password, Operator))
	must(t, s.AddUser(ctx, "ayse", password, Viewer))
	for name, err := range map[string]error{
		"twice":          s.AddUser(ctx, "ayse", password, Viewer),
		"capital":        s.AddUser(ctx, "Ayse", password, Viewer),
		"empty":          s.AddUser(ctx, "", password, Viewer),
		"role":           s.AddUser(ctx, "x", password, "admin"),
		"short password": s.AddUser(ctx, "x", "12345678901", Viewer),
		"short new one":  s.SetPassword(ctx, "ayse", "short"),
		"unknown":        s.SetPassword(ctx, "nobody", password),
		"lock unknown":   s.SetDisabled(ctx, "nobody", true),
	} {
		if err == nil {
			t.Errorf("%s: no error", name)
		}
	}
	users, err := s.Users(ctx)
	must(t, err)
	if len(users) != 2 || users[0].Name != "ayse" || users[0].Role != Viewer || users[1].Role != Operator || time.Since(users[0].Created) > time.Minute {
		t.Errorf("users %+v", users)
	}
	var stored string
	must(t, s.db.QueryRow("SELECT password FROM users WHERE name = 'ayse'").Scan(&stored))
	if !strings.HasPrefix(stored, "argon2id:") || strings.Contains(stored, password) {
		t.Errorf("stored password %q", stored)
	}
}

func TestLogin(t *testing.T) {
	s, ctx := newStore(t), t.Context()
	must(t, s.AddUser(ctx, "ayse", password, Operator))
	for name, tc := range map[string][2]string{
		"password": {"ayse", password + "x"}, "empty": {"ayse", ""}, "user": {"nobody", password}, "long": {"ayse", strings.Repeat("x", 2000)},
	} {
		if _, token, err := s.Login(ctx, tc[0], tc[1]); !errors.Is(err, ErrLogin) || token != "" {
			t.Errorf("wrong %s: %q %v", name, token, err)
		}
	}
	login := func() string {
		t.Helper()
		u, token, err := s.Login(ctx, "ayse", password)
		if err != nil || u.Name != "ayse" || len(token) < 40 {
			t.Fatalf("login: %+v %q %v", u, token, err)
		}
		return token
	}
	valid := func(token string) bool {
		t.Helper()
		u, err := s.SessionUser(ctx, token, true)
		if err != nil && !errors.Is(err, ErrNotFound) {
			t.Fatal(err)
		}
		return err == nil && u.Name == "ayse" && u.Role == Operator
	}
	first, second := login(), login()
	if first == second || !valid(first) || !valid(second) || valid("") || valid("x") {
		t.Error("two sessions must both work, and nothing else")
	}
	var plain int
	must(t, s.db.QueryRow("SELECT count(*) FROM sessions WHERE hash IN (?, ?)", first, []byte(first)).Scan(&plain))
	if plain != 0 {
		t.Error("the token itself is in the database")
	}
	must(t, s.Logout(ctx, first))
	if valid(first) || !valid(second) {
		t.Error("logout must end one session")
	}
	must(t, s.SetPassword(ctx, "ayse", password))
	if valid(second) {
		t.Error("a session survives a new password")
	}
	third := login()
	must(t, s.SetDisabled(ctx, "ayse", true))
	if valid(third) {
		t.Error("a session survives the lock")
	}
	if _, _, err := s.Login(ctx, "ayse", password); !errors.Is(err, ErrLogin) {
		t.Errorf("a locked user: %v", err)
	}
	must(t, s.SetDisabled(ctx, "ayse", false))
	if valid(third) || !valid(login()) {
		t.Error("after the lock a new login is needed, and works")
	}
}

func TestSessionExpiry(t *testing.T) {
	s, ctx := newStore(t), t.Context()
	now := time.Now()
	s.now = func() time.Time { return now }
	must(t, s.AddUser(ctx, "ayse", password, Viewer))
	_, idle, err := s.Login(ctx, "ayse", password)
	must(t, err)
	_, busy, err := s.Login(ctx, "ayse", password)
	must(t, err)
	for now = now.Add(time.Hour); ; now = now.Add(time.Hour) {
		if _, err := s.SessionUser(ctx, busy, true); err != nil {
			break
		}
		if now.Sub(time.Now()) > 2*sessionMaxAge {
			t.Fatal("a session never ends")
		}
	}
	if age := now.Sub(time.Now()); age < sessionMaxAge || age > sessionMaxAge+2*time.Hour {
		t.Errorf("a session in use ended after %v", age)
	}
	_, _, err = s.Login(ctx, "ayse", password)
	must(t, err)
	var n int
	must(t, s.db.QueryRow("SELECT count(*) FROM sessions").Scan(&n))
	if n != 1 {
		t.Errorf("%d sessions, the old ones must be gone", n)
	}
	now = now.Add(sessionIdle + time.Minute)
	if _, err := s.SessionUser(ctx, idle, true); !errors.Is(err, ErrNotFound) {
		t.Errorf("idle session: %v", err)
	}
}

func TestAudit(t *testing.T) {
	s, ctx := newStore(t), t.Context()
	want := audit.Entry{
		Time: time.Now().UTC().Truncate(time.Millisecond), ID: "1", Event: "begin", Actor: "ayse", Server: "https://nb", Action: "group.create",
		Method: "POST", Path: "/api/groups", Request: json.RawMessage(`{"name":"x"}`), Object: "o", Error: "e", Unclear: true,
	}
	must(t, s.WriteAudit(ctx, want))
	must(t, audit.Record(ctx, s, "ayse", "login", "10.0.0.1", ""))
	must(t, audit.Record(ctx, s, "mehmet", "login", "10.0.0.2", "wrong"))
	page, numbers, err := s.Audit(ctx, 0, 2)
	if err != nil || len(page) != 2 || page[0].Actor != "mehmet" || page[0].Event != "failed" || page[1].Event != "done" || page[1].Request != nil {
		t.Fatalf("first page %+v, %v", page, err)
	}
	page, _, err = s.Audit(ctx, numbers[1], 2)
	if err != nil || len(page) != 1 || !reflect.DeepEqual(page[0], want) {
		t.Errorf("second page %+v, %v", page, err)
	}
	for _, q := range []string{"DELETE FROM audit", "UPDATE audit SET actor = 'x'"} {
		if _, err := s.db.ExecContext(ctx, q); err == nil {
			t.Errorf("%s: no error", q)
		}
	}
	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	if err := s.WriteAudit(cancelled, want); err == nil {
		t.Error("an entry that was not written gave no error")
	}
}

func TestOpenRefusesAReadableFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "copy.db")
	must(t, os.WriteFile(path, nil, 0o644))
	if _, err := Open(t.Context(), path); err == nil || !strings.Contains(err.Error(), "chmod 600") {
		t.Errorf("%v", err)
	}
}

func TestPollingDoesNotKeepASession(t *testing.T) {
	s, ctx := newStore(t), t.Context()
	now := time.Now()
	s.now = func() time.Time { return now }
	must(t, s.AddUser(ctx, "ayse", password, Viewer))
	_, token, err := s.Login(ctx, "ayse", password)
	must(t, err)
	for end := now.Add(sessionIdle - time.Minute); now.Before(end); now = now.Add(time.Hour) {
		if _, err := s.SessionUser(ctx, token, false); err != nil {
			t.Fatal(err)
		}
	}
	now = now.Add(2 * time.Hour)
	if _, err := s.SessionUser(ctx, token, false); !errors.Is(err, ErrNotFound) {
		t.Errorf("the session is still there: %v", err)
	}
}
