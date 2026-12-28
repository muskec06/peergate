# peergate progress report — 2026-12-28 — Phase 7 phase end

## Summary
peergate is ready for the pilot: packages, a guide that was followed on bare machines, upgrades with
a tested way back, and known limits. One processor carries 1000 devices, but only if NetBird's policy
"Default" is off. What is left needs real servers, names and devices.

## Completed steps (this period)
| Step | Commit | One sentence |
| --- | --- | --- |
| 03b-upgrades | 1607d5d | `peergate upgrade`, docs/deploy/upgrade.md, a test from NetBird 0.85.2 to 0.86.0 and back |
| 04-load-test | f4beb75 | Up to 1000 devices, 500 of them real clients; docs/deploy/sizing.md |
| 05-gate | 1a9382d | All tests, open points sorted, six steps for the pilot |

## Measurements
| Metric | Value | Previous | Target |
| --- | --- | --- | --- |
| Go tests / console tests | 153 / 23 | 150 / 23 | green |
| Failover test / upgrade test (local) | 105 s / 72 s | 112 s / – | under 2 min |
| Upgrade: clients back / after going back | 6 s / 22 s | – | under 1 min |
| 1000 devices: back after a restart / memory of NetBird | 5 s / 290 MB | – | 2 GB server |
| CI, longest job | 188 s | – | under 5 min |

## New decisions
- D-046: `peergate upgrade` wants a fresh backup; the way back is that backup with the old peergate
- D-047: the policy "Default" is off in production; 2 vCPU and 2 GB for 1000 devices

## Risks and open items
- `remove` of the gateway script has never run; the owner did not agree yet -> first point of 8/03
- NetBird 0.86.1 is not taken: it only changes how a client package is built -> next version that matters
- Let's Encrypt, Cloudflare, the dashboard, real mail -> 8/01 and 8/02; kernel WireGuard, iPhone -> 8/03
- Lazy connections on or off -> 8/04; relay traffic -> 8/05; an operator who works alone -> 8/06
- Port 443 has no limit of connections for each address -> firewall of the provider, 8/01
- The repository is public although the licence is proprietary -> the owner decides
- The install test ran in Actions only: leftovers of other tests had its addresses here; tests avoid that now
- Dropped: secrets of the activity and IdP stores outside config.yaml; the file is readable by root only

## Next
- 8/01 primary server, 8/02 standby, 8/03 first site
- Needed from the user: the list in docs/pilot.md, and approval in each session of the pilot
