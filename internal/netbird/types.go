package netbird

import (
	"encoding/json"
	"time"
)

// Field names follow the OpenAPI document of NetBird 0.86.0
// (shared/management/http/api/openapi.yml). Only fields peergate can use are listed.

// Ref is the short form of an object inside another one.
type Ref struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// Peer is a device in the network.
type Peer struct {
	ID                          string     `json:"id"`
	Name                        string     `json:"name"`
	Hostname                    string     `json:"hostname"`
	DNSLabel                    string     `json:"dns_label"`
	IP                          string     `json:"ip"`
	IPv6                        string     `json:"ipv6"`
	ConnectionIP                string     `json:"connection_ip"`
	Connected                   bool       `json:"connected"` // to the management server
	LastSeen                    time.Time  `json:"last_seen"`
	LastLogin                   time.Time  `json:"last_login"`
	CreatedAt                   time.Time  `json:"created_at"`
	OS                          string     `json:"os"`
	KernelVersion               string     `json:"kernel_version"`
	Version                     string     `json:"version"`
	SerialNumber                string     `json:"serial_number"`
	UserID                      string     `json:"user_id"`
	Groups                      []GroupRef `json:"groups"`
	SSHEnabled                  bool       `json:"ssh_enabled"`
	LoginExpirationEnabled      bool       `json:"login_expiration_enabled"`
	LoginExpired                bool       `json:"login_expired"`
	InactivityExpirationEnabled bool       `json:"inactivity_expiration_enabled"`
	ApprovalRequired            bool       `json:"approval_required"`
	Ephemeral                   bool       `json:"ephemeral"`
}

// PeerRequest updates a peer. Nil or empty optional fields keep their value.
type PeerRequest struct {
	Name                        string `json:"name"`
	SSHEnabled                  bool   `json:"ssh_enabled"`
	LoginExpirationEnabled      bool   `json:"login_expiration_enabled"`
	InactivityExpirationEnabled bool   `json:"inactivity_expiration_enabled"`
	ApprovalRequired            *bool  `json:"approval_required,omitempty"`
	IP                          string `json:"ip,omitempty"`
	IPv6                        string `json:"ipv6,omitempty"`
}

// Request returns an update that changes nothing.
func (p Peer) Request() PeerRequest {
	return PeerRequest{
		Name:                        p.Name,
		SSHEnabled:                  p.SSHEnabled,
		LoginExpirationEnabled:      p.LoginExpirationEnabled,
		InactivityExpirationEnabled: p.InactivityExpirationEnabled,
	}
}

// GroupRef is a group as listed in a peer, policy rule or network resource.
type GroupRef struct {
	ID             string `json:"id"`
	Name           string `json:"name"`
	PeersCount     int    `json:"peers_count"`
	ResourcesCount int    `json:"resources_count"`
	Issued         string `json:"issued"`
}

// Resource points to a network resource or peer.
type Resource struct {
	ID   string `json:"id"`
	Type string `json:"type"` // host, subnet, domain, peer or exit_node
}

// Group is a set of peers and network resources.
type Group struct {
	GroupRef
	Peers     []Ref      `json:"peers"`
	Resources []Resource `json:"resources"`
}

// GroupRequest creates or replaces a group.
type GroupRequest struct {
	Name      string     `json:"name"`
	Peers     []string   `json:"peers"` // peer IDs
	Resources []Resource `json:"resources"`
}

// Request returns an update that changes nothing.
func (g Group) Request() GroupRequest {
	r := GroupRequest{Name: g.Name, Peers: make([]string, 0, len(g.Peers)), Resources: append([]Resource{}, g.Resources...)}
	for _, p := range g.Peers {
		r.Peers = append(r.Peers, p.ID)
	}
	return r
}

// Setup key types.
const (
	SetupKeyReusable = "reusable"
	SetupKeyOneOff   = "one-off"
)

// SetupKey enrolls devices. Key is complete only in the answer to
// CreateSetupKey and masked everywhere else.
type SetupKey struct {
	ID                  string    `json:"id"`
	Name                string    `json:"name"`
	Key                 string    `json:"key"`
	Type                string    `json:"type"`
	State               string    `json:"state"`
	Valid               bool      `json:"valid"`
	Revoked             bool      `json:"revoked"`
	Expires             time.Time `json:"expires"`
	LastUsed            time.Time `json:"last_used"`
	UpdatedAt           time.Time `json:"updated_at"`
	UsedTimes           int       `json:"used_times"`
	UsageLimit          int       `json:"usage_limit"`
	AutoGroups          []string  `json:"auto_groups"`
	Ephemeral           bool      `json:"ephemeral"`
	AllowExtraDNSLabels bool      `json:"allow_extra_dns_labels"`
}

// CreateSetupKeyRequest creates a setup key.
type CreateSetupKeyRequest struct {
	Name                string   `json:"name"`
	Type                string   `json:"type"`
	ExpiresIn           int      `json:"expires_in"`  // seconds, one day to one year
	AutoGroups          []string `json:"auto_groups"` // group IDs
	UsageLimit          int      `json:"usage_limit"` // 0 means unlimited
	Ephemeral           bool     `json:"ephemeral"`
	AllowExtraDNSLabels bool     `json:"allow_extra_dns_labels"`
}

// SetupKeyRequest updates a setup key; its other properties cannot change.
type SetupKeyRequest struct {
	Revoked    bool     `json:"revoked"`
	AutoGroups []string `json:"auto_groups"`
}

// Request returns an update that changes nothing.
func (k SetupKey) Request() SetupKeyRequest {
	return SetupKeyRequest{Revoked: k.Revoked, AutoGroups: append([]string{}, k.AutoGroups...)}
}

// PortRange is an inclusive range of ports.
type PortRange struct {
	Start int `json:"start"`
	End   int `json:"end"`
}

// RuleBase holds the policy rule fields that are the same in answers and requests.
type RuleBase struct {
	ID            string `json:"id,omitempty"`
	Name          string `json:"name"`
	Description   string `json:"description,omitempty"`
	Enabled       bool   `json:"enabled"`
	Action        string `json:"action"` // accept or drop
	Bidirectional bool   `json:"bidirectional"`
	Protocol      string `json:"protocol"` // all, tcp, udp, icmp or netbird-ssh
	// Ports and PortRanges are mutually exclusive.
	Ports      []string    `json:"ports,omitempty"`
	PortRanges []PortRange `json:"port_ranges,omitempty"`
	// AuthorizedGroups maps user group IDs to local users (netbird-ssh).
	AuthorizedGroups    map[string][]string `json:"authorized_groups,omitempty"`
	SourceResource      *Resource           `json:"sourceResource,omitempty"`
	DestinationResource *Resource           `json:"destinationResource,omitempty"`
}

// PolicyRule is a rule as NetBird returns it.
type PolicyRule struct {
	RuleBase
	Sources      []GroupRef `json:"sources"`
	Destinations []GroupRef `json:"destinations"`
}

// Policy is an access control policy.
type Policy struct {
	ID                  string       `json:"id"`
	Name                string       `json:"name"`
	Description         string       `json:"description"`
	Enabled             bool         `json:"enabled"`
	SourcePostureChecks []string     `json:"source_posture_checks"`
	Rules               []PolicyRule `json:"rules"`
}

// PolicyRuleRequest is a rule in a PolicyRequest; groups are given by ID.
type PolicyRuleRequest struct {
	RuleBase
	Sources      []string `json:"sources,omitempty"`
	Destinations []string `json:"destinations,omitempty"`
}

// PolicyRequest creates or replaces a policy.
type PolicyRequest struct {
	Name                string              `json:"name"`
	Description         string              `json:"description"`
	Enabled             bool                `json:"enabled"`
	SourcePostureChecks []string            `json:"source_posture_checks,omitempty"`
	Rules               []PolicyRuleRequest `json:"rules"`
}

// Request returns an update that changes nothing.
func (p Policy) Request() PolicyRequest {
	r := PolicyRequest{
		Name:                p.Name,
		Description:         p.Description,
		Enabled:             p.Enabled,
		SourcePostureChecks: p.SourcePostureChecks,
		Rules:               make([]PolicyRuleRequest, 0, len(p.Rules)),
	}
	for _, rule := range p.Rules {
		r.Rules = append(r.Rules, PolicyRuleRequest{
			RuleBase:     rule.RuleBase,
			Sources:      groupIDs(rule.Sources),
			Destinations: groupIDs(rule.Destinations),
		})
	}
	return r
}

func groupIDs(refs []GroupRef) []string {
	ids := make([]string, 0, len(refs))
	for _, g := range refs {
		ids = append(ids, g.ID)
	}
	return ids
}

// RouteRequest creates or replaces a route. Set either Peer or PeerGroups, and
// either Network or Domains.
type RouteRequest struct {
	NetworkID           string   `json:"network_id"` // routes with the same value form one HA route
	Description         string   `json:"description"`
	Enabled             bool     `json:"enabled"`
	Peer                string   `json:"peer,omitempty"`
	PeerGroups          []string `json:"peer_groups,omitempty"`
	Network             string   `json:"network,omitempty"` // CIDR
	Domains             []string `json:"domains,omitempty"`
	Metric              int      `json:"metric"` // 1 to 9999, lower wins
	Masquerade          bool     `json:"masquerade"`
	Groups              []string `json:"groups"`
	KeepRoute           bool     `json:"keep_route"`
	AccessControlGroups []string `json:"access_control_groups,omitempty"`
	SkipAutoApply       bool     `json:"skip_auto_apply"`
}

// Route is a network route. Its RouteRequest is an update that changes nothing.
type Route struct {
	ID          string `json:"id"`
	NetworkType string `json:"network_type"`
	RouteRequest
}

// NetworkRequest creates or replaces a network.
type NetworkRequest struct {
	Name        string `json:"name"`
	Description string `json:"description"`
}

// Network groups resources with the peers that route to them. Its
// NetworkRequest is an update that changes nothing.
type Network struct {
	ID string `json:"id"`
	NetworkRequest
	Routers           []string `json:"routers"`   // IDs
	Resources         []string `json:"resources"` // IDs
	Policies          []string `json:"policies"`  // IDs
	RoutingPeersCount int      `json:"routing_peers_count"`
}

// NetworkResource is a host, subnet or domain in a network.
type NetworkResource struct {
	ID          string     `json:"id"`
	Type        string     `json:"type"` // host, subnet or domain
	Name        string     `json:"name"`
	Description string     `json:"description"`
	Address     string     `json:"address"`
	Enabled     bool       `json:"enabled"`
	Groups      []GroupRef `json:"groups"`
}

// NetworkResourceRequest creates or replaces a network resource.
type NetworkResourceRequest struct {
	Name        string   `json:"name"`
	Description string   `json:"description"`
	Address     string   `json:"address"` // IP, CIDR or domain
	Enabled     bool     `json:"enabled"`
	Groups      []string `json:"groups"` // group IDs
}

// Request returns an update that changes nothing.
func (r NetworkResource) Request() NetworkResourceRequest {
	return NetworkResourceRequest{
		Name: r.Name, Description: r.Description, Address: r.Address, Enabled: r.Enabled, Groups: groupIDs(r.Groups),
	}
}

// NetworkRouterRequest creates or replaces a routing peer of a network. Set
// either Peer or PeerGroups.
type NetworkRouterRequest struct {
	Peer       string   `json:"peer,omitempty"`
	PeerGroups []string `json:"peer_groups,omitempty"`
	Metric     int      `json:"metric"` // 1 to 9999, lower wins
	Masquerade bool     `json:"masquerade"`
	Enabled    bool     `json:"enabled"`
}

// NetworkRouter is a routing peer of a network. Its NetworkRouterRequest is an
// update that changes nothing.
type NetworkRouter struct {
	ID string `json:"id"`
	NetworkRouterRequest
}

// Event is an entry of NetBird's own audit log.
type Event struct {
	ID             string         `json:"id"`
	Timestamp      time.Time      `json:"timestamp"`
	Activity       string         `json:"activity"`
	ActivityCode   string         `json:"activity_code"`
	InitiatorID    string         `json:"initiator_id"`
	InitiatorName  string         `json:"initiator_name"`
	InitiatorEmail string         `json:"initiator_email"`
	TargetID       string         `json:"target_id"`
	Meta           map[string]any `json:"meta"`
}

// Account is the single account of a self-hosted deployment.
type Account struct {
	ID        string          `json:"id"`
	Domain    string          `json:"domain"`
	CreatedAt time.Time       `json:"created_at"`
	CreatedBy string          `json:"created_by"`
	Settings  AccountSettings `json:"settings"`
	// RawSettings is everything NetBird returned under "settings".
	RawSettings map[string]json.RawMessage `json:"-"`
}

// UnmarshalJSON fills both Settings and RawSettings.
func (a *Account) UnmarshalJSON(data []byte) error {
	type plain Account
	if err := json.Unmarshal(data, (*plain)(a)); err != nil {
		return err
	}
	var raw struct {
		Settings map[string]json.RawMessage `json:"settings"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}
	a.RawSettings = raw.Settings
	return nil
}

// AccountSettings holds the settings peergate reads.
type AccountSettings struct {
	NetworkRange                    string `json:"network_range"`
	NetworkRangeV6                  string `json:"network_range_v6"`
	DNSDomain                       string `json:"dns_domain"`
	PeerLoginExpirationEnabled      bool   `json:"peer_login_expiration_enabled"`
	PeerLoginExpiration             int    `json:"peer_login_expiration"` // seconds
	PeerInactivityExpirationEnabled bool   `json:"peer_inactivity_expiration_enabled"`
	PeerInactivityExpiration        int    `json:"peer_inactivity_expiration"` // seconds
	RoutingPeerDNSResolutionEnabled bool   `json:"routing_peer_dns_resolution_enabled"`
	LazyConnectionEnabled           bool   `json:"lazy_connection_enabled"`
	AutoUpdateVersion               string `json:"auto_update_version"`
}

func (o *Peer) objectID() string            { return o.ID }
func (o *Group) objectID() string           { return o.ID }
func (o *SetupKey) objectID() string        { return o.ID }
func (o *Policy) objectID() string          { return o.ID }
func (o *Route) objectID() string           { return o.ID }
func (o *Network) objectID() string         { return o.ID }
func (o *NetworkResource) objectID() string { return o.ID }
func (o *NetworkRouter) objectID() string   { return o.ID }
func (o *Account) objectID() string         { return o.ID }
