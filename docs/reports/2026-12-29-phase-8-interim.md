# peergate progress report — 2026-12-29 — Phase 8 interim

## Summary
The first four steps of the pilot were rehearsed without real servers, in a small internet of their
own with DNS, Cloudflare, Let's Encrypt, mail, a site and a home. Each rehearsal found faults that
would have cost time on real servers. The real steps wait for the owner's servers.

## Completed steps (this period)
| Step | Commit | One sentence |
| --- | --- | --- |
| 01a-rehearsal | e21f28c | First server: certificates, first login, backup, reboot |
| 02a-rehearsal | 5455dac | Standby: copies over SSH, timers, console, mail; two checks repaired |
| 03a-rehearsal | 3dc2fe7 | First site: plan, gateway, limits, outage; a cut line is noticed after 2 instead of 16 minutes |
| 04a-rehearsal | c44de0a | Failover drill with DNS, and the way back |

## Measurements
| Metric | Value | Previous | Target |
| --- | --- | --- | --- |
| Go tests / console tests | 155 / 23 | 153 / 23 | green |
| Failover: API and DNS / all devices back | 41 s / 468 s | 4 s / 9 s without DNS | known |
| Change over on purpose: API and DNS / all devices back | 21 s / 173 s | 15 s without DNS | known |
| CI, longest job (before the drill) | 287 s | 188 s | under 5 min |

## New decisions
- D-048: root may log in with a key on both servers
- D-049: Traefik gives up dead connections after 100 seconds
- D-050: devices may need up to 10 minutes after the DNS change of a failover

## Risks and open items
- While the devices look for the new server, relayed connections do not work: 7 minutes in the drill -> accept, or start clients again after the DNS change
- The loss of the active server is told by nobody unless a heartbeat service is set up -> owner, before the drill
- Not tried anywhere: Windows, macOS, phones, kernel WireGuard, firewalls of providers, a real mail provider -> 01b to 05
- The repository is public although the licence is proprietary -> owner

## Next
- 01b, 02b, 03b, 04b with real servers, then 05-mobile-relay and 06-rollout
- Needed from the owner: the list in docs/pilot.md, and approval in each session
