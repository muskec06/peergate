# peergate progress report — 2026-12-28 — phase 0 phase end

## Summary
The foundation is in place: Go skeleton, a container lab with a real NetBird server and two clients, and a typed API client with an audit hook. The lab runs both in the cloud session and in GitHub Actions, so later phases can be tested without real servers. Most important finding: NetBird's API replaces whole objects on update and would silently empty a group; the client guards against this.

## Completed steps (this period)
| Step | Commit | One sentence |
| --- | --- | --- |
| 01-skeleton | fcbc5b0 | Module, CLI, setup script, CI, license and docs structure |
| 02-lab | d46b775 | NetBird 0.86.0 on PostgreSQL with two clients, started by one script |
| 03-netbird-client | 949ef4f | API client for peers, groups, keys, policies, routes, networks, events and account |
| 04-gate | this push | All checks run, Phase 1 planned |

## Measurements
| Metric | Value | Previous | Target |
| --- | --- | --- | --- |
| Tests / status | 19 test functions, all pass | first report | green |
| Lab: peers connected / failover drill time | 2 of 2 / not built yet | first report | 2 of 2 / set in Phase 2 |
| Lab cold start (images present) | 8.5 s | first report | none set |
| CI duration (step 02 run) | `test` 21 s, `lab` 42 s | first report | lab under 10 min |

## New decisions
- D-001 to D-012: planning decisions (base, scope, license, stack)
- D-013: lab pins NetBird 0.86.0, all stores in PostgreSQL, client defaults kept
- D-014: no state-changing API call without an audit entry; writes retried only after HTTP 429

## Risks and open items
- Idle peers are normal (lazy connections) -> health checks in Phase 6 must not report them as offline
- The server exits at start if it cannot download GeoLite2 -> decided in Phase 1 step 01
- NetBird 0.86.0 creates network routers enabled even when asked not to -> the client corrects it; re-check on upgrades

## Next
- Phase 1: `peergate init`, TLS and host checks, clean-machine install test, gate
- Needed from the user: nothing for step 01; the DNS provider of the domain may be asked in step 02
