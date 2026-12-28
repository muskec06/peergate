// Package inventory reads devices and sites from NetBird and keeps the last
// state that is known. NetBird remains the source of truth.
package inventory

import (
	"cmp"
	"context"
	"errors"
	"log/slog"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/muskec06/peergate/internal/netbird"
	"github.com/muskec06/peergate/internal/plan"
)

// Snapshot is what NetBird said at one time.
type Snapshot struct {
	Time    time.Time `json:"time"` // UTC
	Devices []Device  `json:"devices"`
	Sites   []Site    `json:"sites"`
	Access  []Rule    `json:"access"`
}

// everybody is the group of NetBird with every device in it.
const everybody = "All"

// Device is a NetBird peer.
type Device struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Hostname string `json:"hostname"`
	IP       string `json:"ip"`
	OS       string `json:"os"`
	Version  string `json:"version"` // of the NetBird client
	// Connected tells whether the device talks to the management server. Its
	// connections to other devices can work without that.
	Connected    bool      `json:"connected"`
	LastSeen     time.Time `json:"last_seen"`
	LoginExpired bool      `json:"login_expired"`
	Roles        []string  `json:"roles"`      // of the plan
	GatewayOf    []string  `json:"gateway_of"` // sites
	Groups       []string  `json:"groups"`     // all others
	// Missing: not connected, although it nearly always was before. The keeper
	// finds this out, because it knows the past.
	Missing bool `json:"missing"`
}

// State of a site.
type State string

const (
	StateUp       State = "up"       // all gateways are connected
	StateDegraded State = "degraded" // some are
	StateDown     State = "down"     // none is
	StateEmpty    State = "empty"    // there is no gateway yet
)

// Site is a site of the plan, as it is in NetBird.
type Site struct {
	ID       string    `json:"id"`
	Name     string    `json:"name"`
	State    State     `json:"state"`
	Networks []Network `json:"networks"`
	Gateways []Gateway `json:"gateways"`
}

// Network is a LAN or a single device behind the gateways of a site.
type Network struct {
	Name    string `json:"name"`    // lan or lan/device
	Address string `json:"address"` // as others see it
	Enabled bool   `json:"enabled"`
}

// Gateway is a device that leads to a site.
type Gateway struct {
	ID        string    `json:"id"` // of the device
	Name      string    `json:"name"`
	Connected bool      `json:"connected"`
	LastSeen  time.Time `json:"last_seen"`
}

// Fetch reads everything from NetBird.
func Fetch(ctx context.Context, c *netbird.Client) (*Snapshot, error) {
	s := &Snapshot{Time: time.Now().UTC(), Devices: []Device{}, Sites: []Site{}}
	peers, err := c.ListPeers(ctx)
	if err != nil {
		return nil, err
	}
	networks, err := c.ListNetworks(ctx)
	if err != nil {
		return nil, err
	}
	policies, err := c.ListPolicies(ctx)
	if err != nil {
		return nil, err
	}
	s.Access = rules(policies)
	gateways := map[string][]Gateway{}
	for _, p := range peers {
		d := device(p)
		for _, site := range d.GatewayOf {
			gateways[site] = append(gateways[site], Gateway{d.ID, d.Name, d.Connected, d.LastSeen})
		}
		s.Devices = append(s.Devices, d)
	}
	for _, n := range networks {
		id, ok := strings.CutPrefix(n.Name, plan.SitePrefix)
		if !ok {
			continue
		}
		site := Site{ID: id, Name: n.Description, Networks: []Network{}, Gateways: append([]Gateway{}, gateways[id]...)}
		if len(n.Resources) > 0 {
			resources, err := c.ListNetworkResources(ctx, n.ID)
			if err != nil {
				return nil, err
			}
			for _, r := range resources {
				name := strings.TrimPrefix(r.Name, n.Name+"/")
				site.Networks = append(site.Networks, Network{name, r.Address, r.Enabled})
			}
		}
		site.State = state(site.Gateways)
		slices.SortFunc(site.Networks, func(a, b Network) int { return cmp.Compare(a.Name, b.Name) })
		slices.SortFunc(site.Gateways, func(a, b Gateway) int { return cmp.Or(cmp.Compare(a.Name, b.Name), cmp.Compare(a.ID, b.ID)) })
		s.Sites = append(s.Sites, site)
	}
	slices.SortFunc(s.Devices, func(a, b Device) int { return cmp.Or(cmp.Compare(a.Name, b.Name), cmp.Compare(a.ID, b.ID)) })
	slices.SortFunc(s.Sites, func(a, b Site) int { return cmp.Compare(a.ID, b.ID) })
	return s, nil
}

func device(p netbird.Peer) Device {
	d := Device{
		ID: p.ID, Name: p.Name, Hostname: p.Hostname, IP: p.IP, OS: p.OS, Version: p.Version,
		Connected: p.Connected, LastSeen: p.LastSeen.UTC(), LoginExpired: p.LoginExpired,
		Roles: []string{}, GatewayOf: []string{}, Groups: []string{},
	}
	for _, g := range p.Groups {
		if role, ok := strings.CutPrefix(g.Name, plan.RolePrefix); ok {
			d.Roles = append(d.Roles, role)
		} else if site, ok := strings.CutPrefix(g.Name, plan.GatewayPrefix); ok {
			d.GatewayOf = append(d.GatewayOf, site)
		} else if g.Name != everybody {
			d.Groups = append(d.Groups, g.Name)
		}
	}
	slices.Sort(d.Roles)
	slices.Sort(d.GatewayOf)
	slices.Sort(d.Groups)
	return d
}

func state(gateways []Gateway) State {
	up := 0
	for _, g := range gateways {
		if g.Connected {
			up++
		}
	}
	switch {
	case len(gateways) == 0:
		return StateEmpty
	case up == 0:
		return StateDown
	case up < len(gateways):
		return StateDegraded
	}
	return StateUp
}

// Problem says why the last sync failed.
type Problem string

const (
	NoProblem     Problem = ""
	Unreachable   Problem = "unreachable"
	TokenRejected Problem = "token_rejected"
	BadAnswer     Problem = "bad_answer"
)

func classify(err error) Problem {
	var answer *netbird.APIError
	switch {
	case err == nil:
		return NoProblem
	case !errors.As(err, &answer):
		return Unreachable
	case answer.Status == http.StatusUnauthorized || answer.Status == http.StatusForbidden:
		return TokenRejected
	case answer.Status >= 500:
		return Unreachable
	}
	return BadAnswer
}

// Keeper stores snapshots, so that a restart of peergate does not forget them.
// SaveSnapshot also sets what follows from earlier ones (Device.Missing).
type Keeper interface {
	SaveSnapshot(ctx context.Context, s *Snapshot) error
	LoadSnapshot(ctx context.Context) (*Snapshot, error) // nil if there is none
}

// Syncer keeps a snapshot up to date.
type Syncer struct {
	client *netbird.Client
	keeper Keeper
	log    *slog.Logger

	mu      sync.Mutex
	last    *Snapshot
	problem Problem
}

// NewSyncer begins with the snapshot that the keeper has.
func NewSyncer(ctx context.Context, c *netbird.Client, k Keeper, log *slog.Logger) (*Syncer, error) {
	last, err := k.LoadSnapshot(ctx)
	if err != nil {
		return nil, err
	}
	return &Syncer{client: c, keeper: k, log: log, last: last}, nil
}

// Current returns the last known state, nil before the first one, and what is
// wrong with the connection to NetBird. The snapshot must not be changed.
func (s *Syncer) Current() (*Snapshot, Problem) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.last, s.problem
}

// Run syncs at once and then at every interval until ctx ends.
func (s *Syncer) Run(ctx context.Context, interval time.Duration) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		s.Sync(ctx)
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

// Sync reads the state once. If that fails, the last one stays.
func (s *Syncer) Sync(ctx context.Context) {
	snapshot, err := Fetch(ctx, s.client)
	if ctx.Err() != nil {
		return
	}
	if err == nil {
		if err := s.keeper.SaveSnapshot(ctx, snapshot); err != nil {
			s.log.Error("the state of NetBird was not saved", "error", err)
		}
	}
	problem := classify(err)
	s.mu.Lock()
	changed := problem != s.problem
	s.problem = problem
	if err == nil {
		s.last = snapshot
	}
	s.mu.Unlock()
	// Not at every interval, or the log is full after a night.
	if changed && err != nil {
		s.log.Warn("NetBird cannot be read", "problem", problem, "error", err)
	} else if changed {
		s.log.Info("NetBird can be read again")
	}
}
