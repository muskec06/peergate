package plan

import (
	"context"
	"fmt"
	"net/netip"
	"slices"
	"strconv"
	"strings"

	"github.com/muskec06/peergate/internal/netbird"
)

// Kinds of objects in a Diff.
const (
	kindGroup    = "group"
	kindNetwork  = "network"
	kindResource = "resource"
	kindRouter   = "router" // has no name of its own; called like its network
	kindPolicy   = "policy"
)

// Object is something in NetBird, with the fields that a plan decides. Groups
// are given by name.
type Object struct {
	Kind   string            `json:"kind"`
	Name   string            `json:"name"`
	Fields map[string]string `json:"fields,omitempty"`
}

func (o Object) id() string { return o.Kind + " " + o.Name }

// Actions of a Change.
const (
	Add    = "add"
	Modify = "change"
	Remove = "remove"
)

// Change is what applying the plan does to one object.
type Change struct {
	Action string        `json:"action"`
	Kind   string        `json:"kind"`
	Name   string        `json:"name"`
	Fields []FieldChange `json:"fields,omitempty"` // for Modify
}

// FieldChange is a field with another value.
type FieldChange struct {
	Name string `json:"name"`
	Old  string `json:"old"`
	New  string `json:"new"`
}

// Diff compares a plan with the running NetBird.
type Diff struct {
	Changes []Change `json:"changes"`
	// Outside lists what NetBird has and the plan does not own. Applying the
	// plan leaves it alone.
	Outside  []Object `json:"outside"`
	Warnings []string `json:"warnings"`
}

// Compare reads the state of NetBird and compares it with the plan.
func (p *Plan) Compare(ctx context.Context, c *netbird.Client) (*Diff, error) {
	live, err := readLive(ctx, c)
	if err != nil {
		return nil, err
	}
	d := p.compare(live)
	account, err := c.GetAccount(ctx)
	if err != nil {
		return nil, err
	}
	if have, err := netip.ParsePrefix(account.Settings.NetworkRange); err == nil && have != p.Overlay {
		d.Warnings = append(d.Warnings, fmt.Sprintf(
			"the overlay is %s in the plan and %s in NetBird; applying the plan does not change it, because every device would get a new address", p.Overlay, have))
	}
	return d, nil
}

func (p *Plan) compare(live []Object) *Diff {
	d := &Diff{Changes: []Change{}, Outside: []Object{}, Warnings: []string{}}
	have := map[string]Object{}
	for _, o := range live {
		_, twice := have[o.id()]
		if !strings.HasPrefix(o.Name, NamePrefix) || twice {
			d.Outside = append(d.Outside, o)
			continue
		}
		have[o.id()] = o
	}
	for _, want := range p.objects() {
		o, ok := have[want.id()]
		delete(have, want.id())
		if !ok {
			d.Changes = append(d.Changes, Change{Action: Add, Kind: want.Kind, Name: want.Name})
			continue
		}
		change := Change{Action: Modify, Kind: want.Kind, Name: want.Name}
		for _, f := range sorted(want.Fields) {
			if o.Fields[f] != want.Fields[f] {
				change.Fields = append(change.Fields, FieldChange{f, o.Fields[f], want.Fields[f]})
			}
		}
		if len(change.Fields) > 0 {
			d.Changes = append(d.Changes, change)
		}
	}
	for _, id := range sorted(have) {
		d.Changes = append(d.Changes, Change{Action: Remove, Kind: have[id].Kind, Name: have[id].Name})
	}
	d.warn()
	return d
}

// warn names what can cut people off, and what the plan cannot control.
func (d *Diff) warn() {
	add := func(format string, args ...any) { d.Warnings = append(d.Warnings, fmt.Sprintf(format, args...)) }
	for _, c := range d.Changes {
		switch {
		case c.Action == Remove && c.Kind == kindPolicy:
			add("%s is removed: who needs it loses access", c.Name)
		case c.Action == Remove && c.Kind == kindRouter:
			add("%s loses its gateways: nobody reaches the site any more", c.Name)
		case c.Action == Remove && c.Kind == kindGroup:
			add("group %s is removed: its devices stay, but lose what the group allowed", c.Name)
		case c.Action == Modify && c.Kind == kindPolicy:
			for _, f := range c.Fields {
				if f.Name != "description" {
					add("%s changes its %s: check that nobody loses access", c.Name, f.Name)
				}
			}
		case c.Action == Modify && c.Kind == kindResource:
			for _, f := range c.Fields {
				if f.Name == "address" {
					add("%s moves from %s to %s: users and programs need the new addresses, and its gateway the new translation", c.Name, f.Old, f.New)
				}
			}
		}
	}
	for _, o := range d.Outside {
		if o.Kind == kindPolicy && o.Fields["enabled"] == "true" && strings.Contains(o.Fields["rules"], "accept") {
			add("policy %q is not in the plan and allows access on its own: %s", o.Name, o.Fields["rules"])
		}
	}
}

// objects returns what the plan wants, in the order in which it is shown.
func (p *Plan) objects() []Object {
	e := p.resolve()
	name := func(ref string) string {
		kind, rest, _ := strings.Cut(strings.TrimSuffix(strings.TrimPrefix(ref, "${"), ".id}"), ".")
		return e.resources[kind][rest].(object)["name"].(string)
	}
	names := func(refs any) string {
		var list []string
		for _, r := range refs.([]string) {
			list = append(list, name(r))
		}
		return join(list)
	}
	str := func(v any) string {
		if v == nil {
			return ""
		}
		return fmt.Sprint(v)
	}
	var out []Object
	each := func(kind, resource string, f func(key string, o object) Object) {
		for _, k := range sorted(e.resources[resource]) {
			o := f(k, e.resources[resource][k].(object))
			o.Kind = kind
			out = append(out, o)
		}
	}
	each(kindGroup, "netbird_group", func(_ string, o object) Object { return Object{Name: str(o["name"])} })
	each(kindNetwork, "netbird_network", func(_ string, o object) Object {
		return Object{Name: str(o["name"]), Fields: map[string]string{"description": str(o["description"])}}
	})
	each(kindRouter, "netbird_network_router", func(_ string, o object) Object {
		return Object{Name: name(o["network_id"].(string)), Fields: map[string]string{
			"gateways": names(o["peer_groups"]), "metric": str(o["metric"]), "masquerade": str(o["masquerade"]), "enabled": str(o["enabled"]),
		}}
	})
	each(kindResource, "netbird_network_resource", func(_ string, o object) Object {
		return Object{Name: str(o["name"]), Fields: map[string]string{
			"network": name(o["network_id"].(string)), "address": str(o["address"]), "groups": names(o["groups"]), "enabled": str(o["enabled"]),
		}}
	})
	each(kindPolicy, "netbird_policy", func(_ string, o object) Object {
		r := o["rule"].([]object)[0]
		rule := netbird.PolicyRule{RuleBase: netbird.RuleBase{
			Enabled: true, Action: str(r["action"]), Bidirectional: r["bidirectional"].(bool), Protocol: str(r["protocol"]),
		}}
		if ports, ok := r["ports"].([]string); ok {
			rule.Ports = ports
		}
		if ranges, ok := r["port_ranges"].([]object); ok {
			for _, x := range ranges {
				rule.PortRanges = append(rule.PortRanges, netbird.PortRange{Start: int(x["start"].(uint16)), End: int(x["end"].(uint16))})
			}
		}
		return Object{Name: str(o["name"]), Fields: map[string]string{
			"description": str(o["description"]), "enabled": str(o["enabled"]),
			"rules": ruleText(rule, names(r["sources"]), names(r["destinations"])),
		}}
	})
	return out
}

func join(names []string) string {
	slices.Sort(names)
	return strings.Join(names, ", ")
}

// ruleText writes a rule in one line that is the same for the same rule.
func ruleText(r netbird.PolicyRule, sources, destinations string) string {
	var ports []string
	for _, p := range r.Ports {
		ports = append(ports, p)
	}
	for _, p := range r.PortRanges {
		text := strconv.Itoa(p.Start)
		if p.End != p.Start {
			text += "-" + strconv.Itoa(p.End)
		}
		ports = append(ports, text)
	}
	slices.Sort(ports)
	s := r.Action + " " + r.Protocol
	if len(ports) > 0 {
		s += " " + strings.Join(ports, ",")
	}
	arrow := " -> "
	if r.Bidirectional {
		arrow = " <-> "
	}
	s += " from " + sources + arrow + destinations
	if !r.Enabled {
		s += " (disabled)"
	}
	return s
}

// readLive reads the objects of the kinds that a plan can have.
func readLive(ctx context.Context, c *netbird.Client) ([]Object, error) {
	var out []Object
	groups, err := c.ListGroups(ctx)
	if err != nil {
		return nil, err
	}
	groupName := map[string]string{}
	for _, g := range groups {
		groupName[g.ID] = g.Name
		out = append(out, Object{Kind: kindGroup, Name: g.Name})
	}
	refs := func(list []netbird.GroupRef) string {
		var names []string
		for _, g := range list {
			names = append(names, g.Name)
		}
		return join(names)
	}
	networks, err := c.ListNetworks(ctx)
	if err != nil {
		return nil, err
	}
	for _, n := range networks {
		out = append(out, Object{Kind: kindNetwork, Name: n.Name, Fields: map[string]string{"description": n.Description}})
		if len(n.Routers) > 0 {
			routers, err := c.ListNetworkRouters(ctx, n.ID)
			if err != nil {
				return nil, err
			}
			for _, r := range routers {
				var names []string
				for _, id := range r.PeerGroups {
					names = append(names, groupName[id])
				}
				if r.Peer != "" {
					names = append(names, "peer "+r.Peer)
				}
				out = append(out, Object{Kind: kindRouter, Name: n.Name, Fields: map[string]string{
					"gateways": join(names), "metric": strconv.Itoa(r.Metric),
					"masquerade": strconv.FormatBool(r.Masquerade), "enabled": strconv.FormatBool(r.Enabled),
				}})
			}
		}
		if len(n.Resources) > 0 {
			resources, err := c.ListNetworkResources(ctx, n.ID)
			if err != nil {
				return nil, err
			}
			for _, r := range resources {
				out = append(out, Object{Kind: kindResource, Name: r.Name, Fields: map[string]string{
					"network": n.Name, "address": r.Address, "groups": refs(r.Groups), "enabled": strconv.FormatBool(r.Enabled),
				}})
			}
		}
	}
	policies, err := c.ListPolicies(ctx)
	if err != nil {
		return nil, err
	}
	for _, p := range policies {
		var rules []string
		for _, r := range p.Rules {
			sources, destinations := refs(r.Sources), refs(r.Destinations)
			if r.SourceResource != nil && r.SourceResource.ID != "" {
				sources = r.SourceResource.Type + " " + r.SourceResource.ID
			}
			if r.DestinationResource != nil && r.DestinationResource.ID != "" {
				destinations = r.DestinationResource.Type + " " + r.DestinationResource.ID
			}
			rules = append(rules, ruleText(r, sources, destinations))
		}
		if len(p.SourcePostureChecks) > 0 {
			rules = append(rules, "with posture checks")
		}
		out = append(out, Object{Kind: kindPolicy, Name: p.Name, Fields: map[string]string{
			"description": p.Description, "enabled": strconv.FormatBool(p.Enabled), "rules": strings.Join(rules, "; "),
		}})
	}
	return out, nil
}
