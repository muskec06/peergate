# peergate progress report — 2026-12-28 — phase 2 phase end

## Summary
Backup, restore, standby and failover work and are drilled in CI. How long the
network lives without its server is measured now. Most important finding: devices
keep talking, but a connection without traffic closes after 15 minutes and does
not come back before a server does, so a failover should not wait for hours.

## Completed steps (since the interim report)
| Step | Commit | One sentence |
| --- | --- | --- |
| 05-tunnel-survival | 1406468 | 35 minutes of outage measured in three variants, repeatable with one script |
| 06-gate | this commit | Phase 3 planned; "plan apply" is a step of its own now |

## Measurements (one machine, almost empty database)
| Metric | Value | Previous | Target |
| --- | --- | --- | --- |
| Failover: API / devices back | 3–4 s / 6–9 s | same | – |
| Outage: busy direct connections | work for 35 min | unknown | – |
| Outage: quiet direct connections | close after 15 min | unknown | – |
| Outage: relayed over the lost server | stop after 2–3 s | unknown | – |
| Return of the server: all reachable | within 1 min | – | – |

## New decisions
- none

## Risks and open items
- Restarted devices reach nobody during an outage -> failover.md tells users not to restart
- Keeping all connections open ("lazy connections" off) avoids the 15 minutes, but costs every device more -> decide in Phase 8 with the load test of Phase 7
- DNS and real networks are not measured -> pilot

## Next
- Phase 3: network plan as files, check, compare, apply
- Needed from the user: confirm D-026 (the DNS change at a failover is made by hand)
