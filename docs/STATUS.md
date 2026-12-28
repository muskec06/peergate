# Status

Each session does the first "pending" or "partial" step in the table below.
Rules: CLAUDE.md -> "Session routine". When a phase ends, its gate step puts
the next phase's table here.

**Next step:** phase-4/01-api-auth-audit
**Report counter:** 0/4 completed steps (interim report at 4; phase report at phase end)
**Last report:** docs/reports/2026-12-28-phase-3-phase-end.md
**Completed phases:** 0, 1, 2, 3

## Phases

| Phase | Name | Steps | Status |
| --- | --- | --- | --- |
| 0 | Foundation | 4 | done |
| 1 | Deploy kit | 4 | done |
| 2 | Backup and failover | 6 | done |
| 3 | Network plan | 6 | done |
| 4 | API and read-only console | 7 | active |
| 5 | Enrollment and gateways | 4 | pending |
| 6 | Monitoring and actions | 4 | pending |
| 7 | Release | 5 | pending |
| 8 | Pilot (real infrastructure) | 6 | pending |

## Phase 4 — API and read-only console

| Step | Status | Commit |
| --- | --- | --- |
| [01-api-auth-audit](steps/phase-4/01-api-auth-audit.md) | pending | |
| [02-inventory-sync](steps/phase-4/02-inventory-sync.md) | pending | |
| [03-web-skeleton](steps/phase-4/03-web-skeleton.md) | pending | |
| [04-fleet-overview](steps/phase-4/04-fleet-overview.md) | pending | |
| [05-site-device-pages](steps/phase-4/05-site-device-pages.md) | pending | |
| [06-backup-status-page](steps/phase-4/06-backup-status-page.md) | pending | |
| [07-gate](steps/phase-4/07-gate.md) | pending | |

## Handover notes (last 3)

Older notes: docs/history/phase-0.md, docs/history/phase-1.md, docs/history/phase-2.md, docs/history/phase-3.md

### phase-3/06-gate — done (9424d4b)
- What exists: step files in docs/steps/phase-4, phase report, Phase 3 table and notes in docs/history/phase-3.md.
- Next step will use: `audit.Sink` for an audit log in SQLite.
- Run: `scripts/plan-test.sh ; scripts/same-lan-test.sh`
- Decision: none.

### phase-3/05-plan-apply — done (6bec95d)
- What exists: internal/plan/apply.go, `Client.Proxy` in internal/netbird, internal/audit (`Entry`, `Sink`, `Log`, `File`), `peergate plan check|export|diff|apply`, docs/plan.md, scripts/plan-test.sh.
- Next step will use: `audit.Sink`.
- Run: `scripts/plan-test.sh`
- Decision: D-030.
- Open/problem: the lab test does not cover the removal of a site or `tofu destroy`; removals are covered by unit tests of the diff only.

### phase-3/04-plan-diff — done (6bec95d)
- What exists: internal/plan/diff.go (plan against NetBird, change by change); 200 sites with 12000 devices are checked, exported and compared in 25 ms.
- Next step will use: `Diff.Code()`, which changes when the diff changes.
- Run: `go test ./internal/plan`
- Decision: none.

## Tried and rejected
- (nothing yet)
