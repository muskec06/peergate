# Status

Each session does the first "pending" or "partial" step in the table below.
Rules: CLAUDE.md -> "Session routine". When a phase ends, its gate step puts
the next phase's table here.

**Next step:** phase-6/04-gate
**Report counter:** 4/4 completed steps (interim report at 4; phase report at phase end)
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
| [03-console-actions](steps/phase-6/03-console-actions.md) | done | 83ac10e |
| [04-gate](steps/phase-6/04-gate.md) | pending | |

## Handover notes (last 3)

Older notes: docs/history/phase-0.md, docs/history/phase-1.md, docs/history/phase-2.md, docs/history/phase-3.md, docs/history/phase-4.md, docs/history/phase-5.md

### phase-6/03-console-actions — done (83ac10e)
- What exists: internal/api/actions.go (`Actions`, `acting`, confirm, keys, gateway script, backup), `enroll.Targets`, `backup.Options.KeepAll`, web/src/action.tsx (`ActionDialog`, `useCan`), page "Add a device", buttons on the pages of sites and backups; `peergate serve --netbird-action-token --plan --backup-recipient`.
- Next step will use: `scripts/serve-test.sh` (makes and revokes a key in a browser), `scripts/install-test.sh` (backup from the console).
- Run: `go test ./internal/api ; scripts/serve-test.sh`
- Decision: D-040.
- Open/problem: NetBird 0.86.0 needs the role admin for keys (network_admin gets 403), so the file with the action token controls the whole network. The download of the script is not in the audit log, because it changes nothing and has no secret.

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

## Tried and rejected
- (nothing yet)
