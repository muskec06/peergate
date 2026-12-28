package plan

import (
	"cmp"
	"fmt"
	"net/netip"
	"slices"

	"github.com/muskec06/peergate/internal/deploy"
)

var (
	// Only these ranges belong to nobody on the internet.
	privateRanges = prefixes("10.0.0.0/8", "172.16.0.0/12", "192.168.0.0/16", "100.64.0.0/10")

	serverRange = netip.MustParsePrefix(deploy.EdgeSubnet)

	// commonRanges is where users often are when they need a site. From there a
	// LAN with the same addresses cannot be reached.
	commonRanges = []commonRange{
		{netip.MustParsePrefix("192.168.0.0/24"), "home routers"},
		{netip.MustParsePrefix("192.168.1.0/24"), "home routers"},
		{netip.MustParsePrefix("192.168.2.0/24"), "home routers"},
		{netip.MustParsePrefix("192.168.8.0/24"), "mobile routers"},
		{netip.MustParsePrefix("192.168.43.0/24"), "Android hotspots"},
		{netip.MustParsePrefix("192.168.178.0/24"), "home routers"},
		{netip.MustParsePrefix("172.20.10.0/28"), "iPhone hotspots"},
		{netip.MustParsePrefix("172.17.0.0/16"), "Docker"},
		{netip.MustParsePrefix("10.0.0.0/24"), "home routers"},
	}
)

type commonRange struct {
	netip.Prefix
	where string
}

// largestLAN is the biggest LAN without a warning, in prefix bits.
const largestLAN = 20

func prefixes(list ...string) []netip.Prefix {
	var out []netip.Prefix
	for _, s := range list {
		out = append(out, netip.MustParsePrefix(s))
	}
	return out
}

// Seen returns the range under which the other devices see the LAN.
func (l *LAN) Seen() netip.Prefix {
	if l.Virtual.IsValid() {
		return l.Virtual
	}
	return l.CIDR
}

// SeenAddr returns the address under which the others see a device: the same
// place in the virtual range as in the real one.
func (l *LAN) SeenAddr(d Device) netip.Addr {
	if !l.Virtual.IsValid() {
		return d.Address
	}
	base, from, to := l.CIDR.Addr().As4(), d.Address.As4(), l.Virtual.Addr().As4()
	for i := range to {
		to[i] |= from[i] &^ base[i]
	}
	return netip.AddrFrom4(to)
}

type placedLAN struct {
	*LAN
	site, name string
	seenPos    Pos
}

func (l placedLAN) String() string { return fmt.Sprintf("LAN %s of site %s", l.name, l.site) }

// CheckAddresses finds conflicts between the addresses of the plan.
func (p *Plan) CheckAddresses() []Problem {
	var problems []Problem
	report := func(warning bool, pos Pos, format string, args ...any) {
		problems = append(problems, Problem{Pos: pos, Warning: warning, Text: fmt.Sprintf(format, args...)})
	}
	fail := func(pos Pos, format string, args ...any) { report(false, pos, format, args...) }
	warn := func(pos Pos, format string, args ...any) { report(true, pos, format, args...) }

	// Ranges that could not be read are reported by Load and skipped here.
	overlap := func(a, b netip.Prefix) bool { return a.IsValid() && b.IsValid() && a.Overlaps(b) }
	checkRange := func(pos Pos, what string, r netip.Prefix) {
		if !r.IsValid() {
			return
		}
		if !slices.ContainsFunc(privateRanges, func(p netip.Prefix) bool { return p.Bits() <= r.Bits() && p.Contains(r.Addr()) }) {
			fail(pos, "%s: %s is not inside a private range (10.0.0.0/8, 172.16.0.0/12, 192.168.0.0/16, 100.64.0.0/10)", what, r)
		}
		if overlap(r, serverRange) {
			fail(pos, "%s: %s overlaps %s, which the peergate servers use themselves", what, r, serverRange)
		}
	}
	checkRange(p.overlayPos, "overlay", p.Overlay)
	checkRange(p.poolPos, "virtual_pool", p.VirtualPool)
	if overlap(p.Overlay, p.VirtualPool) {
		fail(p.poolPos, "virtual_pool %s overlaps the overlay %s", p.VirtualPool, p.Overlay)
	}

	var lans []placedLAN
	for _, id := range sorted(p.Sites) {
		for _, name := range sorted(p.Sites[id].LANs) {
			lan := placedLAN{p.Sites[id].LANs[name], id, name, Pos{}}
			lan.seenPos = lan.pos
			if lan.Virtual.IsValid() {
				lan.seenPos = lan.virtualPos
			}
			if lan.CIDR.IsValid() {
				lans = append(lans, lan)
			}
		}
	}
	free := p.freeRanges(lans)

	for _, l := range lans {
		what := l.String()
		checkRange(l.pos, what, l.CIDR)
		if overlap(l.CIDR, p.Overlay) {
			fail(l.pos, "%s: %s overlaps the overlay %s", what, l.CIDR, p.Overlay)
		}
		if overlap(l.CIDR, p.VirtualPool) {
			fail(l.pos, "%s: %s overlaps the virtual_pool %s", what, l.CIDR, p.VirtualPool)
		}
		if l.CIDR.Bits() < largestLAN {
			warn(l.pos, "%s: %s is very large and will collide sooner or later; use the range that the devices are in", what, l.CIDR)
		}
		if v := l.Virtual; v.IsValid() {
			if v.Bits() != l.CIDR.Bits() {
				fail(l.virtualPos, "%s: virtual %s must have the same size as %s", what, v, l.CIDR)
			}
			if !p.VirtualPool.IsValid() {
				fail(l.virtualPos, "%s: virtual needs a virtual_pool in %s", what, orgFile)
			} else if !p.VirtualPool.Contains(v.Addr()) || v.Bits() < p.VirtualPool.Bits() {
				fail(l.virtualPos, "%s: virtual %s is not inside the virtual_pool %s", what, v, p.VirtualPool)
			}
		} else if i := slices.IndexFunc(commonRanges, func(c commonRange) bool { return overlap(c.Prefix, l.CIDR) }); i >= 0 {
			warn(l.pos, "%s: %s is common on %s; who sits in such a network cannot reach the site%s", what, l.CIDR, commonRanges[i].where, free(l))
		}
		p.checkDevices(l, fail)
	}

	for i, b := range lans {
		for _, a := range lans[:i] {
			switch {
			case a.site == b.site && overlap(a.CIDR, b.CIDR):
				fail(b.pos, "%s: %s overlaps LAN %s (%s) of the same site; the gateway cannot tell them apart", b, b.CIDR, a.name, a.CIDR)
			case overlap(a.Seen(), b.Seen()):
				l := b
				if b.Virtual.IsValid() && !a.Virtual.IsValid() {
					l = a
				}
				fail(b.seenPos, "%s: %s overlaps %s (%s)%s", b, b.Seen(), a, a.Seen(), free(l))
			case overlap(a.CIDR, b.CIDR) && a.Virtual.IsValid() != b.Virtual.IsValid():
				real, other := a, b
				if a.Virtual.IsValid() {
					real, other = b, a
				}
				warn(real.pos, "%s: %s is also used by %s; who sits there cannot reach this one%s", real, real.CIDR, other, free(real))
			}
		}
	}
	return problems
}

func (p *Plan) checkDevices(l placedLAN, fail func(Pos, string, ...any)) {
	names := sorted(l.Devices)
	slices.SortStableFunc(names, func(a, b string) int { return cmp.Compare(l.Devices[a].pos.Line, l.Devices[b].pos.Line) })
	owner := map[netip.Addr]string{}
	for _, name := range names {
		d := l.Devices[name]
		if !l.CIDR.Contains(d.Address) {
			fail(d.pos, "device %s: %s is not in %s of %s", name, d.Address, l.CIDR, l)
			continue
		}
		if l.CIDR.Bits() < 31 && (d.Address == l.CIDR.Addr() || !l.CIDR.Contains(d.Address.Next())) {
			fail(d.pos, "device %s: %s is the first or last address of %s, which no device can have", name, d.Address, l.CIDR)
		}
		if other, taken := owner[d.Address]; taken {
			fail(d.pos, "device %s: %s is already the address of %s", name, d.Address, other)
			continue
		}
		owner[d.Address] = name
	}
}

// freeRanges returns a function that suggests a virtual range for a LAN, as the
// end of a message. A LAN always gets the same one, and no two get the same.
func (p *Plan) freeRanges(lans []placedLAN) func(placedLAN) string {
	taken := []netip.Prefix{}
	for _, l := range lans {
		if l.Virtual.IsValid() {
			taken = append(taken, l.Virtual)
		}
	}
	given := map[*LAN]string{}
	return func(l placedLAN) string {
		if text, ok := given[l.LAN]; ok {
			return text
		}
		if !p.VirtualPool.IsValid() {
			return "; set a virtual_pool in " + orgFile + " and give the LAN a virtual range from it"
		}
		r, ok := nextFree(p.VirtualPool, l.CIDR.Bits(), taken)
		if !ok {
			return "; the virtual_pool has no free range of this size"
		}
		taken = append(taken, r)
		given[l.LAN] = fmt.Sprintf("; free for %s: virtual: %s", l, r)
		return given[l.LAN]
	}
}

// nextFree finds the first range of the given size in pool that overlaps none
// of taken.
func nextFree(pool netip.Prefix, bits int, taken []netip.Prefix) (netip.Prefix, bool) {
	if bits < pool.Bits() {
		return netip.Prefix{}, false
	}
	r := netip.PrefixFrom(pool.Addr(), bits)
	for pool.Contains(r.Addr()) {
		i := slices.IndexFunc(taken, r.Overlaps)
		if i < 0 {
			return r, true
		}
		// Continue behind the larger of the two.
		last := lastAddr(r)
		if t := lastAddr(taken[i]); last.Less(t) {
			last = t
		}
		next := last.Next()
		if !next.IsValid() {
			break
		}
		r = netip.PrefixFrom(next, bits)
	}
	return netip.Prefix{}, false
}

func lastAddr(p netip.Prefix) netip.Addr {
	a := p.Addr().As4()
	for bit := p.Bits(); bit < 32; bit++ {
		a[bit/8] |= 1 << (7 - bit%8)
	}
	return netip.AddrFrom4(a)
}
