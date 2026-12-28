# Phase 4

## Handover notes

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
