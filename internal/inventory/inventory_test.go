package inventory

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/muskec06/peergate/internal/netbird"
)

type memory struct{ s *Snapshot }

func (m *memory) SaveSnapshot(_ context.Context, s *Snapshot) error { m.s = s; return nil }
func (m *memory) LoadSnapshot(context.Context) (*Snapshot, error)   { return m.s, nil }

// fake answers like NetBird, or with status if that is not 0.
type fake struct {
	status  atomic.Int32
	answers map[string]string
}

func (f *fake) client(t *testing.T) *netbird.Client {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if status := f.status.Load(); status != 0 {
			w.WriteHeader(int(status))
			return
		}
		answer, ok := f.answers[r.URL.Path]
		if !ok || r.Method != http.MethodGet {
			t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
		}
		io.WriteString(w, answer)
	}))
	t.Cleanup(srv.Close)
	c, err := netbird.New(netbird.Config{BaseURL: srv.URL, Token: "t"})
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func small() *fake {
	return &fake{answers: map[string]string{
		"/api/peers": `[
			{"id":"p2","name":"gw-konya","ip":"100.92.0.2","connected":true,"groups":[{"name":"All"},{"name":"pg/gateway/konya"},{"name":"pg/role/admins"}]},
			{"id":"p1","name":"ayse","connected":false,"last_seen":"2026-12-28T10:00:00+03:00","groups":[{"name":"others"},{"name":"pg/role/engineers"}]},
			{"id":"p3","name":"gw-konya-2","connected":false,"groups":[{"name":"pg/gateway/konya"}]}]`,
		"/api/networks": `[{"id":"n0","name":"by hand","resources":["r9"]},
			{"id":"n1","name":"pg/site/konya","description":"Konya","resources":["r1","r2"]},
			{"id":"n2","name":"pg/site/ankara","description":"Ankara","resources":[]}]`,
		"/api/policies": `[
			{"name":"pg/access/read","description":"Modbus","enabled":true,"rules":[{"enabled":true,"action":"accept","protocol":"tcp","port_ranges":[{"start":502,"end":502},{"start":8000,"end":8010}],
				"sources":[{"name":"pg/role/engineers"}],"destinations":[{"name":"pg/site/konya/plant/inverter-1"},{"name":"pg/gateway/konya"}]}]},
			{"name":"Default","enabled":false,"rules":[{"enabled":true,"action":"accept","bidirectional":true,"protocol":"all","sources":[{"name":"All"}],"destinations":[{"name":"All"}]}]},
			{"name":"by hand","enabled":true,"rules":[{"enabled":true,"action":"drop","protocol":"udp","ports":["53"],"sources":[{"name":"others"}],"destinationResource":{"id":"p2","type":"peer"}}]},
			{"name":"pg/access/other","enabled":true,"rules":[{"enabled":true,"bidirectional":true,"protocol":"icmp","sources":[{"name":"pg/site/konya-2"}],"destinations":[{"name":"pg/role/none"}]}]}]`,
		"/api/networks/n1/resources": `[{"name":"pg/site/konya/plant/inverter-1","address":"10.200.1.11/32","enabled":true},
			{"name":"pg/site/konya/plant","address":"10.200.1.0/24","enabled":true}]`,
	}}
}

func TestFetch(t *testing.T) {
	s, err := Fetch(t.Context(), small().client(t))
	if err != nil {
		t.Fatal(err)
	}
	if len(s.Devices) != 3 || s.Devices[0].Name != "ayse" || !s.Devices[0].LastSeen.Equal(time.Date(2026, 12, 28, 7, 0, 0, 0, time.UTC)) ||
		!reflect.DeepEqual(s.Devices[0].Groups, []string{"others"}) || !reflect.DeepEqual(s.Devices[1].Roles, []string{"admins"}) ||
		!reflect.DeepEqual(s.Devices[1].GatewayOf, []string{"konya"}) || len(s.Devices[1].Groups) != 0 {
		t.Errorf("devices %+v", s.Devices)
	}
	if len(s.Sites) != 2 || s.Sites[0].ID != "ankara" || s.Sites[0].State != StateEmpty {
		t.Fatalf("sites %+v", s.Sites)
	}
	konya := s.Sites[1]
	if konya.Name != "Konya" || konya.State != StateDegraded || len(konya.Gateways) != 2 || konya.Gateways[0].ID != "p2" ||
		!reflect.DeepEqual(konya.Networks, []Network{{"plant", "10.200.1.0/24", true}, {"plant/inverter-1", "10.200.1.11/32", true}}) {
		t.Errorf("site %+v", konya)
	}
	if data, _ := json.Marshal(s); strings.Contains(string(data), "null") {
		t.Errorf("a list is null in JSON: %s", data)
	}
}

func TestAccess(t *testing.T) {
	s, err := Fetch(t.Context(), small().client(t))
	if err != nil {
		t.Fatal(err)
	}
	names := func(rules []Rule) (out []string) {
		for _, r := range rules {
			out = append(out, r.Name)
		}
		return out
	}
	site := s.SiteAccess("konya")
	if want := []Rule{{
		Name: "pg/access/read", Description: "Modbus", Enabled: true, Protocol: "tcp", Ports: []string{"502", "8000-8010"},
		From: []Endpoint{{KindRole, "engineers"}}, To: []Endpoint{{KindGateway, "konya"}, {KindSite, "konya/plant/inverter-1"}},
	}}; !reflect.DeepEqual(site, want) {
		t.Errorf("site %+v", site)
	}
	from, to := s.DeviceAccess(s.Devices[0]) // ayse
	if !reflect.DeepEqual(names(from), []string{"Default", "by hand", "pg/access/read"}) || !reflect.DeepEqual(names(to), []string{"Default"}) || from[0].Enabled || !from[1].Drop {
		t.Errorf("client: %+v, %v", from, names(to))
	}
	from, to = s.DeviceAccess(s.Devices[1]) // gw-konya
	if !reflect.DeepEqual(names(from), []string{"Default"}) || !reflect.DeepEqual(names(to), []string{"Default", "by hand", "pg/access/read"}) {
		t.Errorf("gateway: %v, %v", names(from), names(to))
	}
	// The other direction of a rule for both ways.
	if got := names(s.SiteAccess("konya-2")); !reflect.DeepEqual(got, []string{"pg/access/other"}) {
		t.Errorf("both ways: %v", got)
	}
}

func TestState(t *testing.T) {
	on, off := Gateway{Connected: true}, Gateway{}
	for want, gateways := range map[State][]Gateway{StateEmpty: nil, StateDown: {off, off}, StateDegraded: {off, on}, StateUp: {on, on}} {
		if got := state(gateways); got != want {
			t.Errorf("%v: %s, want %s", gateways, got, want)
		}
	}
}

func TestSyncerKeepsTheLastState(t *testing.T) {
	f, m := small(), &memory{}
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	s, err := NewSyncer(t.Context(), f.client(t), m, log)
	if err != nil {
		t.Fatal(err)
	}
	if last, problem := s.Current(); last != nil || problem != NoProblem {
		t.Errorf("before the first sync: %v %q", last, problem)
	}
	s.Sync(t.Context())
	first, problem := s.Current()
	if first == nil || problem != NoProblem || m.s != first {
		t.Fatalf("first sync: %v %q", first, problem)
	}
	for status, want := range map[int32]Problem{401: TokenRejected, 403: TokenRejected, 500: Unreachable, 404: BadAnswer} {
		f.status.Store(status)
		s.Sync(t.Context())
		if last, problem := s.Current(); last != first || problem != want {
			t.Errorf("status %d: %q, state kept: %v", status, problem, last == first)
		}
	}
	f.status.Store(0)
	s.Sync(t.Context())
	if last, problem := s.Current(); last == first || problem != NoProblem {
		t.Errorf("NetBird is back: %q", problem)
	}
	// A new process begins with what the old one has saved.
	again, err := NewSyncer(t.Context(), f.client(t), m, log)
	if err != nil {
		t.Fatal(err)
	}
	if last, _ := again.Current(); last != m.s {
		t.Error("the saved state is not used")
	}
}

func BenchmarkFetch1000(b *testing.B) {
	var peers, networks []string
	answers := map[string]string{}
	for i := range 1000 {
		peers = append(peers, fmt.Sprintf(`{"id":"p%d","name":"device-%d","connected":true,"groups":[{"name":"All"},{"name":"pg/gateway/site-%d"}]}`, i, i, i%200))
	}
	for i := range 200 {
		networks = append(networks, fmt.Sprintf(`{"id":"n%d","name":"pg/site/site-%d","resources":["r"]}`, i, i))
		answers[fmt.Sprintf("/api/networks/n%d/resources", i)] = fmt.Sprintf(`[{"name":"pg/site/site-%d/lan","address":"10.0.0.0/24"}]`, i)
	}
	answers["/api/policies"] = "[]"
	answers["/api/peers"] = "[" + strings.Join(peers, ",") + "]"
	answers["/api/networks"] = "[" + strings.Join(networks, ",") + "]"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { io.WriteString(w, answers[r.URL.Path]) }))
	defer srv.Close()
	c, err := netbird.New(netbird.Config{BaseURL: srv.URL, Token: "t"})
	if err != nil {
		b.Fatal(err)
	}
	for b.Loop() {
		if s, err := Fetch(b.Context(), c); err != nil || len(s.Devices) != 1000 || s.Sites[0].State != StateUp {
			b.Fatal(err)
		}
	}
}
