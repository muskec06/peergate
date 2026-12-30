# peergate progress report — 2026-12-30 — Phase 8 interim

## Summary
Every step of the pilot that needs no real server has been rehearsed. Since then the work goes into
what such a rehearsal shows only by chance: failover and restore were killed at every moment, which
found five faults. The versions are current. The real steps wait for the owner's servers.

## Completed steps (this period)
| Step | Commit | One sentence |
| --- | --- | --- |
| 05a-rehearsal | dabc5ba | A site behind a played mobile carrier; what a relay costs |
| 06a-rehearsal | 3d01fbe | Groups of 5, 20 and 100 devices, a lost device, a restore, a group taken back |
| 07-fault-injection | c3a7c44 | A failover and a restore survive an interruption at any moment |
| 08-versions | aae6fb7 | NetBird 0.86.1, OpenTofu 1.13.14; Traefik stays on 3.7 |

## Measurements
| Metric | Value | Previous | Target |
| --- | --- | --- | --- |
| Go tests / console tests | 162 / 23 | 155 / 23 | green |
| Moments at which failover and restore are killed | about 100, all recover | not tested | all recover |
| Restore with 124 devices connected | 21 s until all are back | not measured | known |
| Relay, one processor | about 300 Mbit/s | not measured | known |
| CI, longest test (`fault`) | about 390 to 460 s | 287 s | under 5 min, missed |

## New decisions
- D-051: `plan apply` deletes peergate's setup keys for a group that leaves the plan
- D-052: tests remove their containers when they pass
- D-053: commands that start, stop or replace a deployment lock it, and survive a lost SSH connection
- D-054: Traefik stays on 3.7 for the pilot

## Risks and open items
- Faults found late: a new server could stop itself after a failover, and a stopped one could start again -> corrected, both are tested now
- Not tried: a full or broken disk; Windows, macOS, phones, kernel WireGuard, a real mail provider -> 01b to 05b
- Nobody is told about new versions or holes in the images -> a weekly check, offered to the owner
- The repository is public although the licence is proprietary -> owner

## Next
- 01b with the first real server; without servers: the weekly check, then more tests of the CLI and clients
- Needed from the owner: the list in docs/pilot.md, and approval in each session
