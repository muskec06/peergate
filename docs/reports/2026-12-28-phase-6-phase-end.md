# peergate progress report — 2026-12-28 — phase 6 phase end

## Summary
peergate now notices problems, tells people by e-mail and webhook, and lets
operators make keys, gateway scripts and backups in the console. An independent
review found no way around the permissions and six faults, mostly in the delivery
of alerts; all are fixed. This report also covers the interim one after 4 steps.

## Completed steps (this period)
| Step | Commit | One sentence |
| --- | --- | --- |
| 01-health-checks | b375399 | Problems open after 2 minutes and close by themselves |
| 01b-relay-traffic | afabb3c | Traffic of the relay per month, for the quota of the server |
| 02-alerts | afabb3c | One message when a problem begins and one when it ends, also over a restart |
| 03-console-actions | 83ac10e | Keys, gateway scripts and backups for operators, with the password asked again |

## Measurements
| Metric | Value | Previous | Target |
| --- | --- | --- | --- |
| Go tests / console tests | 143 / 23 | 121 / 19 | green |
| Install test / failover test (local) | 85 s / 101 s | 97 s / 121 s | under 2 min |
| Known vulnerabilities (govulncheck, npm audit) | 0 / 0 | – | 0 |

## New decisions
- D-037: something is a problem only after 2 minutes
- D-038: relay metrics only on 127.0.0.1:19090
- D-039: alerts by SMTP and signed webhook, no third party
- D-040: actions need a second token and the password again
- D-041: limits for wrong passwords behind the SSH tunnel

## Risks and open items
- NetBird 0.86.0 lets only admins make keys, so the optional action token controls the whole network -> the owner decides whether to use it
- `remove` of the gateway script has never run -> phase 7/01, needs the owner's go-ahead
- Alerts were never sent through a real mail provider -> pilot
- The GitHub repository is public although the licence is proprietary -> the owner decides

## Next
- Phase 7: hardening, documentation, packages and upgrades, load test
- Needed from the user: the go-ahead for `remove` in a test container; public or private repository
