# peergate progress report — 2026-12-28 — Phase 7 interim

## Summary
peergate can be installed by somebody who has not built it: the guide was followed on bare Debian
machines from an empty server to a reached device. An independent review found two serious holes in
restore and failover; both are fixed. Left before the pilot: upgrades and a load test.

## Completed steps (this period)
| Step | Commit | One sentence |
| --- | --- | --- |
| 01-hardening | e878aa4 | systemd units, pinned images and actions, scanners in CI, docs/security.md, fixes from the review |
| 02a-guide | 86d6bd3 | docs/guide.md, `peergate setup`, a test for links and options in the documents |
| 03a-packages | e27a658 | Archives for five platforms with licences and checksums from one script |
| 02b-emergencies | 52105e5 | Emergency pages, Turkish guide, list for the pilot, trial of the guide |

## Measurements
| Metric | Value | Previous | Target |
| --- | --- | --- | --- |
| Go tests / console tests | 150 / 23 | 143 / 23 | green |
| Install test / failover test (local) | 84 s / 112 s | 85 s / 101 s | under 2 min |
| Guide: device reached after the notebook joined | 2 s | – | – |
| Guide: server back after a reboot, by its timer | 82 s | – | under 2 min |

## New decisions
- D-042: a restore takes data and secrets from a backup, never what runs
- D-043: an invalid certificate keeps the other server off, but does not make it passive
- D-044: `peergate setup` makes the first administrator, without a token
- D-045: audit log in the user's settings when not run as root

## Risks and open items
- Let's Encrypt, Cloudflare, the dashboard and a real mail provider were never used -> pilot
- `remove` of the gateway script has never run -> 05-gate, needs the owner's go-ahead
- The GitHub repository is public although the licence is proprietary -> the owner decides

## Next
- 03b-upgrades, 04-load-test, 05-gate
- Needed from the user: the go-ahead for `remove` in a test container; public or private repository
