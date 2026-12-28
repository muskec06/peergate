# Phase 4 — API and read-only console (finished 2026-12-28)

| Step | Status | Commit |
| --- | --- | --- |
| [01-api-auth-audit](../steps/phase-4/01-api-auth-audit.md) | done | 15dd640 |
| [02-inventory-sync](../steps/phase-4/02-inventory-sync.md) | done | 15dd640 |
| [03-web-skeleton](../steps/phase-4/03-web-skeleton.md) | done | 5d91ee1 |
| [04-fleet-overview](../steps/phase-4/04-fleet-overview.md) | done | 345ca74 |
| [05-site-device-pages](../steps/phase-4/05-site-device-pages.md) | done | 345ca74 |
| [06-backup-status-page](../steps/phase-4/06-backup-status-page.md) | done | 03ea10c |
| [07-gate](../steps/phase-4/07-gate.md) | done | 84de84b |

## Handover notes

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

### phase-4/04-fleet-overview — done (345ca74)
- What exists: src/pages/Overview.tsx, Sites.tsx, Devices.tsx (filters, order and page in the address); `Device.Missing` in internal/store/inventory.go (offline, but connected 90 % of the week before); serve-test.sh sees a stopped gateway in a real browser.
- Next step will use: `ConnectedLabel`, `SiteStateLabel`.
- Run: `scripts/serve-test.sh`
- Decision: none.

### phase-4/03-web-skeleton — done (5d91ee1)
- What exists: web/ (React, own components in src/ui.tsx, src/style.css, src/i18n with a test for missing keys and text outside the translations), internal/web (embeds the build), web/e2e/watch-site.mjs, CI job `web`, docs/console.md.
- Next step will use: `useApi`, `Table`, `State`, `SourceNote`.
- Run: `cd web && npm run check && npm test && npm run build`
- Decision: none. `go build` without a built console works and shows a hint.
- Open/problem: `peergate` from `go build` alone has no console; the release build of Phase 7 must run npm first.

### phase-4/02-inventory-sync — done (15dd640)
- What exists: internal/inventory (`Fetch`, `Syncer`, `Snapshot`), history of connections in internal/store/inventory.go, `/api/v1/status|devices|sites`, scripts/serve-test.sh.
- Next step will use: these answers; lists have `q`, `sort`, `offset`, `limit`.
- Run: `scripts/serve-test.sh`
- Decision: D-033.
- Open/problem: while peergate does not run, no changes of connections are recorded.

### phase-4/01-api-auth-audit — done (15dd640)
- What exists: internal/store (SQLite: users, sessions, audit log that cannot be changed), internal/api (login, sessions, roles, limiter, headers), `peergate serve`, `peergate user`.
- Next step will use: `api.New`, `store.Store`.
- Run: `go test ./internal/api ./internal/store`
- Decision: D-031, D-032.
