# 02 — IP validator

**Goal:** An address conflict is found at the desk, not on a construction site.

**To do**
- Errors: overlapping LANs of different sites as devices would see them, a LAN that overlaps the overlay range or Docker's networks on the servers (`EdgeSubnet` in internal/deploy), a device outside its LAN, the same address twice, host bits set in a CIDR, public ranges.
- Warnings: LANs that collide with common home and hotspot networks (192.168.0.0/24, 192.168.1.0/24, 192.168.43.0/24, 172.20.10.0/28 ...), because users sit in them; LANs larger than needed.
- Two sites with the same LAN are normal in the field. Allow a site to declare a `virtual` CIDR of the same size, which the gateway translates one to one; suggest a free one from a pool in the organization file. Check in the lab that NetBird routes to such a range and that a Linux gateway with NETMAP rules works with NetBird's own firewall rules; if not, record it and choose another way.
- `peergate plan check` shows all this; exit code 1 on errors only.

**Done when:** tests cover each rule, and the lab shows two sites with the same LAN reached at the same time.

**Out of scope:** setting up real gateways (Phase 5), IPv6 LANs.
