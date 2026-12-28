package api

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/muskec06/peergate/internal/inventory"
	"github.com/muskec06/peergate/internal/netbird"
	"github.com/muskec06/peergate/internal/readiness"
)

// withDevices is a server whose NetBird cannot be reached any more, but was
// read before.
func withDevices(t *testing.T) (*Server, string) {
	t.Helper()
	s := newServer(t)
	snapshot := &inventory.Snapshot{Time: time.Date(2026, 12, 28, 9, 0, 0, 0, time.UTC)}
	for i := range 250 {
		snapshot.Devices = append(snapshot.Devices, inventory.Device{
			ID: fmt.Sprint("p", i), Name: fmt.Sprintf("device-%03d", i), IP: fmt.Sprint("100.92.0.", i), Connected: i%5 != 0,
			LastSeen: snapshot.Time.Add(-time.Duration(i) * time.Minute), Roles: []string{fmt.Sprint("role-", i%2)}, GatewayOf: []string{}, Groups: []string{},
		})
	}
	snapshot.Devices[7].Name, snapshot.Devices[7].GatewayOf = "IĞDIR gw", []string{"igdir"}
	snapshot.Sites = []inventory.Site{
		{ID: "ankara", Name: "Ankara", State: inventory.StateUp}, {ID: "igdir", Name: "Iğdır", State: inventory.StateDown}, {ID: "izmir", Name: "İzmir", State: inventory.StateEmpty},
	}
	if err := s.store.SaveSnapshot(t.Context(), snapshot); err != nil {
		t.Fatal(err)
	}
	c, err := netbird.New(netbird.Config{BaseURL: "http://127.0.0.1:1", Token: "t"})
	if err != nil {
		t.Fatal(err)
	}
	syncer, err := inventory.NewSyncer(t.Context(), c, s.store, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err != nil {
		t.Fatal(err)
	}
	s.netbird = syncer
	return s, login(t, s, "viewer")
}

func TestLists(t *testing.T) {
	s, cookie := withDevices(t)
	cases := []struct {
		path  string
		total int
		items int
		first string // name
	}{
		{"devices", 250, 100, "device-000"},
		{"devices?offset=200&limit=1000", 250, 50, "device-201"}, // device-007 has another name,
		{"devices?offset=999", 250, 0, ""},
		{"devices?state=offline", 50, 50, "device-000"},
		{"devices?state=connected&role=role-1&limit=1", 100, 1, "device-001"},
		{"devices?state=missing", 0, 0, ""},
		{"devices?sort=-last_seen&limit=1", 250, 1, "device-000"},
		{"devices?sort=last_seen&limit=1", 250, 1, "device-249"},
		{"devices?sort=state&limit=1", 250, 1, "device-000"},
		{"devices?q=100.92.0.24", 11, 11, "device-024"},
		{"devices?q=ığdır", 1, 1, "IĞDIR gw"},
		{"devices?site=igdir", 1, 1, "IĞDIR gw"},
		{"sites", 3, 3, "Ankara"},
		{"sites?sort=state", 3, 3, "Iğdır"},
		{"sites?q=izmir", 1, 1, "İzmir"},
		{"sites?q=IĞDIR", 1, 1, "Iğdır"},
		{"sites?state=up", 1, 1, "Ankara"},
	}
	for _, tc := range cases {
		resp := s.do(call{method: "GET", path: "/api/v1/" + tc.path, cookie: cookie})
		var got page[struct{ Name string }]
		if err := json.NewDecoder(resp.Body).Decode(&got); err != nil || resp.StatusCode != 200 {
			t.Errorf("%s: %d %v", tc.path, resp.StatusCode, err)
			continue
		}
		if got.Total != tc.total || got.Items == nil || len(got.Items) != tc.items || tc.items > 0 && got.Items[0].Name != tc.first {
			t.Errorf("%s: total %d, %d items, %+v", tc.path, got.Total, len(got.Items), got.Items[:min(1, len(got.Items))])
		}
	}
	for _, path := range []string{"devices?limit=0", "devices?q=" + strings.Repeat("x", maxSearch+1), "devices?limit=1001", "devices?offset=-1", "devices?sort=x", "devices?state=x", "sites?state=x"} {
		if resp := s.do(call{method: "GET", path: "/api/v1/" + path, cookie: cookie}); resp.StatusCode != 400 {
			t.Errorf("%s: %d", path, resp.StatusCode)
		}
	}
}

func TestDetailsAndStatus(t *testing.T) {
	s, cookie := withDevices(t)
	s.netbird.Sync(t.Context()) // fails
	get := func(path string) (int, string) {
		resp := s.do(call{method: "GET", path: "/api/v1/" + path, cookie: cookie})
		data, _ := io.ReadAll(resp.Body)
		return resp.StatusCode, string(data)
	}
	source := `"source":{"synced":"2026-12-28T09:00:00Z","problem":"unreachable"}`
	for path, want := range map[string]string{
		"status":     `"devices":{"connected":200,"missing":0,"total":250},"sites":{"degraded":0,"down":1,"empty":1,"up":1}`,
		"devices/p5": `"history":[{"time":"2026-12-28T09:00:00Z","connected":false}]`, "sites/izmir": `"access":[]`,
	} {
		if status, body := get(path); status != 200 || !strings.Contains(body, want) || !strings.Contains(body, source) {
			t.Errorf("%s: %d %s", path, status, body)
		}
	}
	for _, path := range []string{"devices/none", "sites/none"} {
		if status, _ := get(path); status != 404 {
			t.Errorf("%s: %d", path, status)
		}
	}
	for _, path := range []string{"status", "devices", "devices/p1", "sites", "sites/izmir"} {
		if resp := s.do(call{method: "GET", path: "/api/v1/" + path}); resp.StatusCode != 401 {
			t.Errorf("%s without login: %d", path, resp.StatusCode)
		}
	}
	s.netbird = nil
	if status, body := get("status"); status != 200 || !strings.Contains(body, `"source":{"synced":null,"problem":"not_configured"}`) {
		t.Errorf("without NetBird: %d %s", status, body)
	}
}

func TestFailover(t *testing.T) {
	s, cookie := withDevices(t)
	get := func() string {
		resp := s.do(call{method: "GET", path: "/api/v1/failover", cookie: cookie})
		data, _ := io.ReadAll(resp.Body)
		return strings.TrimSpace(string(data))
	}
	if got := get(); got != `{"configured":false,"report":null,"run":null}` {
		t.Error(got)
	}
	s.ready = readiness.New(t.TempDir(), t.TempDir())
	if got := get(); got != `{"configured":true,"report":null,"run":null}` {
		t.Error(got)
	}
	ctx, cancel := context.WithCancel(t.Context())
	go s.ready.Run(ctx, time.Hour)
	defer cancel()
	for i := 0; s.ready.Current() == nil && i < 500; i++ {
		time.Sleep(10 * time.Millisecond)
	}
	if got := get(); !strings.Contains(got, `"problems":["unreadable"],"error":""`) {
		t.Error(got)
	}
	cookie = login(t, s, "operator")
	if got := get(); !strings.Contains(got, "not a deployment directory") {
		t.Error(got)
	}
	if resp := s.do(call{method: "GET", path: "/api/v1/failover"}); resp.StatusCode != 401 {
		t.Errorf("without login: %d", resp.StatusCode)
	}
}
