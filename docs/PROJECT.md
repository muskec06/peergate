# peergate — project plan

Do not read end to end in a session; grep the section you need.

## 1. Problem and product
Hosted mesh VPN plans get expensive past a handful of users or devices.
NetBird can be self-hosted for free, but running it reliably for ~1000 devices
across many sites needs work NetBird's own dashboard does not do: a
repeatable install, backup and failover, an IP plan that survives overlapping
site LANs, bulk enrollment of embedded gateways, and one screen that says
whether everything is healthy. peergate is that layer.

First user: the owner's own organization (field sites such as solar plants
and construction sites, office users). Later option: sell it as a packaged
remote-access solution for field devices.

Not goals: a new VPN protocol, a NetBird fork, multi-tenancy, automatic
failover, replacing the NetBird dashboard for policy editing.

## 2. Architecture
```
plan files (git) --> peergate plan --> Terraform (netbird provider) --> NetBird API
                                                                          |
console (web, TR/EN) <--> peergate server (Go, SQLite) <--- sync --- NetBird API
                              |            |
                         backup/failover   health checks, alerts
                              |
        primary VPS (NetBird + PostgreSQL + relay)  ->  standby VPS (relay live, management stopped)
```
- NetBird owns peers, groups, policies, routes, setup keys.
- peergate owns sites, IP plan, backup/failover state, health history, audit log.
- Devices that cannot run a client (PLC, inverter, microcontroller) are reached
  through a gateway (NetBird routing peer) on the site LAN.

## 3. Facts checked on 2026-12-28 (re-check before relying on them)
- Self-hosted minimum: 1 CPU, 2 GB RAM; TCP 80/443 and UDP 3478 public.
- Default store is SQLite; PostgreSQL is recommended for production.
- Losing the server data directory loses all accounts, peers, policies and
  setup keys; every client must re-enroll. The data directory also holds the
  encryption key.
- Active-active HA (2+ management instances, load balancer, shared PostgreSQL)
  needs the commercial license. Multiple relay instances are supported.
- A self-hosted deployment is one account; no multi-tenancy.
- Traffic-event logging and event streaming are not in the open-source
  self-hosted edition; audit events are.
- An official Terraform provider manages peers, groups, policies, DNS, routes.
- Connections prefer direct P2P; behind carrier-grade NAT they fall back to
  the relay, so relayed traffic passes through the VPS.
- Linux uses kernel WireGuard when the module is present, userspace otherwise.
- Clients: Linux, Windows, macOS, iOS, Android, Docker, OpenWrt and others.
- NetBird's management, signal and relay code is AGPL-3.0 (see D-004).

Measured in the lab: what works while the server is away. Client and server
0.86.0, userspace WireGuard, 2026-12-28, 35 minutes; repeat with
`scripts/outage-test.sh stop|silent|always 35` (`always`: 20 minutes).

| During the outage | NetBird stopped, relay runs (`stop`) | Whole server silent (`silent`) |
| --- | --- | --- |
| Traffic on a direct connection | works for the whole test | works for the whole test |
| Traffic over a relay | works for the whole test | fails after seconds if it used the lost relay |
| First contact with a device that was idle | no | no |
| Direct connection without traffic | closed after 15 minutes, cannot reopen | the same |
| Device or client restarted | reaches nobody | reaches nobody |
| After the return | connected devices at once, idle ones within 30 seconds, restarted ones within a minute | the same |

With "lazy connections" switched off in the account settings (`always`) the
connections of idle devices stay open: after 20 minutes without the server a
quiet one still worked. Only a restart breaks them. The price is that every
device keeps a connection to every other that it may reach; decide in Phase 8.

A client in a container ends if the server answers with an error at the start, so
it needs `restart: unless-stopped`. Without it the device stayed away for good.

The official docs (how-to/lazy-connection, "When the Signal server is down") say
the same, except that kernel WireGuard on Linux does not close idle connections.

Resource use at 1000 peers: docs/deploy/sizing.md.

## 4. Phases
Step files exist for the current phase only; each phase gate writes the next
phase's step files from this list.

### Phase 0 — Foundation
01 skeleton · 02 lab (NetBird server + 2 clients in containers, ping) ·
03 NetBird API client (typed subset, audit hook) · 04 gate

### Phase 1 — Deploy kit
01 `peergate init`: render compose/config for the primary (NetBird, PostgreSQL, reverse proxy) ·
02 TLS without inbound dependency (DNS-01 or copied certs) and host hardening checklist/checks ·
03 clean-machine install test in CI · 04 gate

### Phase 2 — Backup and failover
01 backup (PostgreSQL dump + data dir + config, encrypted, retention) ·
02 restore and verification · 03 standby sync and second relay ·
04 failover script and drill in the lab (destroy primary, restore on standby, clients reconnect without re-enrollment; measure time) ·
05 measure tunnel survival during management outage · 06 gate

### Phase 3 — Network plan
01 plan schema (sites, networks, CIDRs, devices, roles, access rules) ·
02 IP validator (overlaps, site LAN collisions, NAT mapping suggestions) ·
03 Terraform export for the netbird provider · 04 plan diff against live state ·
05 plan apply (confirmed diff, audited) · 06 gate

### Phase 4 — API and read-only console
01 HTTP API skeleton, local auth, audit log · 02 inventory sync from NetBird ·
03 web skeleton, design system, i18n TR/EN · 04 fleet overview ·
05 site and device pages (connection type P2P/relayed, last seen) ·
06 backup/standby status page · 07 gate

### Phase 5 — Enrollment and gateways
01 setup-key issuing per site/role · 02 gateway bootstrap script (Linux, embedded-friendly, kernel WireGuard check) ·
03 end-to-end enrollment in the lab · 04 gate

### Phase 6 — Monitoring and actions
01 health checks (server, relay, backup age, cert expiry, peers offline/relayed) ·
02 alerts (email/webhook) · 03 console actions (issue key, run backup, start drill) with confirmation and audit · 04 gate

### Phase 7 — Release
01 security review and hardening · 02 install/operations docs (TR/EN) ·
03 packaging and upgrade path · 04 load test with many simulated peers · 05 gate

### Phase 8 — Pilot (real infrastructure, explicit user approval per step)
01 primary VPS · 02 standby VPS and backup · 03 first site and gateway ·
04 real failover drill with DNS · 05 relay throughput behind a mobile carrier · 06 rollout in groups

## 5. Console principles
Professional and calm: dense tables with search and filters, clear status
colors with text labels, no decorative charts. Every destructive or
infrastructure action needs a confirmation that names the target. Works on a
phone for status checks. Turkish and English.

## 6. Sizing
Primary and standby: 2 vCPU, 2 GB RAM each; 1 vCPU carries 1000 devices too, if
the policy "Default" is off. Measured: docs/deploy/sizing.md. With many devices behind mobile
carriers, bandwidth and traffic quota matter more than CPU, and the VPS
should be close to the devices (Türkiye or nearby).
