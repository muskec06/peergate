package netbird

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/http"
)

// None of the list calls below is paginated in NetBird 0.86.0: each returns
// everything the server has to give.

// ListPeers returns all peers.
func (c *Client) ListPeers(ctx context.Context) ([]Peer, error) {
	return get[[]Peer](ctx, c, "peers")
}

// GetPeer returns one peer.
func (c *Client) GetPeer(ctx context.Context, id string) (Peer, error) {
	return get[Peer](ctx, c, "peers", id)
}

// UpdatePeer replaces a peer.
func (c *Client) UpdatePeer(ctx context.Context, id string, req PeerRequest) (Peer, error) {
	return send[Peer](ctx, c, "peer.update", http.MethodPut, req, "peers", id)
}

// DeletePeer deletes a peer.
func (c *Client) DeletePeer(ctx context.Context, id string) error {
	return c.delete(ctx, "peer.delete", "peers", id)
}

// ListGroups returns all groups.
func (c *Client) ListGroups(ctx context.Context) ([]Group, error) {
	return get[[]Group](ctx, c, "groups")
}

// GetGroup returns one group.
func (c *Client) GetGroup(ctx context.Context, id string) (Group, error) {
	return get[Group](ctx, c, "groups", id)
}

// CreateGroup creates a group.
func (c *Client) CreateGroup(ctx context.Context, req GroupRequest) (Group, error) {
	return send[Group](ctx, c, "group.create", http.MethodPost, req, "groups")
}

// UpdateGroup replaces a group. Peers and Resources must not be nil:
// NetBird would silently empty the group. Pass empty slices to do that on purpose.
func (c *Client) UpdateGroup(ctx context.Context, id string, req GroupRequest) (Group, error) {
	if req.Peers == nil || req.Resources == nil {
		return Group{}, errors.New("netbird: group update needs explicit Peers and Resources")
	}
	return send[Group](ctx, c, "group.update", http.MethodPut, req, "groups", id)
}

// DeleteGroup deletes a group.
func (c *Client) DeleteGroup(ctx context.Context, id string) error {
	return c.delete(ctx, "group.delete", "groups", id)
}

// ListSetupKeys returns all setup keys.
func (c *Client) ListSetupKeys(ctx context.Context) ([]SetupKey, error) {
	return get[[]SetupKey](ctx, c, "setup-keys")
}

// GetSetupKey returns one setup key.
func (c *Client) GetSetupKey(ctx context.Context, id string) (SetupKey, error) {
	return get[SetupKey](ctx, c, "setup-keys", id)
}

// CreateSetupKey creates a setup key. Only this answer holds the usable key.
func (c *Client) CreateSetupKey(ctx context.Context, req CreateSetupKeyRequest) (SetupKey, error) {
	return send[SetupKey](ctx, c, "setup_key.create", http.MethodPost, req, "setup-keys")
}

// UpdateSetupKey replaces the revoked flag and the groups of a setup key.
// AutoGroups must not be nil, for the same reason as in UpdateGroup.
func (c *Client) UpdateSetupKey(ctx context.Context, id string, req SetupKeyRequest) (SetupKey, error) {
	if req.AutoGroups == nil {
		return SetupKey{}, errors.New("netbird: setup key update needs explicit AutoGroups")
	}
	return send[SetupKey](ctx, c, "setup_key.update", http.MethodPut, req, "setup-keys", id)
}

// DeleteSetupKey deletes a setup key.
func (c *Client) DeleteSetupKey(ctx context.Context, id string) error {
	return c.delete(ctx, "setup_key.delete", "setup-keys", id)
}

// ListPolicies returns all policies.
func (c *Client) ListPolicies(ctx context.Context) ([]Policy, error) {
	return get[[]Policy](ctx, c, "policies")
}

// GetPolicy returns one policy.
func (c *Client) GetPolicy(ctx context.Context, id string) (Policy, error) {
	return get[Policy](ctx, c, "policies", id)
}

// CreatePolicy creates a policy.
func (c *Client) CreatePolicy(ctx context.Context, req PolicyRequest) (Policy, error) {
	return send[Policy](ctx, c, "policy.create", http.MethodPost, req, "policies")
}

// UpdatePolicy replaces a policy.
func (c *Client) UpdatePolicy(ctx context.Context, id string, req PolicyRequest) (Policy, error) {
	return send[Policy](ctx, c, "policy.update", http.MethodPut, req, "policies", id)
}

// DeletePolicy deletes a policy.
func (c *Client) DeletePolicy(ctx context.Context, id string) error {
	return c.delete(ctx, "policy.delete", "policies", id)
}

// ListRoutes returns all routes.
func (c *Client) ListRoutes(ctx context.Context) ([]Route, error) {
	return get[[]Route](ctx, c, "routes")
}

// GetRoute returns one route.
func (c *Client) GetRoute(ctx context.Context, id string) (Route, error) {
	return get[Route](ctx, c, "routes", id)
}

// CreateRoute creates a route.
func (c *Client) CreateRoute(ctx context.Context, req RouteRequest) (Route, error) {
	return send[Route](ctx, c, "route.create", http.MethodPost, req, "routes")
}

// UpdateRoute replaces a route.
func (c *Client) UpdateRoute(ctx context.Context, id string, req RouteRequest) (Route, error) {
	return send[Route](ctx, c, "route.update", http.MethodPut, req, "routes", id)
}

// DeleteRoute deletes a route.
func (c *Client) DeleteRoute(ctx context.Context, id string) error {
	return c.delete(ctx, "route.delete", "routes", id)
}

// ListNetworks returns all networks.
func (c *Client) ListNetworks(ctx context.Context) ([]Network, error) {
	return get[[]Network](ctx, c, "networks")
}

// GetNetwork returns one network.
func (c *Client) GetNetwork(ctx context.Context, id string) (Network, error) {
	return get[Network](ctx, c, "networks", id)
}

// CreateNetwork creates a network.
func (c *Client) CreateNetwork(ctx context.Context, req NetworkRequest) (Network, error) {
	return send[Network](ctx, c, "network.create", http.MethodPost, req, "networks")
}

// UpdateNetwork replaces a network.
func (c *Client) UpdateNetwork(ctx context.Context, id string, req NetworkRequest) (Network, error) {
	return send[Network](ctx, c, "network.update", http.MethodPut, req, "networks", id)
}

// DeleteNetwork deletes a network.
func (c *Client) DeleteNetwork(ctx context.Context, id string) error {
	return c.delete(ctx, "network.delete", "networks", id)
}

// ListNetworkResources returns the resources of a network.
func (c *Client) ListNetworkResources(ctx context.Context, networkID string) ([]NetworkResource, error) {
	return get[[]NetworkResource](ctx, c, "networks", networkID, "resources")
}

// GetNetworkResource returns one network resource.
func (c *Client) GetNetworkResource(ctx context.Context, networkID string, id string) (NetworkResource, error) {
	return get[NetworkResource](ctx, c, "networks", networkID, "resources", id)
}

// CreateNetworkResource creates a network resource.
func (c *Client) CreateNetworkResource(ctx context.Context, networkID string, req NetworkResourceRequest) (NetworkResource, error) {
	return send[NetworkResource](ctx, c, "network_resource.create", http.MethodPost, req, "networks", networkID, "resources")
}

// UpdateNetworkResource replaces a network resource.
func (c *Client) UpdateNetworkResource(ctx context.Context, networkID string, id string, req NetworkResourceRequest) (NetworkResource, error) {
	return send[NetworkResource](ctx, c, "network_resource.update", http.MethodPut, req, "networks", networkID, "resources", id)
}

// DeleteNetworkResource deletes a network resource.
func (c *Client) DeleteNetworkResource(ctx context.Context, networkID string, id string) error {
	return c.delete(ctx, "network_resource.delete", "networks", networkID, "resources", id)
}

// ListNetworkRouters returns the routers of a network.
func (c *Client) ListNetworkRouters(ctx context.Context, networkID string) ([]NetworkRouter, error) {
	return get[[]NetworkRouter](ctx, c, "networks", networkID, "routers")
}

// GetNetworkRouter returns one network router.
func (c *Client) GetNetworkRouter(ctx context.Context, networkID string, id string) (NetworkRouter, error) {
	return get[NetworkRouter](ctx, c, "networks", networkID, "routers", id)
}

// CreateNetworkRouter creates a network router. NetBird 0.86.0 ignores
// Enabled == false here, so a disabled router takes a second, audited call and
// is enabled for a moment. If that call fails, the created router is returned
// together with the error.
func (c *Client) CreateNetworkRouter(ctx context.Context, networkID string, req NetworkRouterRequest) (NetworkRouter, error) {
	router, err := send[NetworkRouter](ctx, c, "network_router.create", http.MethodPost, req, "networks", networkID, "routers")
	if err != nil || router.Enabled == req.Enabled {
		return router, err
	}
	updated, err := c.UpdateNetworkRouter(ctx, networkID, router.ID, req)
	if err != nil {
		return router, fmt.Errorf("network router %s was created, but is enabled: %w", router.ID, err)
	}
	return updated, nil
}

// UpdateNetworkRouter replaces a network router.
func (c *Client) UpdateNetworkRouter(ctx context.Context, networkID string, id string, req NetworkRouterRequest) (NetworkRouter, error) {
	return send[NetworkRouter](ctx, c, "network_router.update", http.MethodPut, req, "networks", networkID, "routers", id)
}

// DeleteNetworkRouter deletes a network router.
func (c *Client) DeleteNetworkRouter(ctx context.Context, networkID string, id string) error {
	return c.delete(ctx, "network_router.delete", "networks", networkID, "routers", id)
}

// ListAuditEvents returns NetBird's own audit log, newest first.
func (c *Client) ListAuditEvents(ctx context.Context) ([]Event, error) {
	return get[[]Event](ctx, c, "events", "audit")
}

// GetAccount returns the account; a self-hosted deployment has exactly one.
func (c *Client) GetAccount(ctx context.Context) (Account, error) {
	accounts, err := get[[]Account](ctx, c, "accounts")
	if err != nil {
		return Account{}, err
	}
	if len(accounts) != 1 {
		return Account{}, fmt.Errorf("netbird: expected one account, got %d", len(accounts))
	}
	return accounts[0], nil
}

// UpdateAccountSettings changes the given settings (API field name to value)
// and keeps all others. NetBird replaces the settings as a whole, so they are
// read first; two updates at the same time can overwrite each other.
func (c *Client) UpdateAccountSettings(ctx context.Context, changes map[string]any) (Account, error) {
	account, err := c.GetAccount(ctx)
	if err != nil {
		return Account{}, err
	}
	settings := maps.Clone(account.RawSettings)
	for name, value := range changes {
		// NetBird ignores unknown names, so a typing error would go unnoticed.
		if _, ok := settings[name]; !ok {
			return Account{}, fmt.Errorf("netbird: unknown account setting %q", name)
		}
		if settings[name], err = json.Marshal(value); err != nil {
			return Account{}, fmt.Errorf("netbird: account setting %q: %w", name, err)
		}
	}
	return send[Account](ctx, c, "account.update", http.MethodPut, map[string]any{"settings": settings}, "accounts", account.ID)
}
