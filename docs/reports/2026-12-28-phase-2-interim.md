# peergate progress report — 2026-12-28 — phase 2 interim

## Summary
A NetBird server can now be backed up, rebuilt and replaced by its standby. CI
destroys the primary on every push and sees the devices come back without
enrolling again. The most important finding: after a planned change the devices
stayed connected to the old server and never came over; this is fixed.

## Completed steps (this period)
| Step | Commit | One sentence |
| --- | --- | --- |
| 01-backup | 2ec0e39 | Encrypted backup of the running server, with retention |
| 02-restore | ed18715 | Rebuild a server from a backup, or prove that a backup works |
| 03-standby-relay | 0711806 | The standby copies the backups; each server has its own relay |
| 04-failover | 6494560 | One command brings the standby into service; drill in CI |

## Measurements (one machine, two devices, almost empty database)
| Metric | Value | Previous | Target |
| --- | --- | --- | --- |
| Failover: API / devices back | 3–4 s / 6–9 s | – | – |
| Planned change: devices back | 7–15 s | – | – |
| Relay lost: devices connected again | 1–14 s | – | – |
| Install test / failover test | 75 s / 99 s | 68 s / – | – |

## New decisions
- D-020 to D-024: encryption with age, dumps while running, restore refuses to overwrite, standby pulls, relays with own names
- D-025: Docker never starts NetBird; `peergate start` asks the other server first
- D-026: peergate shows the DNS change but does not make it
- D-027: a server that is not active closes connections for the domain

## Risks and open items
- The private backup key is lost -> no backup can be read; the user keeps two copies
- All times are from one machine; DNS and real networks come on top -> pilot (Phase 8)
- A real Let's Encrypt certificate was not requested yet -> pilot

## Next
- 05: measure what still works while the server is down; 06: gate, plan for Phase 3
- Needed from the user: confirm D-026; three DNS names for the pilot (domain, two relays)
