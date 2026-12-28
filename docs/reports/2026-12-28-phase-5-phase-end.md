# peergate progress report — 2026-12-28 — phase 5 phase end

## Summary
A new site or device now takes one key and, for a gateway, one script. The way
from the plan to a reached device is tested from end to end in the lab, with two
sites that have the same LAN.

## Completed steps (this period)
| Step | Commit | One sentence |
| --- | --- | --- |
| 01-setup-keys | d87cb7e | Keys that put a device into one group of the plan, for a day and one device by default |
| 02-gateway-script | c7c328e | One readable script makes a Debian or Alpine machine a gateway, also for virtual ranges |
| 03-enrollment-test | c7c328e | Gateways, notebooks, restart and replacement in one test of 35 seconds |

## Measurements
| Metric | Value | Previous | Target |
| --- | --- | --- | --- |
| Time from script and key to a reached device (lab) | under 10 s | – | – |
| Site back after both gateways restart (lab) | about 8 s | – | – |
| Go tests / console tests | 121 / 19 | 118 / 19 | green |

## New decisions
- D-035: keys are narrow and short-lived
- D-036: gateways are set up by a script, without an agent of peergate

## Risks and open items
- `remove` of the gateway script has never run -> Phase 6 gate, before the pilot
- The lab has no kernel WireGuard and no embedded hardware -> pilot
- NetBird documents no steps for iPhone -> try one in the pilot
- NetBird does not say centrally which device is relayed; only totals of the relay -> Phase 6 shows those

## Next
- Phase 6: health checks, alerts, actions in the console
- Needed from the user: nothing until the pilot; then a mail server or webhook for alerts
