package plan

import (
	"fmt"
	"net/netip"
	"strings"
	"testing"
)

const org = `version: 1
name: Test
overlay: 100.92.0.0/16
virtual_pool: 10.200.0.0/16
`

// site returns a site file with one LAN per argument: "cidr" or "cidr virtual".
func site(lans ...string) string {
	s := "name: X\nlans:\n"
	for i, l := range lans {
		cidr, virtual, ok := strings.Cut(l, " ")
		s += fmt.Sprintf("  lan-%d:\n    cidr: %s\n", i+1, cidr)
		if ok {
			s += "    virtual: " + virtual + "\n"
		}
	}
	return s
}

func TestAddresses(t *testing.T) {
	noPool := strings.Replace(org, "virtual_pool: 10.200.0.0/16\n", "", 1)
	cases := map[string]struct {
		org  string
		a, b string
		want []string // beginnings of the lines, in this order
	}{
		"no conflict":  {org, site("192.168.10.0/24", "192.168.11.0/24"), site("192.168.12.0/24"), nil},
		"both virtual": {org, site("192.168.10.0/24 10.200.1.0/24"), site("192.168.10.0/24 10.200.2.0/24"), nil},
		"same LAN at two sites": {org, site("192.168.10.0/24"), site("192.168.10.0/24"), []string{
			"sites/b.yaml:4: error: LAN lan-1 of site b: 192.168.10.0/24 overlaps LAN lan-1 of site a (192.168.10.0/24); free for LAN lan-1 of site b: virtual: 10.200.0.0/24"}},
		"one of them virtual": {org, site("192.168.10.0/24 10.200.0.0/24"), site("192.168.10.0/24"), []string{
			"sites/b.yaml:4: warning: LAN lan-1 of site b: 192.168.10.0/24 is also used by LAN lan-1 of site a; who sits there cannot reach this one; free for LAN lan-1 of site b: virtual: 10.200.1.0/24"}},
		"part of another": {org, site("192.168.0.0/20 10.200.0.0/20"), site("192.168.10.0/24 10.200.5.0/24"), []string{
			"sites/b.yaml:5: error: LAN lan-1 of site b: 10.200.5.0/24 overlaps LAN lan-1 of site a (10.200.0.0/20); free for LAN lan-1 of site b: virtual: 10.200.16.0/24"}},
		"overlap in a site": {org, site("192.168.10.0/24 10.200.1.0/24", "192.168.10.128/25 10.200.2.0/25"), site("192.168.12.0/24"), []string{
			"sites/a.yaml:7: error: LAN lan-2 of site a: 192.168.10.128/25 overlaps LAN lan-1 (192.168.10.0/24) of the same site"}},
		"no pool": {noPool, site("192.168.10.0/24"), site("192.168.10.0/24"), []string{
			"sites/b.yaml:4: error: LAN lan-1 of site b: 192.168.10.0/24 overlaps LAN lan-1 of site a (192.168.10.0/24); set a virtual_pool"}},
		"virtual without pool": {noPool, site("192.168.10.0/24 10.200.1.0/24"), site("192.168.12.0/24"), []string{
			"sites/a.yaml:5: error: LAN lan-1 of site a: virtual needs a virtual_pool"}},
		"virtual size": {org, site("192.168.10.0/24 10.200.0.0/23"), site("192.168.12.0/24"), []string{
			"sites/a.yaml:5: error: LAN lan-1 of site a: virtual 10.200.0.0/23 must have the same size"}},
		"virtual outside": {org, site("192.168.10.0/24 10.201.0.0/24"), site("192.168.12.0/24"), []string{
			"sites/a.yaml:5: error: LAN lan-1 of site a: virtual 10.201.0.0/24 is not inside the virtual_pool"}},
		"public LAN": {org, site("8.8.8.0/24"), site("192.168.12.0/24"), []string{
			"sites/a.yaml:4: error: LAN lan-1 of site a: 8.8.8.0/24 is not inside a private range"}},
		"wider than private": {org, site("192.0.0.0/8"), site("10.1.2.0/24"), []string{
			"sites/a.yaml:4: error: LAN lan-1 of site a: 192.0.0.0/8 is not inside a private range",
			"sites/a.yaml:4: warning: LAN lan-1 of site a: 192.0.0.0/8 is very large",
			"sites/a.yaml:4: warning: LAN lan-1 of site a: 192.0.0.0/8 is common on home routers"}},
		"in the overlay": {org, site("100.92.3.0/24"), site("192.168.12.0/24"), []string{
			"sites/a.yaml:4: error: LAN lan-1 of site a: 100.92.3.0/24 overlaps the overlay"}},
		"in the pool": {org, site("10.200.3.0/24"), site("192.168.12.0/24"), []string{
			"sites/a.yaml:4: error: LAN lan-1 of site a: 10.200.3.0/24 overlaps the virtual_pool"}},
		"servers": {org, site("172.30.0.0/24"), site("192.168.12.0/24"), []string{
			"sites/a.yaml:4: error: LAN lan-1 of site a: 172.30.0.0/24 overlaps 172.30.0.0/24, which the peergate servers use"}},
		"home router": {org, site("192.168.1.0/24"), site("192.168.12.0/24"), []string{
			"sites/a.yaml:4: warning: LAN lan-1 of site a: 192.168.1.0/24 is common on home routers; who sits in such a network cannot reach the site; free for LAN lan-1 of site a: virtual: 10.200.0.0/24"}},
		"home router, virtual": {org, site("192.168.1.0/24 10.200.7.0/24"), site("192.168.12.0/24"), nil},
		"bad overlay": {strings.Replace(org, "100.92.0.0/16", "11.0.0.0/8", 1), site("192.168.10.0/24"), site("192.168.12.0/24"), []string{
			"organization.yaml:3: error: overlay: 11.0.0.0/8 is not inside a private range"}},
		"pool in overlay": {strings.Replace(org, "10.200.0.0/16", "100.92.128.0/17", 1), site("192.168.10.0/24"), site("192.168.12.0/24"), []string{
			"organization.yaml:4: error: virtual_pool 100.92.128.0/17 overlaps the overlay 100.92.0.0/16"}},
		"devices": {org, site("192.168.10.0/24") + `    devices:
      z: 192.168.10.5
      a: 192.168.10.5
      b: 192.168.11.6
      c: 192.168.10.0
      d: 192.168.10.255
`, site("192.168.12.0/24"), []string{
			"sites/a.yaml:7: error: device a: 192.168.10.5 is already the address of z",
			"sites/a.yaml:8: error: device b: 192.168.11.6 is not in 192.168.10.0/24",
			"sites/a.yaml:9: error: device c: 192.168.10.0 is the first or last address",
			"sites/a.yaml:10: error: device d: 192.168.10.255 is the first or last address"}},
	}
	for name, tc := range cases {
		p, problems := load(t, map[string]string{orgFile: tc.org, "sites/a.yaml": tc.a, "sites/b.yaml": tc.b})
		if len(problems) > 0 {
			t.Fatalf("%s: does not load: %v", name, problems)
		}
		problems = p.CheckAddresses()
		ok := len(problems) == len(tc.want)
		for i := range min(len(problems), len(tc.want)) {
			ok = ok && strings.HasPrefix(problems[i].String(), tc.want[i])
		}
		if !ok {
			t.Errorf("%s:\n got %v\nwant %v", name, problems, tc.want)
		}
	}
}

func TestSeenAddr(t *testing.T) {
	for _, tc := range [][4]string{
		{"192.168.10.0/24", "", "192.168.10.7", "192.168.10.7"},
		{"192.168.10.0/24", "10.200.3.0/24", "192.168.10.7", "10.200.3.7"},
		{"192.168.10.64/26", "10.200.3.128/26", "192.168.10.70", "10.200.3.134"},
		{"172.16.0.0/20", "10.200.16.0/20", "172.16.9.255", "10.200.25.255"},
	} {
		lan := &LAN{CIDR: netip.MustParsePrefix(tc[0])}
		if tc[1] != "" {
			lan.Virtual = netip.MustParsePrefix(tc[1])
		}
		if got := lan.SeenAddr(Device{Address: netip.MustParseAddr(tc[2])}); got.String() != tc[3] {
			t.Errorf("%v: got %s", tc, got)
		}
	}
}

func TestNextFree(t *testing.T) {
	pool := netip.MustParsePrefix("10.200.0.0/22")
	for _, tc := range []struct {
		bits  int
		taken []netip.Prefix
		want  string
	}{
		{24, nil, "10.200.0.0/24"},
		{24, prefixes("10.200.0.0/24", "10.200.1.16/28"), "10.200.2.0/24"},
		{24, prefixes("10.200.0.0/23"), "10.200.2.0/24"},
		{23, prefixes("10.200.0.64/26"), "10.200.2.0/23"},
		{22, nil, "10.200.0.0/22"},
		{22, prefixes("10.200.3.255/32"), ""},
		{21, nil, ""},
	} {
		got, ok := nextFree(pool, tc.bits, tc.taken)
		if ok != (tc.want != "") || (ok && got.String() != tc.want) {
			t.Errorf("/%d beside %v: got %v %v, want %q", tc.bits, tc.taken, got, ok, tc.want)
		}
	}
}
