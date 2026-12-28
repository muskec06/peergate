package netbird

import (
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestSetUp(t *testing.T) {
	const secret = "a long enough password"
	required, posted := true, ""
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "" {
			t.Error("sent an Authorization header")
		}
		if r.Method == http.MethodGet {
			io.WriteString(w, map[bool]string{true: `{"setup_required":true}`, false: `{"setup_required":false}`}[required])
			return
		}
		b, _ := io.ReadAll(r.Body)
		posted, required = string(b), false
		io.WriteString(w, `{"user_id":"u1"}`)
	}))
	defer srv.Close()
	admin := FirstAdmin{Email: "a@example.com", Name: "A", Password: secret}
	if _, err := SetUp(t.Context(), Config{BaseURL: srv.URL}, admin); !errors.Is(err, ErrNoAuditor) {
		t.Errorf("without auditor: %v", err)
	}
	var log recorder
	cfg := Config{BaseURL: srv.URL, Auditor: &log}
	if _, err := SetUp(t.Context(), cfg, admin); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(posted, secret) || len(log.changes) != 1 || strings.Contains(string(log.changes[0].Request), secret) || log.results[0].ID != "u1" {
		t.Errorf("posted %s, recorded %+v %+v", posted, log.changes, log.results)
	}
	if _, err := SetUp(t.Context(), cfg, admin); !errors.Is(err, ErrSetupDone) || len(log.changes) != 1 {
		t.Errorf("a second time: %v", err)
	}
}
