# peergate progress report — 2026-12-28 — phase 4 phase end

## Summary
peergate has a console, in Turkish and English: which sites are up, which devices
are missing, who may reach what, and whether the next failover would work. It only
reads. Phase 4 was done in one go, so the interim report is part of this one.

## Completed steps (this period)
| Step | Commit | One sentence |
| --- | --- | --- |
| 01-api-auth-audit | 15dd640 | Local users with two roles, sessions, an audit log that cannot be changed |
| 02-inventory-sync | 15dd640 | Devices and sites from NetBird, with 90 days of connection history |
| 03-web-skeleton | 5d91ee1 | Console inside the binary, two languages, light and dark |
| 04-fleet-overview | 345ca74 | Overview and lists; a browser test sees a stopped gateway |
| 05-site-device-pages | 345ca74 | One page for each site and device, with the access rules in words |
| 06-backup-status-page | 03ea10c | Shows 15 kinds of trouble with backup, standby and certificates |

## Measurements
| Metric | Value | Previous | Target |
| --- | --- | --- | --- |
| Reading 1000 devices and 200 sites (local fake) | 17 ms | – | – |
| Console, compressed | about 80 kB | – | – |
| Go tests / console tests | 118 / 19 | 107 / – | green |

## New decisions
- D-031 to D-033: SQLite and local users; loopback only; NetBird is read with the role auditor
- D-034: the state of the standby is known from its visits, without a new connection

## Risks and open items
- "Direct or relayed" is not in NetBird's API -> source planned for Phase 6
- The console is reached through SSH -> publishing it is a decision for Phase 7
- A security review found 10 weaknesses in login and sessions; 9 are fixed or limited. Open: the browser sends the session cookie to other services on localhost too -> gone once the console has its own name (Phase 7); limits for logins behind a proxy also belong there

## Next
- Phase 5: setup keys, gateway script, enrollment from end to end
- Needed from the user: nothing
