# Status

Each session does the first "pending" or "partial" step in the table below.
Rules: CLAUDE.md -> "Session routine". When a phase ends, its gate step puts
the next phase's table here.

**Next step:** phase-6/01-health-checks
**Report counter:** 0/4 completed steps (interim report at 4; phase report at phase end)
**Last report:** docs/reports/2026-12-28-phase-5-phase-end.md
**Completed phases:** 0, 1, 2, 3, 4, 5

## Phases

| Phase | Name | Steps | Status |
| --- | --- | --- | --- |
| 0 | Foundation | 4 | done |
| 1 | Deploy kit | 4 | done |
| 2 | Backup and failover | 6 | done |
| 3 | Network plan | 6 | done |
| 4 | API and read-only console | 7 | done |
| 5 | Enrollment and gateways | 4 | done |
| 6 | Monitoring and actions | 5 | active |
| 7 | Release | 5 | pending |
| 8 | Pilot (real infrastructure) | 6 | pending |

## Phase 6 — Monitoring and actions

| Step | Status | Commit |
| --- | --- | --- |
| [01-health-checks](steps/phase-6/01-health-checks.md) | pending | |
| [01b-relay-traffic](steps/phase-6/01b-relay-traffic.md) | pending | |
| [02-alerts](steps/phase-6/02-alerts.md) | pending | |
| [03-console-actions](steps/phase-6/03-console-actions.md) | pending | |
| [04-gate](steps/phase-6/04-gate.md) | pending | |

## Handover notes (last 3)

Older notes: docs/history/phase-0.md, docs/history/phase-1.md, docs/history/phase-2.md, docs/history/phase-3.md, docs/history/phase-4.md, docs/history/phase-5.md

### phase-5/04-gate — done (65dacaa)
- What exists: step files in docs/steps/phase-6, phase report, Phase 5 table and notes in docs/history/phase-5.md; review of the key handling: the script now cleans up after Ctrl-C too.
- Next step will use: `readiness.Report.Problems`, `Device.Missing`, `inventory.Source.Problem`; relay metrics on port 9090 of the NetBird server.
- Run: `scripts/enroll-test.sh`
- Decision: none.

### phase-5/03-enrollment-test — done (c7c328e)
- What exists: scripts/enroll-test.sh, deploy/enroll-test (bare Debian 12 and Alpine 3.22), profile `enroll` in deploy/lab, docs/deploy/enroll.md.
- Next step will use: nothing new.
- Run: `scripts/enroll-test.sh` (after plan-test.sh and serve-test.sh)
- Decision: none.
- Open/problem: the lab has no kernel WireGuard; NetBird documents no steps for iPhone; a replaced gateway has to be deleted by hand.

### phase-5/02-gateway-script — done (c7c328e)
- What exists: internal/enroll/gateway.sh.tmpl (check, install, status, remove), `enroll.GatewayScript`, `peergate gateway script <dir> <site>`, `deploy.NetBirdVersion`.
- Next step will use: the script reads the key from stdin; `NETBIRD_TARBALL` replaces the download.
- Run: `scripts/enroll-test.sh`
- Decision: D-036.
- Open/problem: `remove` has never run, neither here nor in CI; test it before the pilot. The checksums in gateway.go belong to NetBird 0.86.0 and change with versions.env.

## Tried and rejected
- (nothing yet)
