package plan

import (
	"bytes"
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"
)

// The official provider (D-007) and the version that the lab test uses.
const (
	providerSource  = "netbirdio/netbird"
	providerVersion = "0.0.11"
)

// NamePrefix begins the name of every object in NetBird that the plan owns.
// The plan does not touch objects with other names.
const NamePrefix = "pg/"

// KeyPrefix begins the names of all setup keys that peergate made.
const KeyPrefix = "peergate "

// Beginnings of the names of one kind, followed by the ID.
const (
	RolePrefix    = NamePrefix + "role/"
	GatewayPrefix = NamePrefix + "gateway/" // group of the gateways of a site
	SitePrefix    = NamePrefix + "site/"    // network, and group of its LANs
	accessPrefix  = NamePrefix + "access/"
)

// Names in NetBird. IDs have no slash, so two objects cannot get the same name.
func roleName(role string) string                { return RolePrefix + role }
func gatewayName(site string) string             { return GatewayPrefix + site }
func siteName(site string) string                { return SitePrefix + site }
func lanName(site, lan string) string            { return siteName(site) + "/" + lan }
func deviceName(site, lan, device string) string { return lanName(site, lan) + "/" + device }
func accessName(rule string) string              { return accessPrefix + rule }

type object = map[string]any

// export collects resources by type and name.
type export struct {
	plan      *Plan
	resources map[string]object
}

// key turns the parts of an ID into the name of a Terraform resource. IDs have
// no underscore, so two objects cannot get the same one.
func key(parts ...string) string { return strings.Join(parts, "_") }

func (e *export) add(kind, key string, attributes object) {
	if e.resources[kind] == nil {
		e.resources[kind] = object{}
	}
	e.resources[kind][key] = attributes
}

func ref(kind, key string) string { return "${" + kind + "." + key + ".id}" }

// group adds a group and returns a reference to it. Its members are not in the
// plan: devices join when they are enrolled. NetBird does not delete a group that a
// policy still uses, so the policies have to change first. That is the order for
// what is created before something is destroyed.
func (e *export) group(key, name string) string {
	e.add("netbird_group", key, object{"name": name, "lifecycle": object{"create_before_destroy": true}})
	return ref("netbird_group", key)
}

// text is written by the user. In the output it must not be read as a template.
type text string

func (t text) MarshalText() ([]byte, error) {
	return []byte(strings.NewReplacer("${", "$${", "%{", "%%{").Replace(string(t))), nil
}

// resolve collects all objects of the plan.
func (p *Plan) resolve() *export {
	e := &export{plan: p, resources: map[string]object{}}
	for _, role := range sorted(p.Roles) {
		e.group(key("role", role), roleName(role))
	}
	for _, id := range sorted(p.Sites) {
		e.site(id, p.Sites[id])
	}
	for _, id := range sorted(p.Access) {
		e.access(id, p.Access[id])
	}
	return e
}

// Export returns the plan as a configuration for OpenTofu or Terraform. It is
// the same for the same plan. The provider takes the address of the server and
// the token from the environment.
func (p *Plan) Export() ([]byte, error) {
	e := p.resolve()
	root := object{
		"terraform": object{"required_providers": object{
			"netbird": object{"source": providerSource, "version": providerVersion},
		}},
		"provider": object{"netbird": object{}},
	}
	if len(e.resources) > 0 {
		root["resource"] = e.resources
	}
	var out bytes.Buffer
	enc := json.NewEncoder(&out)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(root); err != nil {
		return nil, fmt.Errorf("export: %w", err)
	}
	return out.Bytes(), nil
}

func (e *export) site(id string, s *Site) {
	gateways := e.group(key("gateway", id), gatewayName(id))
	siteGroup := e.group(key("site", id), siteName(id))
	e.add("netbird_network", id, object{"name": siteName(id), "description": text(s.Name)})
	network := ref("netbird_network", id)
	e.add("netbird_network_router", id, object{
		"network_id": network, "peer_groups": []string{gateways}, "metric": 9999, "masquerade": true, "enabled": true,
	})
	for _, name := range sorted(s.LANs) {
		lan := s.LANs[name]
		groups := []string{siteGroup}
		if e.targeted(Target{Site: id, LAN: name}) {
			groups = append(groups, e.group(key("lan", id, name), lanName(id, name)))
		}
		e.add("netbird_network_resource", key(id, name), object{
			"network_id": network, "name": lanName(id, name), "address": lan.Seen().String(), "groups": groups, "enabled": true,
		})
		// The LAN covers its devices. One is a resource of its own only if a
		// rule names it.
		for _, device := range sorted(lan.Devices) {
			if !e.targeted(Target{Site: id, LAN: name, Device: device}) {
				continue
			}
			group := e.group(key("device", id, name, device), deviceName(id, name, device))
			e.add("netbird_network_resource", key(id, name, device), object{
				"network_id": network, "name": deviceName(id, name, device),
				"address": lan.SeenAddr(lan.Devices[device]).String() + "/32", "groups": []string{group}, "enabled": true,
			})
		}
	}
}

func (e *export) targeted(t Target) bool {
	for _, rule := range e.plan.Access {
		if slices.Contains(rule.To, t) {
			return true
		}
	}
	return false
}

func (e *export) access(id string, r Rule) {
	var sources, destinations []string
	for _, role := range r.From {
		sources = append(sources, ref("netbird_group", key("role", role)))
	}
	for _, t := range r.To {
		for _, k := range e.plan.groupsOf(t) {
			destinations = append(destinations, ref("netbird_group", k))
		}
	}
	rule := object{
		"name": accessName(id), "enabled": true, "action": "accept", "bidirectional": false,
		"protocol": r.Protocol, "sources": unique(sources), "destinations": unique(destinations),
	}
	// NetBird takes single ports or ranges in a rule, not both.
	var ports []string
	var ranges []object
	for _, p := range r.Ports {
		ports = append(ports, strconv.Itoa(int(p.First)))
		ranges = append(ranges, object{"start": p.First, "end": p.Last})
	}
	if slices.ContainsFunc(r.Ports, func(p PortRange) bool { return p.First != p.Last }) {
		rule["port_ranges"] = ranges
	} else if len(ports) > 0 {
		rule["ports"] = ports
	}
	policy := object{"name": accessName(id), "enabled": true, "rule": []object{rule}}
	if r.Description != "" {
		policy["description"] = text(r.Description)
	}
	e.add("netbird_policy", id, policy)
}

// groupsOf returns the keys of the groups that a target stands for.
func (p *Plan) groupsOf(t Target) []string {
	var keys []string
	switch {
	case t.Role != "":
		return []string{key("role", t.Role)}
	case t.Device != "":
		return []string{key("device", t.Site, t.LAN, t.Device)}
	case t.LAN != "":
		return []string{key("lan", t.Site, t.LAN)}
	case t.Gateway != "" && t.Gateway != "*":
		return []string{key("gateway", t.Gateway)}
	case t.Site != "" && t.Site != "*":
		return []string{key("site", t.Site)}
	}
	kind := "site"
	if t.Gateway != "" {
		kind = "gateway"
	}
	for _, id := range sorted(p.Sites) {
		if t.Tag == "" || slices.Contains(p.Sites[id].Tags, t.Tag) {
			keys = append(keys, key(kind, id))
		}
	}
	return keys
}

func unique(list []string) []string {
	slices.Sort(list)
	return slices.Compact(list)
}
