# peergate progress report — 2026-12-28 — phase 1 phase end

## Summary
`peergate init` renders a complete NetBird server for the primary and the standby, and an automated test installs it from scratch, enrolls two clients through TLS and restarts it. Since the last report the project went from a lab to an installable deployment. Most important finding: until the first admin exists, anyone who can reach a new server can become its admin; the install guide keeps the firewall closed until then.

## Completed steps (this period)
| Step | Commit | One sentence |
| --- | --- | --- |
| 01-init | 02a5b4c | Renders Compose, NetBird, Traefik, PostgreSQL and dashboard files; secrets in one file |
| 02-tls-hardening | fab95a8 | Let's Encrypt through Cloudflare DNS or own certificates; read-only `peergate check host` |
| 03-install-test | 69cf73a | Clean install, relay-only client, restart and standby tested by one script |
| 04-gate | this push | All checks run, Phase 2 planned |

## Measurements
| Metric | Value | Previous | Target |
| --- | --- | --- | --- |
| Tests / status | 39 test functions, all pass | 19 | green |
| Lab: peers connected / failover drill time | 2 of 2 / not built yet | 2 of 2 / not built yet | 2 of 2 / set in Phase 2 |
| Install test (cloud session) | 36 to 42 s | none | under 10 min |

## New decisions
- D-015: geolocation and anonymous metrics off
- D-016: Traefik routes from a file, no access to the Docker socket
- D-017: secrets only in `.env`, never regenerated; standby does not start NetBird by itself
- D-018: Let's Encrypt with DNS-01 at Cloudflare, or own certificate files
- D-019: token creation at setup is on for the first start only

## Risks and open items
- No real certificate has been requested yet -> first step of the pilot
- An old primary that returns after a failover would start again -> Phase 2 step 04
- A second relay needs its own DNS name and certificate -> Phase 2 step 03
- The install test failed once in the gate because of a race in the test itself -> fixed; repeated runs pass

## Next
- Phase 2: backup, restore, standby sync and second relay, failover drill, outage measurements, gate
- Needed from the user: nothing for step 01; in step 04 whether peergate may change the DNS record at Cloudflare itself
