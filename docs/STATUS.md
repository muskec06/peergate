# Status

Each session does the first "pending" or "partial" step in the table below.
Rules: CLAUDE.md -> "Session routine". When a phase ends, its gate step puts
the next phase's table here.

**Next step:** phase-4/07-gate
**Report counter:** 2/4 completed steps (interim report at 4; phase report at phase end)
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
| [01-api-auth-audit](steps/phase-4/01-api-auth-audit.md) | done | 15dd640 |
| [02-inventory-sync](steps/phase-4/02-inventory-sync.md) | done | 15dd640 |
| [03-web-skeleton](steps/phase-4/03-web-skeleton.md) | done | 5d91ee1 |
| [04-fleet-overview](steps/phase-4/04-fleet-overview.md) | done | 345ca74 |
| [05-site-device-pages](steps/phase-4/05-site-device-pages.md) | done | 345ca74 |
| [06-backup-status-page](steps/phase-4/06-backup-status-page.md) | done | 03ea10c |
| [07-gate](steps/phase-4/07-gate.md) | pending | |

## Handover notes (last 3)

Older notes: docs/history/phase-0.md, docs/history/phase-1.md, docs/history/phase-2.md, docs/history/phase-3.md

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

### phase-4/04-fleet-overview — done (345ca74)
- What exists: src/pages/Overview.tsx, Sites.tsx, Devices.tsx (filters, order and page in the address); `Device.Missing` in internal/store/inventory.go (offline, but connected 90 % of the week before); serve-test.sh sees a stopped gateway in a real browser.
- Next step will use: `ConnectedLabel`, `SiteStateLabel`.
- Run: `scripts/serve-test.sh`
- Decision: none.

## Tried and rejected
- (nothing yet)
