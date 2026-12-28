# peergate progress report — 2026-12-28 — phase 3 phase end

## Summary
The whole network is now described in a few files: sites, LANs, roles, access.
peergate checks them, shows the difference to NetBird and applies it after a
confirmation. The most important finding: two sites with the same LAN can be
reached at the same time, but the gateway has to translate behind NetBird's
filter, not in front of it. Phase 3 was done in one go, so the interim report
after four steps is part of this one.

## Completed steps (this period)
| Step | Commit | One sentence |
| --- | --- | --- |
| 01-plan-schema | e0fe076 | Plan files with errors that name file and line |
| 02-ip-validator | 381d25e | Finds overlaps and equal LANs, suggests virtual ranges |
| 03-terraform-export | 14fabf5 | The plan as input for the official Terraform provider |
| 04-plan-diff | 6bec95d | Difference between plan and NetBird, change by change |
| 05-plan-apply | 6bec95d | Applies exactly the difference that was shown, with an audit log |

## Measurements
| Metric | Value | Previous | Target |
| --- | --- | --- | --- |
| Check, export, compare: 200 sites, 12000 devices | 25 ms | – | – |
| Lab tests: plan / same LAN | 14 s / 13 s | – | – |

## New decisions
- D-028: virtual ranges, translated in a second network namespace of the gateway
- D-029: the plan owns only NetBird objects whose names begin with `pg/`
- D-030: OpenTofu applies the plan, behind a proxy in peergate that audits every write

## Risks and open items
- Removing a site is covered by unit tests, not in the lab -> look closely at the first real removal
- The translation was tested with containers only -> Phase 5 script, then the pilot

## Next
- Phase 4: API and read-only console
- Needed from the user: real list of sites, LANs and roles, before the pilot
