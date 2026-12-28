package inventory

import (
	"cmp"
	"fmt"
	"slices"
	"strings"

	"github.com/muskec06/peergate/internal/netbird"
	"github.com/muskec06/peergate/internal/plan"
)

// Rule says who may reach what.
type Rule struct {
	Name        string     `json:"name"`
	Description string     `json:"description"`
	Enabled     bool       `json:"enabled"`
	Drop        bool       `json:"drop"` // refuses instead of allowing
	BothWays    bool       `json:"both_ways"`
	From        []Endpoint `json:"from"`
	To          []Endpoint `json:"to"`
	Protocol    string     `json:"protocol"` // all, tcp, udp, icmp or netbird-ssh
	Ports       []string   `json:"ports"`    // empty: all
}

// EndpointKind says what one side of a rule is.
type EndpointKind string

const (
	KindRole     EndpointKind = "role"
	KindGateway  EndpointKind = "gateway"  // the gateways of a site
	KindSite     EndpointKind = "site"     // the LANs of a site, or one device in them
	KindGroup    EndpointKind = "group"    // any other group of NetBird
	KindResource EndpointKind = "resource" // a single device or resource, by ID
)

// Endpoint is one side of a rule.
type Endpoint struct {
	Kind EndpointKind `json:"kind"`
	Name string       `json:"name"` // without the prefix of the plan
}

func endpoint(group string) Endpoint {
	for _, k := range []struct {
		prefix string
		kind   EndpointKind
	}{{plan.RolePrefix, KindRole}, {plan.GatewayPrefix, KindGateway}, {plan.SitePrefix, KindSite}} {
		if name, ok := strings.CutPrefix(group, k.prefix); ok {
			return Endpoint{k.kind, name}
		}
	}
	return Endpoint{KindGroup, group}
}

func endpoints(groups []netbird.GroupRef, resource *netbird.Resource) []Endpoint {
	out := []Endpoint{}
	for _, g := range groups {
		out = append(out, endpoint(g.Name))
	}
	if resource != nil && resource.ID != "" {
		out = append(out, Endpoint{KindResource, resource.ID})
	}
	slices.SortFunc(out, func(a, b Endpoint) int { return cmp.Or(cmp.Compare(a.Kind, b.Kind), cmp.Compare(a.Name, b.Name)) })
	return out
}

func rules(policies []netbird.Policy) []Rule {
	out := []Rule{}
	for _, p := range policies {
		for _, r := range p.Rules {
			rule := Rule{
				Name: p.Name, Description: cmp.Or(p.Description, r.Description), Enabled: p.Enabled && r.Enabled,
				Drop: r.Action == "drop", BothWays: r.Bidirectional, Protocol: r.Protocol, Ports: append([]string{}, r.Ports...),
				From: endpoints(r.Sources, r.SourceResource), To: endpoints(r.Destinations, r.DestinationResource),
			}
			for _, ports := range r.PortRanges {
				if ports.Start == ports.End {
					rule.Ports = append(rule.Ports, fmt.Sprint(ports.Start))
				} else {
					rule.Ports = append(rule.Ports, fmt.Sprintf("%d-%d", ports.Start, ports.End))
				}
			}
			out = append(out, rule)
		}
	}
	slices.SortStableFunc(out, func(a, b Rule) int { return cmp.Compare(a.Name, b.Name) })
	return out
}

// SiteAccess returns the rules that lead to a site or its gateways.
func (s *Snapshot) SiteAccess(id string) []Rule {
	return s.access(func(e Endpoint) bool {
		return e.Kind == KindSite && (e.Name == id || strings.HasPrefix(e.Name, id+"/")) || e.Kind == KindGateway && e.Name == id
	}, func(r Rule) []Endpoint { return r.To })
}

// DeviceAccess returns the rules that let a device reach others, and those that
// let others reach it.
func (s *Snapshot) DeviceAccess(d Device) (from, to []Rule) {
	is := func(e Endpoint) bool {
		switch e.Kind {
		case KindRole:
			return slices.Contains(d.Roles, e.Name)
		case KindGateway:
			return slices.Contains(d.GatewayOf, e.Name)
		case KindGroup:
			return e.Name == everybody || slices.Contains(d.Groups, e.Name)
		case KindResource:
			return e.Name == d.ID
		}
		return false
	}
	return s.access(is, func(r Rule) []Endpoint { return r.From }), s.access(is, func(r Rule) []Endpoint { return r.To })
}

// access returns the rules with a wanted endpoint on one side. A rule for both
// ways counts for either side.
func (s *Snapshot) access(is func(Endpoint) bool, side func(Rule) []Endpoint) []Rule {
	out := []Rule{}
	for _, r := range s.Access {
		if slices.ContainsFunc(side(r), is) || r.BothWays && (slices.ContainsFunc(r.From, is) || slices.ContainsFunc(r.To, is)) {
			out = append(out, r)
		}
	}
	return out
}
