package netbird

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// recorder is an Auditor that keeps everything it is told.
type recorder struct {
	refuse  error
	changes []Change
	results []Result
}

func (r *recorder) Begin(_ context.Context, c Change) (func(Result), error) {
	if r.refuse != nil {
		return nil, r.refuse
	}
	r.changes = append(r.changes, c)
	return func(res Result) { r.results = append(r.results, res) }, nil
}

func testClient(t *testing.T, a Auditor, h http.HandlerFunc) *Client {
	t.Helper()
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	c, err := New(Config{BaseURL: srv.URL + "/", Token: "test-token", Auditor: a})
	if err != nil {
		t.Fatal(err)
	}
	c.backoff = time.Millisecond
	return c
}

// fixture answers one GET path with a file recorded from NetBird 0.86.0.
func fixture(t *testing.T, path, file string) *Client {
	t.Helper()
	data, err := os.ReadFile("testdata/" + file)
	if err != nil {
		t.Fatal(err)
	}
	return testClient(t, nil, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != path || r.Header.Get("Authorization") != "Token test-token" {
			t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
		}
		w.Write(data)
	})
}

func one[T any](t *testing.T, list []T, err error) T {
	t.Helper()
	if err != nil || len(list) == 0 {
		t.Fatalf("got %d objects, err %v", len(list), err)
	}
	return list[0]
}

func TestDecodeFixtures(t *testing.T) {
	ctx := t.Context()

	peers, err := fixture(t, "/api/peers", "peers.json").ListPeers(ctx)
	peer := one(t, peers, err)
	if len(peers) != 2 || !peer.Connected || peer.IP == "" || peer.Version != "0.86.0" || peer.LastSeen.IsZero() || len(peer.Groups) == 0 {
		t.Errorf("peers: %+v", peers)
	}

	groups, err := fixture(t, "/api/groups", "groups.json").ListGroups(ctx)
	one(t, groups, err)
	for _, g := range groups {
		if g.ID == "" || g.Name == "" || len(g.Peers) != g.PeersCount || len(g.Request().Peers) != g.PeersCount {
			t.Errorf("group: %+v", g)
		}
	}

	keys, err := fixture(t, "/api/setup-keys", "setup_keys.json").ListSetupKeys(ctx)
	if k := one(t, keys, err); k.Type != SetupKeyReusable || !k.Valid || k.UsedTimes != 2 || !strings.HasSuffix(k.Key, "****") {
		t.Errorf("setup key: %+v", k)
	}

	policies, err := fixture(t, "/api/policies", "policies.json").ListPolicies(ctx)
	if p := one(t, policies, err); p.Name != "Default" || len(p.Rules) != 1 || p.Rules[0].Protocol != "all" ||
		!p.Rules[0].Bidirectional || len(p.Request().Rules[0].Sources) != 1 {
		t.Errorf("policy: %+v", p)
	}

	routes, err := fixture(t, "/api/routes", "routes.json").ListRoutes(ctx)
	if r := one(t, routes, err); r.ID == "" || r.NetworkID != "route-a" || r.Network != "192.0.2.0/24" || r.Peer == "" || !r.Masquerade {
		t.Errorf("route: %+v", r)
	}

	networks, err := fixture(t, "/api/networks", "networks.json").ListNetworks(ctx)
	if n := one(t, networks, err); n.Name != "site-a" || len(n.Resources) != 1 || len(n.Routers) != 1 {
		t.Errorf("network: %+v", n)
	}
	resources, err := fixture(t, "/api/networks/n1/resources", "network_resources.json").ListNetworkResources(ctx, "n1")
	if r := one(t, resources, err); r.Type != "subnet" || r.Address != "198.51.100.0/24" || len(r.Request().Groups) == 0 {
		t.Errorf("network resource: %+v", r)
	}
	routers, err := fixture(t, "/api/networks/n1/routers", "network_routers.json").ListNetworkRouters(ctx, "n1")
	if r := one(t, routers, err); r.ID == "" || r.Peer == "" || r.Metric != 100 {
		t.Errorf("network router: %+v", r)
	}

	events, err := fixture(t, "/api/events/audit", "events.json").ListAuditEvents(ctx)
	if e := one(t, events, err); e.ActivityCode == "" || e.Timestamp.IsZero() || e.InitiatorName != "Lab Admin" {
		t.Errorf("event: %+v", e)
	}

	account, err := fixture(t, "/api/accounts", "accounts.json").GetAccount(ctx)
	if err != nil || !account.Settings.LazyConnectionEnabled || account.Settings.PeerLoginExpiration != 86400 || account.RawSettings["extra"] == nil {
		t.Errorf("account: %+v, err %v", account, err)
	}
}

func TestWriteIsAudited(t *testing.T) {
	rec := &recorder{}
	c := testClient(t, rec, func(w http.ResponseWriter, r *http.Request) {
		if len(rec.changes) != 1 || len(rec.results) != 0 {
			t.Error("request sent before the auditor was told")
		}
		body, _ := io.ReadAll(r.Body)
		if r.Method != http.MethodPost || r.URL.Path != "/api/setup-keys" || !json.Valid(body) {
			t.Errorf("unexpected request %s %s %s", r.Method, r.URL.Path, body)
		}
		io.WriteString(w, `{"id":"k1","key":"SECRET-KEY"}`)
	})
	key, err := c.CreateSetupKey(t.Context(), CreateSetupKeyRequest{Name: "n"})
	if err != nil || key.Key != "SECRET-KEY" {
		t.Fatalf("key %+v, err %v", key, err)
	}
	if ch := rec.changes[0]; ch.Action != "setup_key.create" || ch.Method != http.MethodPost || !strings.Contains(string(ch.Request), `"name":"n"`) {
		t.Errorf("change: %+v", ch)
	}
	if !reflect.DeepEqual(rec.results, []Result{{ID: "k1"}}) {
		t.Errorf("results: %+v", rec.results)
	}
}

func TestFailedWriteIsAudited(t *testing.T) {
	rec := &recorder{}
	c := testClient(t, rec, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		io.WriteString(w, `{"message":"route not found","code":404}`)
	})
	err := c.DeleteRoute(t.Context(), "r1")
	if !IsNotFound(err) || !strings.Contains(err.Error(), "route not found") {
		t.Errorf("err = %v", err)
	}
	if len(rec.results) != 1 || rec.results[0].Err != err || rec.changes[0].Path != "/api/routes/r1" {
		t.Errorf("audit: %+v %+v", rec.changes, rec.results)
	}
}

// None of these calls may reach the server.
func TestNotSent(t *testing.T) {
	refused := errors.New("disk full")
	ok := &recorder{}
	cases := map[string]struct {
		auditor Auditor
		call    func(*Client) error
		want    error
	}{
		"no auditor":      {nil, func(c *Client) error { return c.DeleteGroup(t.Context(), "g") }, ErrNoAuditor},
		"auditor refuses": {&recorder{refuse: refused}, func(c *Client) error { return c.DeleteGroup(t.Context(), "g") }, refused},
		"empty ID":        {ok, func(c *Client) error { return c.DeleteGroup(t.Context(), "") }, nil},
		"dot ID":          {ok, func(c *Client) error { return c.DeleteNetworkRouter(t.Context(), "..", "r") }, nil},
		"group without members": {ok, func(c *Client) error {
			_, err := c.UpdateGroup(t.Context(), "g", GroupRequest{Name: "renamed"})
			return err
		}, nil},
		"key without groups": {ok, func(c *Client) error {
			_, err := c.UpdateSetupKey(t.Context(), "k", SetupKeyRequest{Revoked: true})
			return err
		}, nil},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			c := testClient(t, tc.auditor, func(http.ResponseWriter, *http.Request) { t.Error("request was sent") })
			err := tc.call(c)
			if err == nil || (tc.want != nil && !errors.Is(err, tc.want)) {
				t.Errorf("err = %v, want %v", err, tc.want)
			}
		})
	}
	if len(ok.changes) != 0 {
		t.Errorf("audited calls that were not sent: %+v", ok.changes)
	}
}

func TestRetry(t *testing.T) {
	read := func(c *Client) error { _, err := c.ListGroups(t.Context()); return err }
	write := func(c *Client) error { _, err := c.CreateNetwork(t.Context(), NetworkRequest{Name: "n"}); return err }
	cases := map[string]struct {
		call      func(*Client) error
		status    int // answered twice before a success; 0 drops the connection
		wantCalls int32
		wantErr   bool
	}{
		"read 503":           {read, 503, 3, false},
		"read 429":           {read, 429, 3, false},
		"read dropped":       {read, 0, 3, false},
		"read 500":           {read, 500, 1, true},
		"read 401":           {read, 401, 1, true},
		"write rate limited": {write, 429, 3, false},
		"write 503":          {write, 503, 1, true},
		"write dropped":      {write, 0, 1, true},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			var calls atomic.Int32
			rec := &recorder{}
			c := testClient(t, rec, func(w http.ResponseWriter, r *http.Request) {
				if r.Method == http.MethodPost {
					if body, _ := io.ReadAll(r.Body); len(body) == 0 {
						t.Error("request body is missing")
					}
				}
				switch {
				case calls.Add(1) > 2 && r.Method == http.MethodGet:
					io.WriteString(w, `[]`)
				case calls.Load() > 2:
					io.WriteString(w, `{"id":"n1"}`)
				case tc.status == 0:
					panic(http.ErrAbortHandler)
				default:
					w.WriteHeader(tc.status)
				}
			})
			if err := tc.call(c); (err != nil) != tc.wantErr {
				t.Errorf("err = %v, want error: %v", err, tc.wantErr)
			}
			if calls.Load() != tc.wantCalls {
				t.Errorf("%d calls, want %d", calls.Load(), tc.wantCalls)
			}
			if len(rec.changes) != len(rec.results) || len(rec.changes) > 1 {
				t.Errorf("%d changes, %d results", len(rec.changes), len(rec.results))
			}
		})
	}
}

func TestRetryStops(t *testing.T) {
	var calls atomic.Int32
	c := testClient(t, nil, func(w http.ResponseWriter, _ *http.Request) {
		calls.Add(1)
		w.WriteHeader(http.StatusServiceUnavailable)
	})
	var apiErr *APIError
	if _, err := c.ListPeers(t.Context()); !errors.As(err, &apiErr) || calls.Load() != maxAttempts {
		t.Errorf("err = %v after %d calls", err, calls.Load())
	}

	c.backoff = time.Hour
	ctx, cancel := context.WithTimeout(t.Context(), 50*time.Millisecond)
	defer cancel()
	if _, err := c.ListPeers(ctx); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("err = %v, want deadline exceeded", err)
	}
}

func TestRedirectIsAnError(t *testing.T) {
	c := testClient(t, &recorder{}, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Errorf("redirect was followed with %s", r.Method)
		}
		http.Redirect(w, r, "/elsewhere", http.StatusMovedPermanently)
	})
	if _, err := c.CreateNetwork(t.Context(), NetworkRequest{Name: "n"}); err == nil || !strings.Contains(err.Error(), "/elsewhere") {
		t.Errorf("err = %v", err)
	}
}

func TestCreateDisabledNetworkRouter(t *testing.T) {
	rec := &recorder{}
	updateStatus := http.StatusOK
	c := testClient(t, rec, func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			io.WriteString(w, `{"id":"r1","enabled":true}`)
			return
		}
		w.WriteHeader(updateStatus)
		io.WriteString(w, `{"id":"r1","enabled":false}`)
	})
	router, err := c.CreateNetworkRouter(t.Context(), "n1", NetworkRouterRequest{Peer: "p1", Metric: 1})
	if err != nil || router.Enabled || len(rec.results) != 2 || rec.changes[1].Path != "/api/networks/n1/routers/r1" {
		t.Errorf("router %+v, err %v, changes %+v", router, err, rec.changes)
	}
	updateStatus = http.StatusInternalServerError
	router, err = c.CreateNetworkRouter(t.Context(), "n1", NetworkRouterRequest{Peer: "p1", Metric: 1})
	if err == nil || router.ID != "r1" {
		t.Errorf("router %+v, err %v", router, err)
	}
}

func TestUpdateAccountSettingsKeepsOthers(t *testing.T) {
	data, err := os.ReadFile("testdata/accounts.json")
	if err != nil {
		t.Fatal(err)
	}
	var accounts []struct {
		Settings map[string]any `json:"settings"`
	}
	if err := json.Unmarshal(data, &accounts); err != nil {
		t.Fatal(err)
	}
	want := accounts[0].Settings
	want["peer_login_expiration"] = float64(7200)

	c := testClient(t, &recorder{}, func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet {
			w.Write(data)
			return
		}
		var got struct {
			Settings map[string]any `json:"settings"`
		}
		if err := json.NewDecoder(r.Body).Decode(&got); err != nil || !reflect.DeepEqual(got.Settings, want) {
			t.Errorf("settings sent: %+v, err %v", got.Settings, err)
		}
		io.WriteString(w, `{"id":"a1"}`)
	})
	if _, err := c.UpdateAccountSettings(t.Context(), map[string]any{"peer_login_expiration": 7200}); err != nil {
		t.Error(err)
	}
	if _, err := c.UpdateAccountSettings(t.Context(), map[string]any{"peer_login_expiraton": 1}); err == nil {
		t.Error("misspelled setting was accepted")
	}
}

func TestNewRejectsBadConfig(t *testing.T) {
	for _, u := range []string{"", "netbird.example.com", "ftp://netbird.example.com", "https://user:hunter2@netbird.example.com"} {
		_, err := New(Config{BaseURL: u, Token: "t"})
		if err == nil || strings.Contains(err.Error(), "hunter2") {
			t.Errorf("%q: err = %v", u, err)
		}
	}
	if _, err := New(Config{BaseURL: "https://netbird.example.com"}); err == nil {
		t.Error("empty token was accepted")
	}
}
