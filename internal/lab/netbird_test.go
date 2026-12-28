//go:build lab

package lab

import (
	"bufio"
	"context"
	"encoding/json"
	"os"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/muskec06/peergate/internal/netbird"
)

// auditLog records what the client announces.
type auditLog struct{ actions []string }

func (l *auditLog) Begin(_ context.Context, c netbird.Change) (func(netbird.Result), error) {
	return func(r netbird.Result) {
		if r.Err == nil {
			l.actions = append(l.actions, c.Action)
		}
	}, nil
}

// labClient builds a client from the file written by scripts/lab.sh up.
func labClient(t *testing.T) (*netbird.Client, *auditLog) {
	t.Helper()
	f, err := os.Open("../../data/lab/lab.env")
	if err != nil {
		t.Fatalf("%v (is the lab up? scripts/lab.sh up)", err)
	}
	defer f.Close()
	env := map[string]string{}
	for sc := bufio.NewScanner(f); sc.Scan(); {
		if k, v, ok := strings.Cut(sc.Text(), "="); ok {
			env[k] = v
		}
	}
	audit := &auditLog{}
	c, err := netbird.New(netbird.Config{BaseURL: env["LAB_API_URL"], Token: env["LAB_API_TOKEN"], Auditor: audit})
	if err != nil {
		t.Fatal(err)
	}
	return c, audit
}

func check(t *testing.T, what string, err error) {
	t.Helper()
	if err != nil {
		t.Fatalf("%s: %v", what, err)
	}
}

func same(t *testing.T, what string, got, want any) {
	t.Helper()
	if !reflect.DeepEqual(got, want) {
		t.Errorf("%s changed:\n got %+v\nwant %+v", what, got, want)
	}
}

func TestListPeers(t *testing.T) {
	c, _ := labClient(t)
	peers, err := c.ListPeers(t.Context())
	check(t, "list peers", err)
	// Others may be there from scripts/enroll-test.sh.
	names := map[string]bool{}
	for _, p := range peers {
		names[p.Name] = p.Connected && p.IP != "" && !p.LastSeen.IsZero()
	}
	if !names["lab-client-a"] || !names["lab-client-b"] {
		t.Fatalf("want two connected lab clients, got %+v", peers)
	}
	// An update built from the current peer must keep it as it is.
	updated, err := c.UpdatePeer(t.Context(), peers[0].ID, peers[0].Request())
	check(t, "update peer", err)
	same(t, "peer IP", updated.IP, peers[0].IP)
	same(t, "peer request", updated.Request(), peers[0].Request())
}

// TestObjects creates, updates and deletes one object of each kind. All of them
// are disabled or empty, so the lab network itself is not affected.
func TestObjects(t *testing.T) {
	c, audit := labClient(t)
	ctx := t.Context()
	cleanup := func(what string, del func(context.Context) error) {
		t.Cleanup(func() {
			// t.Context() is already cancelled here.
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			if err := del(ctx); err != nil {
				t.Errorf("delete %s: %v", what, err)
			}
		})
	}
	peers, err := c.ListPeers(ctx)
	check(t, "list peers", err)
	if len(peers) == 0 {
		t.Fatal("the lab has no peers")
	}

	group, err := c.CreateGroup(ctx, netbird.GroupRequest{Name: "it-group", Peers: []string{peers[0].ID}})
	check(t, "create group", err)
	cleanup("group", func(ctx context.Context) error { return c.DeleteGroup(ctx, group.ID) })
	_, err = c.UpdateGroup(ctx, group.ID, group.Request())
	check(t, "update group", err)
	got, err := c.GetGroup(ctx, group.ID)
	check(t, "get group", err)
	same(t, "group", got.Request(), group.Request())
	if len(got.Peers) != 1 {
		t.Errorf("group has %d peers, want 1", len(got.Peers))
	}

	key, err := c.CreateSetupKey(ctx, netbird.CreateSetupKeyRequest{
		Name: "it-key", Type: netbird.SetupKeyOneOff, ExpiresIn: 86400, AutoGroups: []string{group.ID}, UsageLimit: 1,
	})
	check(t, "create setup key", err)
	cleanup("setup key", func(ctx context.Context) error { return c.DeleteSetupKey(ctx, key.ID) })
	if key.Key == "" || strings.Contains(key.Key, "*") {
		t.Error("new setup key is empty or masked")
	}
	revoke := key.Request()
	revoke.Revoked = true
	_, err = c.UpdateSetupKey(ctx, key.ID, revoke)
	check(t, "revoke setup key", err)
	gotKey, err := c.GetSetupKey(ctx, key.ID)
	check(t, "get setup key", err)
	same(t, "setup key", gotKey.Request(), revoke)

	policy, err := c.CreatePolicy(ctx, netbird.PolicyRequest{Name: "it-policy", Rules: []netbird.PolicyRuleRequest{{
		RuleBase: netbird.RuleBase{
			Name: "it-rule", Action: "accept", Protocol: "tcp", Bidirectional: false,
			PortRanges: []netbird.PortRange{{Start: 8000, End: 8010}},
		},
		Sources: []string{group.ID}, Destinations: []string{group.ID},
	}}})
	check(t, "create policy", err)
	cleanup("policy", func(ctx context.Context) error { return c.DeletePolicy(ctx, policy.ID) })
	_, err = c.UpdatePolicy(ctx, policy.ID, policy.Request())
	check(t, "update policy", err)
	gotPolicy, err := c.GetPolicy(ctx, policy.ID)
	check(t, "get policy", err)
	same(t, "policy", gotPolicy.Request(), policy.Request())
	if len(gotPolicy.Rules) != 1 || len(gotPolicy.Rules[0].PortRanges) != 1 {
		t.Errorf("policy rules: %+v", gotPolicy.Rules)
	}

	route, err := c.CreateRoute(ctx, netbird.RouteRequest{
		NetworkID: "it-route", Description: "test", Peer: peers[0].ID, Network: "192.0.2.0/24", Metric: 100, Groups: []string{group.ID},
	})
	check(t, "create route", err)
	cleanup("route", func(ctx context.Context) error { return c.DeleteRoute(ctx, route.ID) })
	_, err = c.UpdateRoute(ctx, route.ID, route.RouteRequest)
	check(t, "update route", err)
	gotRoute, err := c.GetRoute(ctx, route.ID)
	check(t, "get route", err)
	same(t, "route", gotRoute, route)

	network, err := c.CreateNetwork(ctx, netbird.NetworkRequest{Name: "it-network", Description: "test"})
	check(t, "create network", err)
	cleanup("network", func(ctx context.Context) error { return c.DeleteNetwork(ctx, network.ID) })
	resource, err := c.CreateNetworkResource(ctx, network.ID, netbird.NetworkResourceRequest{
		Name: "it-resource", Address: "198.51.100.0/24", Groups: []string{group.ID},
	})
	check(t, "create network resource", err)
	cleanup("network resource", func(ctx context.Context) error { return c.DeleteNetworkResource(ctx, network.ID, resource.ID) })
	_, err = c.UpdateNetworkResource(ctx, network.ID, resource.ID, resource.Request())
	check(t, "update network resource", err)
	gotResource, err := c.GetNetworkResource(ctx, network.ID, resource.ID)
	check(t, "get network resource", err)
	same(t, "network resource", gotResource.Request(), resource.Request())
	router, err := c.CreateNetworkRouter(ctx, network.ID, netbird.NetworkRouterRequest{Peer: peers[0].ID, Metric: 100})
	check(t, "create network router", err)
	if router.Enabled {
		t.Error("router was to be created disabled")
	}
	cleanup("network router", func(ctx context.Context) error { return c.DeleteNetworkRouter(ctx, network.ID, router.ID) })
	_, err = c.UpdateNetworkRouter(ctx, network.ID, router.ID, router.NetworkRouterRequest)
	check(t, "update network router", err)
	gotRouter, err := c.GetNetworkRouter(ctx, network.ID, router.ID)
	check(t, "get network router", err)
	same(t, "network router", gotRouter, router)
	gotNetwork, err := c.GetNetwork(ctx, network.ID)
	check(t, "get network", err)
	if len(gotNetwork.Routers) != 1 || len(gotNetwork.Resources) != 1 {
		t.Errorf("network: %+v", gotNetwork)
	}

	// The disabled router took an extra update, see CreateNetworkRouter.
	if len(audit.actions) != 14 {
		t.Errorf("audited %d calls, want 14: %v", len(audit.actions), audit.actions)
	}
	events, err := c.ListAuditEvents(ctx)
	check(t, "list audit events", err)
	found := false
	for _, e := range events {
		found = found || (e.ActivityCode == "group.add" && e.TargetID == group.ID)
	}
	if !found {
		t.Error("NetBird's audit log has no entry for the new group")
	}

	_, err = c.GetGroup(ctx, "does-not-exist")
	if !netbird.IsNotFound(err) {
		t.Errorf("missing group: got %v, want a 404", err)
	}
}

func TestAccountSettings(t *testing.T) {
	c, _ := labClient(t)
	before, err := c.GetAccount(t.Context())
	check(t, "get account", err)
	want := before.Settings.PeerLoginExpiration + 60
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if _, err := c.UpdateAccountSettings(ctx, map[string]any{"peer_login_expiration": want - 60}); err != nil {
			t.Errorf("restore settings: %v", err)
		}
	})
	_, err = c.UpdateAccountSettings(t.Context(), map[string]any{"peer_login_expiration": want})
	check(t, "update settings", err)
	after, err := c.GetAccount(t.Context())
	check(t, "get account", err)
	if after.Settings.PeerLoginExpiration != want {
		t.Errorf("peer_login_expiration = %d, want %d", after.Settings.PeerLoginExpiration, want)
	}
	// Every other setting must survive, including those peergate has no type for.
	delete(before.RawSettings, "peer_login_expiration")
	delete(after.RawSettings, "peer_login_expiration")
	a, _ := json.Marshal(after.RawSettings)
	b, _ := json.Marshal(before.RawSettings)
	same(t, "other settings", string(a), string(b))
}
