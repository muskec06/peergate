# Status

Each session does the first "pending" or "partial" step in the table below.
Rules: CLAUDE.md -> "Session routine". When a phase ends, its gate step puts
the next phase's table here.

**Next step:** phase-5/01-setup-keys
**Report counter:** 0/4 completed steps (interim report at 4; phase report at phase end)
**Last report:** docs/reports/2026-12-28-phase-4-phase-end.md
**Completed phases:** 0, 1, 2, 3, 4

## Phases

| Phase | Name | Steps | Status |
| --- | --- | --- | --- |
| 0 | Foundation | 4 | done |
| 1 | Deploy kit | 4 | done |
| 2 | Backup and failover | 6 | done |
| 3 | Network plan | 6 | done |
| 4 | API and read-only console | 7 | done |
| 5 | Enrollment and gateways | 4 | active |
| 6 | Monitoring and actions | 4 | pending |
| 7 | Release | 5 | pending |
| 8 | Pilot (real infrastructure) | 6 | pending |

## Phase 5 — Enrollment and gateways

| Step | Status | Commit |
| --- | --- | --- |
| [01-setup-keys](steps/phase-5/01-setup-keys.md) | pending | |
| [02-gateway-script](steps/phase-5/02-gateway-script.md) | pending | |
| [03-enrollment-test](steps/phase-5/03-enrollment-test.md) | pending | |
| [04-gate](steps/phase-5/04-gate.md) | pending | |

## Handover notes (last 3)

Older notes: docs/history/phase-0.md, docs/history/phase-1.md, docs/history/phase-2.md, docs/history/phase-3.md, docs/history/phase-4.md

### phase-4/07-gate — done (84de84b)
- What exists: step files in docs/steps/phase-5, phase report, Phase 4 table and notes in docs/history/phase-4.md; security review of the console (fixes in this commit), contrast of all colors at least 4.5:1.
- Next step will use: `Client` in internal/netbird (setup keys), `plan.GatewayPrefix`, `plan.RolePrefix`, `audit.Log`.
- Run: `scripts/serve-test.sh`
- Decision: none.

### phase-4/06-backup-status-page — done (03ea10c)
- What exists: internal/readiness (`Watcher`, `Report`, problems as codes), `backup.LoadServed` (visits of the standby), `/api/v1/failover`, src/pages/Failover.tsx, `peergate serve --dir --backups`.
- Next step will use: `Report.Problems` is the base for alerts in Phase 6.
- Run: `go test ./internal/readiness`
- Decision: D-034.
- Open/problem: a trial restore on the user's computer is not known to the console.

### phase-4/05-site-device-pages — done (345ca74)
- What exists: src/pages/Site.tsx, Device.tsx, Access.tsx; internal/inventory/access.go (`SiteAccess`, `DeviceAccess`).
- Next step will use: nothing new.
- Run: `cd web && npm test`
- Decision: none.
- Open/problem: NetBird's API does not say whether a connection is direct or relayed; the page says so. Only the client knows it (`netbird status`); a source is planned for Phase 6 (health checks from a gateway).

## Tried and rejected
- (nothing yet)
