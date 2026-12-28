# 04 — Failover and drill

**Goal:** A human brings the standby into service with one command, and CI proves it on every push.

**To do**
- `peergate failover` on the standby: show the age of the newest backup and what is lost since then, require typing the domain name to confirm, then restore, start the profile `active` and check the API. No automatic trigger of any kind (D-006).
- Refuse while the primary still answers, unless the user states that it is fenced off. Two active management servers are the worst case.
- A returning old primary must not start NetBird again by itself (its containers have `restart: unless-stopped`): find a way that works when it was off during the failover, for example a start guard that compares a generation number or checks who holds the domain. Record the decision.
- DNS: peergate prints the exact change (record, new address, TTL). Changing it through the Cloudflare API is a separate, optional action with its own confirmation; build it only against a fake server, and ask the user before including it.
- Failback: documented procedure back to the primary, using the same commands.
- Drill in CI: destroy the primary, fail over, change the name resolution of the clients; they reconnect without enrolling again. Measure and print the time until the API answers and until the peers are connected.
- docs/deploy/failover.md: one page to follow under stress.

**Done when:** the drill passes in CI and prints its times.

**Out of scope:** real DNS and servers (Phase 8), alerts, the console.
