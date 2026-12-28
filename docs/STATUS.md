# Status

Each session does the first "pending" or "partial" step in the table below.
Rules: CLAUDE.md -> "Session routine". When a phase ends, its gate step puts
the next phase's table here.

**Next step:** phase-6/03-console-actions
**Report counter:** 3/4 completed steps (interim report at 4; phase report at phase end)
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
| [01-health-checks](steps/phase-6/01-health-checks.md) | done | b375399 |
| [01b-relay-traffic](steps/phase-6/01b-relay-traffic.md) | done | afabb3c |
| [02-alerts](steps/phase-6/02-alerts.md) | done | afabb3c |
| [03-console-actions](steps/phase-6/03-console-actions.md) | pending | |
| [04-gate](steps/phase-6/04-gate.md) | pending | |

## Handover notes (last 3)

Older notes: docs/history/phase-0.md, docs/history/phase-1.md, docs/history/phase-2.md, docs/history/phase-3.md, docs/history/phase-4.md, docs/history/phase-5.md

### phase-6/02-alerts — done (afabb3c)
- What exists: internal/alert (`Sender`, `Load`, e-mail with TLS, signed webhook, heartbeat, texts in both languages), internal/store/alert.go (what each channel was told), `peergate serve --alerts`, `peergate alert test`, docs/alerts.md.
- Next step will use: nothing new.
- Run: `go test ./internal/alert ; scripts/serve-test.sh`
- Decision: D-039.
- Open/problem: never tried with a real mail provider (pilot); the texts of problems are in Go and in the console, a test compares the codes.

### phase-6/01b-relay-traffic — done (afabb3c)
- What exists: internal/relay (`Watcher`, `Fetch`), internal/store/relay.go (traffic per day, also over restarts of the relay), `/api/v1/relay`, section on the overview, problem `relay_down`; the deployment publishes the metrics on 127.0.0.1:19090.
- Next step will use: nothing new.
- Run: `go test ./internal/relay ; scripts/install-test.sh`
- Decision: D-038.
- Open/problem: existing deployments get the port only after `peergate init` and `docker compose up -d` run again.

### phase-6/01-health-checks — done (b375399)
- What exists: internal/health (`Checker`, `Finding`, `Problem`, severities), internal/store/health.go (`SaveFindings`, `Problems`), `/api/v1/health`, src/pages/Health.tsx, `peergate serve --problem-delay`.
- Next step will use: table `problems` (since, open, gone, closed) as the base for alerts.
- Run: `go test ./internal/health ./internal/store ; scripts/serve-test.sh`
- Decision: D-037; the relay is a step of its own (01b), because it changes the deployment.

## Tried and rejected
- (nothing yet)
