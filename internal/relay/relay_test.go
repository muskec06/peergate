package relay

import (
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

const metrics = `# HELP relay_peers_active Number of active connected peers
# TYPE relay_peers_active gauge
relay_peers_active{otel_scope_name="a b",otel_scope_version=""} 2
relay_peers{transport="ws"} 7
relay_transfer_received_bytes_total{otel_scope_name=""} 50756
relay_transfer_sent_bytes_total 1.5e+06
`

func TestParse(t *testing.T) {
	got, err := parse(strings.NewReader(metrics))
	if want := (Reading{2, 1_500_000, 50756}); err != nil || got != want {
		t.Errorf("got %+v, %v", got, err)
	}
	if got, err := parse(strings.NewReader("relay_peers_active 0\n")); err != nil || got != (Reading{}) {
		t.Errorf("a relay without traffic: %+v, %v", got, err)
	}
	for _, bad := range []string{"", "<html>", "relay_peers_active x\n", "relay_peers_active\n", "relay_transfer_sent_bytes_total -1\n", "relay_transfer_sent_bytes_total NaN\n"} {
		if got, err := parse(strings.NewReader(bad)); err == nil {
			t.Errorf("%q: %+v", bad, got)
		}
	}
}

type keeper []Reading

func (k *keeper) SaveRelay(_ context.Context, _ time.Time, r Reading) error {
	*k = append(*k, r)
	return nil
}

func TestLook(t *testing.T) {
	status := http.StatusOK
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(status)
		w.Write([]byte(metrics))
	}))
	defer srv.Close()
	var k keeper
	w := &Watcher{URL: srv.URL, Keeper: &k, Log: slog.New(slog.DiscardHandler)}
	if w.Current() != nil {
		t.Error("a state before the first look")
	}
	w.Look(t.Context())
	if s := w.Current(); s.Error != "" || s.Active != 2 || len(k) != 1 {
		t.Errorf("%+v, saved %v", s, k)
	}
	status = http.StatusBadGateway
	w.Look(t.Context())
	if s := w.Current(); s.Error == "" || s.Active != 0 || len(k) != 1 {
		t.Errorf("%+v, saved %v", s, k)
	}
}
