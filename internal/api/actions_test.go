package api

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/muskec06/peergate/internal/audit"
	"github.com/muskec06/peergate/internal/netbird"
)

// newActing returns a server on which everything can be done, and what NetBird
// was asked to change.
func newActing(t *testing.T) (*Server, *[]string) {
	t.Helper()
	s := newServer(t)
	var changes []string
	fake := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			changes = append(changes, r.Method+" "+r.URL.Path)
		}
		switch {
		case r.URL.Path == "/api/groups":
			io.WriteString(w, `[{"id":"g1","name":"pg/gateway/konya"},{"id":"g2","name":"pg/role/engineers"},{"id":"g3","name":"All"}]`)
		case r.URL.Path == "/api/setup-keys" && r.Method == http.MethodPost:
			io.WriteString(w, `{"id":"k1","name":"peergate gateway konya by operator","key":"THE-SECRET-KEY","state":"valid","usage_limit":1,"auto_groups":["g1"]}`)
		case r.URL.Path == "/api/setup-keys":
			io.WriteString(w, `[{"id":"k1","name":"peergate gateway konya by operator","key":"THE-S****","state":"valid","usage_limit":1,"auto_groups":["g1"]}]`)
		case r.URL.Path == "/api/setup-keys/k1":
			io.WriteString(w, `{"id":"k1","name":"peergate gateway konya by operator","revoked":true,"auto_groups":["g1"]}`)
		case r.URL.Path == "/api/setup-keys/hand":
			io.WriteString(w, `{"id":"hand","name":"by hand","auto_groups":[]}`)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(fake.Close)
	s.actions = Actions{
		NetBird: func(actor string) (*netbird.Client, error) {
			return netbird.New(netbird.Config{BaseURL: fake.URL, Token: "t", Auditor: &audit.Log{Sink: s.store, Actor: actor}})
		},
		Plan: "../../examples/plan", Server: "https://netbird.example.com",
		Backup: func(context.Context) error { return nil },
		Run:    func(f func(context.Context)) { f(t.Context()) },
	}
	return s, &changes
}

const konyaKey = `{"kind":"gateway","id":"konya","days":1,"uses":1}`

func TestOnlyOperatorsAct(t *testing.T) {
	s, changes := newActing(t)
	viewer := login(t, s, "viewer")
	for _, c := range []call{
		{method: "GET", path: "/api/v1/keys"},
		{method: "POST", path: "/api/v1/keys", body: konyaKey},
		{method: "POST", path: "/api/v1/keys/k1/revoke"},
		{method: "GET", path: "/api/v1/sites/konya/gateway-script"},
		{method: "POST", path: "/api/v1/backup"},
		{method: "POST", path: "/api/v1/confirm", body: `{"password":"` + password + `"}`},
	} {
		if resp := s.do(c); resp.StatusCode != 401 {
			t.Errorf("%s %s without a session: %d", c.method, c.path, resp.StatusCode)
		}
		c.cookie = viewer
		if resp := s.do(c); resp.StatusCode != 403 || errorCode(t, resp) != codeForbidden {
			t.Errorf("%s %s as viewer: %d", c.method, c.path, resp.StatusCode)
		}
	}
	if len(*changes) > 0 || s.backups.current() != nil {
		t.Errorf("changed %v", *changes)
	}
	for name, want := range map[string][]string{"viewer": {}, "operator": {canKeys, canScript, canBackup}} {
		var me userJSON
		if err := json.NewDecoder(s.do(call{method: "GET", path: "/api/v1/me", cookie: login(t, s, name)}).Body).Decode(&me); err != nil || !slices.Equal(me.Can, want) {
			t.Errorf("%s can %v, %v", name, me.Can, err)
		}
	}
}

func TestKeysInTheConsole(t *testing.T) {
	s, changes := newActing(t)
	operator := login(t, s, "operator")
	resp := s.do(call{method: "GET", path: "/api/v1/keys", cookie: operator})
	data, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != 200 || !strings.Contains(string(data), `"sites":["konya"],"roles":["engineers"],"keys":[{"id":"k1"`) || strings.Contains(string(data), "THE-S") {
		t.Errorf("%d %s", resp.StatusCode, data)
	}
	resp = s.do(call{method: "POST", path: "/api/v1/keys", body: konyaKey, cookie: operator})
	data, _ = io.ReadAll(resp.Body)
	if resp.StatusCode != 201 || !strings.Contains(string(data), `"secret":"THE-SECRET-KEY"`) || resp.Header.Get("Cache-Control") != "no-store" {
		t.Errorf("%d %s", resp.StatusCode, data)
	}
	if resp := s.do(call{method: "POST", path: "/api/v1/keys/k1/revoke", cookie: operator}); resp.StatusCode != 200 {
		t.Errorf("revoke: %d", resp.StatusCode)
	}
	if want := []string{"POST /api/setup-keys", "PUT /api/setup-keys/k1"}; !slices.Equal(*changes, want) {
		t.Errorf("changes %v", *changes)
	}
	for name, tc := range map[string]struct {
		path, body, code string
		status           int
	}{
		"not in NetBird": {"/keys", `{"kind":"gateway","id":"ankara","days":1,"uses":1}`, codeTarget, 409},
		"other kind":     {"/keys", `{"kind":"","id":"konya","days":1,"uses":1}`, codeBadRequest, 400},
		"too long":       {"/keys", `{"kind":"gateway","id":"konya","days":31,"uses":1}`, codeBadRequest, 400},
		"by hand":        {"/keys/hand/revoke", "", codeForeign, 409},
		"unknown key":    {"/keys/x/revoke", "", codeNotFound, 404},
	} {
		if resp := s.do(call{method: "POST", path: "/api/v1" + tc.path, body: tc.body, cookie: operator}); resp.StatusCode != tc.status || errorCode(t, resp) != tc.code {
			t.Errorf("%s: %d", name, resp.StatusCode)
		}
	}
	if len(*changes) != 2 {
		t.Errorf("changes %v", *changes)
	}
	entries, _, err := s.store.Audit(t.Context(), 0, 100)
	log, _ := json.Marshal(entries)
	if err != nil || strings.Contains(string(log), "THE-S") {
		t.Errorf("audit log %s, %v", log, err)
	}
	if n := strings.Count(string(log), `"actor":"operator","server":"","action":"setup_key.`); n != 4 {
		t.Errorf("%d entries of the operator: %s", n, log)
	}
}

func TestPasswordAgain(t *testing.T) {
	s, changes := newActing(t)
	operator := login(t, s, "operator")
	now := time.Now().Add(confirmFor + time.Minute)
	s.now = func() time.Time { return now }
	act := func() *http.Response {
		return s.do(call{method: "POST", path: "/api/v1/keys", body: konyaKey, cookie: operator})
	}
	confirm := func(password string) *http.Response {
		return s.do(call{method: "POST", path: "/api/v1/confirm", body: `{"password":"` + password + `"}`, cookie: operator})
	}
	if resp := act(); resp.StatusCode != 403 || errorCode(t, resp) != codeConfirm || len(*changes) > 0 {
		t.Errorf("after 16 minutes: %d, %v", resp.StatusCode, *changes)
	}
	if resp := confirm("wrong"); resp.StatusCode != 403 || errorCode(t, resp) != codePassword {
		t.Errorf("wrong password: %d", resp.StatusCode)
	}
	if resp := act(); resp.StatusCode != 403 {
		t.Errorf("after a wrong password: %d", resp.StatusCode)
	}
	if resp := confirm(password); resp.StatusCode != 204 {
		t.Errorf("right password: %d", resp.StatusCode)
	}
	now = time.Now()
	if resp := act(); resp.StatusCode != 201 {
		t.Errorf("after the right password: %d", resp.StatusCode)
	}
	for range failsPerPair {
		confirm("wrong")
	}
	if resp := confirm(password); resp.StatusCode != 429 {
		t.Errorf("after %d wrong passwords: %d", failsPerPair, resp.StatusCode)
	}
}

func TestGatewayScriptDownload(t *testing.T) {
	s, _ := newActing(t)
	operator := login(t, s, "operator")
	get := func(site string) (*http.Response, string) {
		resp := s.do(call{method: "GET", path: "/api/v1/sites/" + site + "/gateway-script", cookie: operator})
		data, _ := io.ReadAll(resp.Body)
		return resp, string(data)
	}
	resp, script := get("konya")
	if resp.StatusCode != 200 || !strings.HasPrefix(script, "#!/bin/sh") || resp.Header.Get("Content-Disposition") != `attachment; filename="gateway-konya.sh"` {
		t.Errorf("%d %v", resp.StatusCode, resp.Header)
	}
	if resp, _ := get("izmir"); resp.StatusCode != 404 {
		t.Errorf("unknown site: %d", resp.StatusCode)
	}
	s.actions.Plan = t.TempDir()
	if resp, _ := get("konya"); resp.StatusCode != 409 {
		t.Errorf("no plan: %d", resp.StatusCode)
	}
}

func TestBackupNow(t *testing.T) {
	s, _ := newActing(t)
	operator := login(t, s, "operator")
	var work func(context.Context)
	s.actions.Run = func(f func(context.Context)) { work = f }
	start := func() int {
		return s.do(call{method: "POST", path: "/api/v1/backup", cookie: operator}).StatusCode
	}
	for _, result := range []error{errors.New("no space"), nil} {
		s.actions.Backup = func(context.Context) error { return result }
		if got := start(); got != 202 {
			t.Fatalf("start: %d", got)
		}
		if got := start(); got != 409 {
			t.Errorf("second start: %d", got)
		}
		work(t.Context())
		if run := s.backups.current(); run.Finished == nil || run.Failed != (result != nil) || run.By != "operator" {
			t.Errorf("%+v", run)
		}
	}
	entries, _, err := s.store.Audit(t.Context(), 0, 4)
	if err != nil || entries[0].Action != "backup.end" || entries[2].Error != "no space" {
		t.Errorf("audit log %+v, %v", entries, err)
	}
}

// Everybody who comes through an SSH tunnel has the same address.
func TestTunnelCannotLockOut(t *testing.T) {
	if l := limits("operator", "127.0.0.1"); len(l) != 1 || l["name operator"] != failsPerName {
		t.Errorf("limits on loopback: %v", l)
	}
	s, _ := newActing(t)
	operator := login(t, s, "operator")
	for range failsPerPair {
		s.do(call{method: "POST", path: "/api/v1/login", body: credentials("operator", "wrong")})
	}
	if resp := s.do(call{method: "POST", path: "/api/v1/confirm", body: `{"password":"` + password + `"}`, cookie: operator}); resp.StatusCode != 204 {
		t.Errorf("failed logins block an open session: %d", resp.StatusCode)
	}
}

func TestGoodLoginsAreLimited(t *testing.T) {
	s := newServer(t)
	s.logins.fails["good viewer"] = slices.Repeat([]time.Time{time.Now()}, loginsPerName)
	if resp := s.do(call{method: "POST", path: "/api/v1/login", body: credentials("viewer", password)}); resp.StatusCode != 429 || len(resp.Cookies()) > 0 {
		t.Errorf("%d %v", resp.StatusCode, resp.Cookies())
	}
}
