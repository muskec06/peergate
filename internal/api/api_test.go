package api

import (
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/muskec06/peergate/internal/store"
)

const password = "correct horse battery"

func newServer(t *testing.T) *Server {
	t.Helper()
	s, err := store.Open(t.Context(), filepath.Join(t.TempDir(), "peergate.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	for name, role := range map[string]store.Role{"viewer": store.Viewer, "operator": store.Operator} {
		if err := s.AddUser(t.Context(), name, password, role); err != nil {
			t.Fatal(err)
		}
	}
	return New(s, nil, nil, nil, Actions{}, slog.New(slog.NewTextHandler(io.Discard, nil)))
}

type call struct {
	method, path, body, cookie string
	header                     map[string]string
}

func (s *Server) do(c call) *http.Response {
	r := httptest.NewRequest(c.method, c.path, strings.NewReader(c.body))
	r.Host = "localhost:8480"
	if c.body != "" {
		r.Header.Set("Content-Type", "application/json")
	}
	if c.cookie != "" {
		r.AddCookie(&http.Cookie{Name: cookieName, Value: c.cookie})
	}
	for k, v := range c.header {
		r.Header.Set(k, v)
	}
	w := httptest.NewRecorder()
	s.ServeHTTP(w, r)
	return w.Result()
}

func credentials(name, password string) string {
	return fmt.Sprintf(`{"name":%q,"password":%q}`, name, password)
}

func login(t *testing.T, s *Server, name string) string {
	t.Helper()
	resp := s.do(call{method: "POST", path: "/api/v1/login", body: credentials(name, password)})
	if resp.StatusCode != 200 || len(resp.Cookies()) != 1 {
		t.Fatalf("login of %s: %d", name, resp.StatusCode)
	}
	c := resp.Cookies()[0]
	if c.Name != cookieName || !c.Secure || !c.HttpOnly || c.SameSite != http.SameSiteStrictMode || c.Path != "/" || c.Domain != "" {
		t.Errorf("cookie %+v", c)
	}
	return c.Value
}

func errorCode(t *testing.T, resp *http.Response) string {
	t.Helper()
	var body struct {
		Error struct{ Code, Message string }
	}
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil || body.Error.Message == "" {
		t.Errorf("no error in the answer: %v", err)
	}
	return body.Error.Code
}

func TestSession(t *testing.T) {
	s := newServer(t)
	cookie := login(t, s, " Viewer ")
	resp := s.do(call{method: "GET", path: "/api/v1/me", cookie: cookie})
	var me userJSON
	if err := json.NewDecoder(resp.Body).Decode(&me); err != nil || resp.StatusCode != 200 || me.Name != "viewer" || me.Role != store.Viewer {
		t.Errorf("me: %d %+v %v", resp.StatusCode, me, err)
	}
	for _, h := range []string{"Content-Security-Policy", "X-Content-Type-Options"} {
		if resp.Header.Get(h) == "" {
			t.Errorf("no %s", h)
		}
	}
	if resp.Header.Get("Cache-Control") != "no-store" {
		t.Error("answers may be cached")
	}
	resp = s.do(call{method: "POST", path: "/api/v1/logout", cookie: cookie})
	if resp.StatusCode != 204 || resp.Cookies()[0].MaxAge != -1 {
		t.Errorf("logout: %d %+v", resp.StatusCode, resp.Cookies())
	}
	if resp := s.do(call{method: "GET", path: "/api/v1/me", cookie: cookie}); resp.StatusCode != 401 {
		t.Errorf("after logout: %d", resp.StatusCode)
	}
}

func TestRefused(t *testing.T) {
	s := newServer(t)
	viewer, operator := login(t, s, "viewer"), login(t, s, "operator")
	good := credentials("viewer", password)
	cases := map[string]struct {
		call
		status int
		code   string
	}{
		"no cookie":      {call{method: "GET", path: "/api/v1/me"}, 401, codeNoSession},
		"wrong cookie":   {call{method: "GET", path: "/api/v1/me", cookie: "x"}, 401, codeNoSession},
		"viewer":         {call{method: "GET", path: "/api/v1/audit", cookie: viewer}, 403, codeForbidden},
		"bad page":       {call{method: "GET", path: "/api/v1/audit?limit=501", cookie: operator}, 400, codeBadRequest},
		"wrong password": {call{method: "POST", path: "/api/v1/login", body: credentials("viewer", "x")}, 401, codeLogin},
		"wrong user":     {call{method: "POST", path: "/api/v1/login", body: credentials("x", password)}, 401, codeLogin},
		"form":           {call{method: "POST", path: "/api/v1/login", body: good, header: map[string]string{"Content-Type": "text/plain"}}, 400, codeBadRequest},
		"unknown field":  {call{method: "POST", path: "/api/v1/login", body: `{"user":"viewer"}`}, 400, codeBadRequest},
		"two objects":    {call{method: "POST", path: "/api/v1/login", body: good + good}, 400, codeBadRequest},
		"too big":        {call{method: "POST", path: "/api/v1/login", body: credentials("viewer", strings.Repeat("x", maxBody))}, 400, codeBadRequest},
		"other site":     {call{method: "POST", path: "/api/v1/login", body: good, header: map[string]string{"Sec-Fetch-Site": "cross-site"}}, 403, codeCrossSite},
		"other origin":   {call{method: "POST", path: "/api/v1/logout", cookie: viewer, header: map[string]string{"Origin": "https://evil.example"}}, 403, codeCrossSite},
		"unknown path":   {call{method: "GET", path: "/api/v1/nothing", cookie: viewer}, 404, codeNotFound},
	}
	for name, tc := range cases {
		resp := s.do(tc.call)
		if code := errorCode(t, resp); resp.StatusCode != tc.status || code != tc.code || len(resp.Cookies()) > 0 {
			t.Errorf("%s: %d %s", name, resp.StatusCode, code)
		}
	}
	if resp := s.do(call{method: "GET", path: "/healthz"}); resp.StatusCode != 200 {
		t.Errorf("healthz: %d", resp.StatusCode)
	}
}

func TestLoginsAreAudited(t *testing.T) {
	s := newServer(t)
	s.do(call{method: "POST", path: "/api/v1/login", body: credentials(strings.Repeat("a", 500), "secret-typed-here")})
	operator := login(t, s, "operator")
	resp := s.do(call{method: "GET", path: "/api/v1/audit?limit=1", cookie: operator})
	var page struct {
		Entries []map[string]any
		Next    int64
	}
	if err := json.NewDecoder(resp.Body).Decode(&page); err != nil || len(page.Entries) != 1 || page.Next == 0 || page.Entries[0]["actor"] != "operator" || page.Entries[0]["object"] != "192.0.2.1" {
		t.Fatalf("first page %+v, %v", page, err)
	}
	resp = s.do(call{method: "GET", path: fmt.Sprintf("/api/v1/audit?before=%d", page.Next), cookie: operator})
	data, _ := io.ReadAll(resp.Body)
	page.Entries, page.Next = nil, 0
	if err := json.Unmarshal(data, &page); err != nil || len(page.Entries) != 1 || page.Next != 0 || page.Entries[0]["event"] != "failed" || page.Entries[0]["actor"] != "unknown user" {
		t.Errorf("second page %s, %v", data, err)
	}
	if strings.Contains(string(data), "secret-typed-here") {
		t.Error("a password is in the audit log")
	}
}

func TestTooManyLogins(t *testing.T) {
	s := newServer(t)
	now := time.Now()
	s.logins.now = func() time.Time { return now }
	// At the same time, so that all pass a check that comes too early.
	var wg sync.WaitGroup
	var mu sync.Mutex
	status := map[int]int{}
	for range 3 * failsPerPair {
		wg.Go(func() {
			code := s.do(call{method: "POST", path: "/api/v1/login", body: credentials("viewer", "x")}).StatusCode
			mu.Lock()
			defer mu.Unlock()
			status[code]++
		})
	}
	wg.Wait()
	if status[401] != failsPerPair || status[429] != 2*failsPerPair {
		t.Errorf("answers %v", status)
	}
	good := call{method: "POST", path: "/api/v1/login", body: credentials("viewer", password)}
	if resp := s.do(good); resp.StatusCode != 429 || resp.Header.Get("Retry-After") == "" {
		t.Errorf("right password during the wait: %d", resp.StatusCode)
	}
	login(t, s, "operator") // others are not affected
	now = now.Add(loginWindow + time.Second)
	if resp := s.do(good); resp.StatusCode != 200 {
		t.Errorf("after the wait: %d", resp.StatusCode)
	}
}

func TestLimiter(t *testing.T) {
	l := newLimiter()
	now := time.Now()
	l.now = func() time.Time { return now }
	for i := range failsPerAddress {
		if l.try(limits(fmt.Sprint("user", i), "a")) > 0 {
			t.Fatalf("attempt %d refused", i)
		}
	}
	if l.try(limits("other", "a")) == 0 || l.try(limits("other", "b")) > 0 {
		t.Error("an address must be limited over all names, and only that address")
	}
	for range 3 * failsPerPair {
		if l.try(limits("good", "c")) > 0 {
			t.Fatal("successful logins count as failures")
		}
		l.succeeded(limits("good", "c"))
	}
	for i := range 2 * maxLimiterKeys {
		now = now.Add(time.Millisecond)
		l.try(limits(fmt.Sprint("flood", i), fmt.Sprint("address", i)))
	}
	if len(l.fails) > maxLimiterKeys {
		t.Errorf("%d keys", len(l.fails))
	}
}

func TestAFloodDoesNotLiftABlock(t *testing.T) {
	l := newLimiter()
	now := time.Now()
	l.now = func() time.Time { return now }
	for range failsPerPair {
		l.try(limits("ayse", "a"))
	}
	for i := range 2 * maxLimiterKeys {
		now = now.Add(time.Millisecond)
		l.try(limits(fmt.Sprint("flood", i), fmt.Sprint("address", i)))
	}
	if l.try(limits("ayse", "a")) == 0 {
		t.Error("the block is gone")
	}
	if l.try(limits("ayse", "b")) > 0 {
		t.Error("the user is locked out everywhere")
	}
}

func TestClientAddress(t *testing.T) {
	r := httptest.NewRequest("GET", "/", nil)
	r.RemoteAddr = "127.0.0.1:1234"
	r.Header.Set("X-Forwarded-For", "203.0.113.9") // anybody can write it
	if got := clientAddress(r); got != "127.0.0.1" {
		t.Error(got)
	}
}

func TestOnlyLocalNames(t *testing.T) {
	s := newServer(t)
	for host, want := range map[string]int{
		"localhost:8480": 200, "LOCALHOST": 200, "127.0.0.1:9000": 200, "[::1]:8480": 200, "[::1]": 200,
		"evil.example:8480": 421, "localhost.evil.example": 421, "192.0.2.1": 421, "": 421,
	} {
		r := httptest.NewRequest("GET", "/healthz", nil)
		r.Host = host
		w := httptest.NewRecorder()
		s.ServeHTTP(w, r)
		if w.Code != want {
			t.Errorf("%q: %d", host, w.Code)
		}
	}
}
