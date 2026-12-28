package plan

import (
	"fmt"
	"slices"
	"strings"
	"testing"
)

func examplePlan(t *testing.T) *Plan {
	t.Helper()
	p, problems, err := Load("../../examples/plan")
	if err != nil || len(problems) > 0 {
		t.Fatal(problems, err)
	}
	return p
}

func TestCompare(t *testing.T) {
	p := examplePlan(t)
	set := func(id, field, value string) func([]Object) []Object {
		return func(live []Object) []Object {
			for _, o := range live {
				if o.id() == id {
					o.Fields[field] = value
					return live
				}
			}
			t.Fatalf("no object %s", id)
			return nil
		}
	}
	add := func(o Object) func([]Object) []Object {
		return func(live []Object) []Object { return append(live, o) }
	}
	open := map[string]string{"enabled": "true", "rules": "accept all from All <-> All"}
	cases := map[string]struct {
		live     func([]Object) []Object
		changes  string
		outside  int
		warnings []string // parts
	}{
		"same": {live: func(l []Object) []Object { return l }},
		"order of the answer": {live: func(l []Object) []Object {
			slices.Reverse(l)
			return l
		}},
		"missing": {
			live: func(l []Object) []Object {
				return slices.DeleteFunc(l, func(o Object) bool { return o.id() == "group pg/role/admins" })
			},
			changes: "[{add group pg/role/admins []}]",
		},
		"removed site": {
			live:    add(Object{Kind: kindRouter, Name: "pg/site/old"}),
			changes: "[{remove router pg/site/old []}]", warnings: []string{"nobody reaches the site"},
		},
		"removed rule": {
			live:    add(Object{Kind: kindPolicy, Name: "pg/access/old"}),
			changes: "[{remove policy pg/access/old []}]", warnings: []string{"loses access"},
		},
		"changed text": {
			live:    set("policy pg/access/read-inverters", "description", "x"),
			changes: "[{change policy pg/access/read-inverters [{description x Modbus}]}]",
		},
		"disabled rule": {
			live:    set("policy pg/access/read-inverters", "enabled", "false"),
			changes: "[{change policy pg/access/read-inverters [{enabled false true}]}]", warnings: []string{"changes its enabled"},
		},
		"moved LAN": {
			live:    set("resource pg/site/konya/plant", "address", "10.200.5.0/24"),
			changes: "[{change resource pg/site/konya/plant [{address 10.200.5.0/24 10.200.1.0/24}]}]", warnings: []string{"moves from"},
		},
		"disabled gateway": {
			live:    set("router pg/site/konya", "enabled", "false"),
			changes: "[{change router pg/site/konya [{enabled false true}]}]",
		},
		"open policy":      {live: add(Object{kindPolicy, "Default", open}), outside: 1, warnings: []string{"allows access on its own"}},
		"other group":      {live: add(Object{Kind: kindGroup, Name: "All"}), outside: 1},
		"second of a name": {live: add(Object{Kind: kindGroup, Name: "pg/role/admins"}), outside: 1},
	}
	for name, tc := range cases {
		d := p.compare(tc.live(p.objects()))
		want := tc.changes
		if want == "" {
			want = "[]"
		}
		ok := fmt.Sprint(d.Changes) == want && len(d.Outside) == tc.outside && len(d.Warnings) == len(tc.warnings)
		for i := range min(len(d.Warnings), len(tc.warnings)) {
			ok = ok && strings.Contains(d.Warnings[i], tc.warnings[i])
		}
		if !ok {
			t.Errorf("%s: got %+v", name, d)
		}
	}
	if d := p.compare(nil); len(d.Changes) != len(p.objects()) {
		t.Errorf("empty NetBird: %d changes for %d objects", len(d.Changes), len(p.objects()))
	}
}

// A plan of the size of docs/PROJECT.md section 1, and more.
func bigPlan() *Plan {
	p := &Plan{Roles: map[string]Role{"admins": {}, "users": {}}, Sites: map[string]*Site{}, Access: map[string]Rule{
		"admins": {From: []string{"admins"}, To: []Target{{Site: "*"}, {Gateway: "*"}}, Protocol: "all"},
	}}
	p.Overlay = prefixes("100.92.0.0/16")[0]
	p.VirtualPool = prefixes("10.128.0.0/9")[0]
	for i := range 200 {
		id := fmt.Sprintf("site-%d", i)
		s := &Site{Name: id, LANs: map[string]*LAN{}}
		for j := range 3 {
			lan := &LAN{
				CIDR:    prefixes(fmt.Sprintf("192.168.%d.0/24", 10+j))[0],
				Virtual: prefixes(fmt.Sprintf("10.%d.%d.0/24", 128+j, i))[0],
				Devices: map[string]Device{},
			}
			addr := lan.CIDR.Addr()
			for k := range 20 {
				addr = addr.Next()
				lan.Devices[fmt.Sprintf("device-%d", k)] = Device{Address: addr}
			}
			s.LANs[fmt.Sprintf("lan-%d", j)] = lan
		}
		p.Sites[id] = s
	}
	return p
}

func BenchmarkBigPlan(b *testing.B) {
	p := bigPlan()
	for b.Loop() {
		if problems := p.CheckAddresses(); len(problems) > 0 {
			b.Fatal(problems[0])
		}
		if _, err := p.Export(); err != nil {
			b.Fatal(err)
		}
		if d := p.compare(p.objects()); len(d.Changes) > 0 {
			b.Fatal(d.Changes[0])
		}
	}
}

func TestSameChanges(t *testing.T) {
	change := func(kind, name, actions, side string) string {
		return fmt.Sprintf(`{"address":"%s.x","type":"%s","change":{"actions":%s,"%s":{"name":%q}}}`, kind, kind, actions, side, name)
	}
	tofu := func(list ...string) string { return `{"resource_changes":[` + strings.Join(list, ",") + `]}` }
	diff := []Change{{Action: Add, Kind: kindGroup, Name: "pg/a"}, {Action: Modify, Kind: kindPolicy, Name: "pg/b"}, {Action: Remove, Kind: kindRouter, Name: "pg/c"}}
	all := []string{
		change("netbird_group", "pg/a", `["create"]`, "after"),
		change("netbird_policy", "pg/b", `["update"]`, "after"),
		`{"type":"netbird_network_router","change":{"actions":["delete"],"before":{"metric":1}}}`,
		change("netbird_group", "pg/same", `["no-op"]`, "after"),
	}
	cases := map[string]struct{ plan, want string }{
		"same":    {tofu(all...), ""},
		"replace": {tofu(all[0], change("netbird_policy", "pg/b", `["delete","create"]`, "after"), all[2]), ""},
		"less":    {tofu(all[1:]...), "only in the diff: add group pg/a"},
		"more":    {tofu(append([]string{change("netbird_network", "pg/z", `["create"]`, "after")}, all...)...), "only in OpenTofu: add network pg/z"},
		"other":   {tofu(append([]string{change("netbird_user", "x", `["create"]`, "after")}, all...)...), "netbird_user.x, which is not part of a plan"},
		"no name": {tofu(`{"address":"g","type":"netbird_group","change":{"actions":["create"],"after":{}}}`), "name of g"},
		"no JSON": {"x", "plan of OpenTofu"},
	}
	for name, tc := range cases {
		err := sameChanges(diff, []byte(tc.plan))
		if (err == nil) != (tc.want == "") || err != nil && !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestCode(t *testing.T) {
	a := &Diff{Changes: []Change{{Action: Add, Kind: kindGroup, Name: "pg/a"}}, Warnings: []string{"x"}}
	b := &Diff{Changes: []Change{{Action: Add, Kind: kindGroup, Name: "pg/b"}}}
	if len(a.Code("s")) != 8 || a.Code("s") != a.Code("s") || a.Code("s") == b.Code("s") || a.Code("s") == a.Code("t") {
		t.Error("the code must change with the changes and the server, and only then")
	}
}
