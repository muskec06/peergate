# Status

Each session does the first "pending" or "partial" step in the table below.
Rules: CLAUDE.md -> "Session routine". When a phase ends, its gate step puts
the next phase's table here.

**Next step:** phase-7/02a-guide
**Report counter:** 1/4 completed steps (interim report at 4; phase report at phase end)
**Last report:** docs/reports/2026-12-28-phase-6-phase-end.md
**Completed phases:** 0, 1, 2, 3, 4, 5, 6

## Phases

| Phase | Name | Steps | Status |
| --- | --- | --- | --- |
| 0 | Foundation | 4 | done |
| 1 | Deploy kit | 4 | done |
| 2 | Backup and failover | 6 | done |
| 3 | Network plan | 6 | done |
| 4 | API and read-only console | 7 | done |
| 5 | Enrollment and gateways | 4 | done |
| 6 | Monitoring and actions | 5 | done |
| 7 | Release | 6 | active |
| 8 | Pilot (real infrastructure) | 6 | pending |

## Phase 7 — Release

| Step | Status | Commit |
| --- | --- | --- |
| [01-hardening](steps/phase-7/01-hardening.md) | done | e878aa4 |
| [02a-guide](steps/phase-7/02a-guide.md) | pending | |
| [02b-emergencies](steps/phase-7/02b-emergencies.md) | pending | |
| [03-packaging](steps/phase-7/03-packaging.md) | pending | |
| [04-load-test](steps/phase-7/04-load-test.md) | pending | |
| [05-gate](steps/phase-7/05-gate.md) | pending | |

## Handover notes (last 3)

Older notes: docs/history/phase-0.md, docs/history/phase-1.md, docs/history/phase-2.md, docs/history/phase-3.md, docs/history/phase-4.md, docs/history/phase-5.md, docs/history/phase-6.md

### phase-7/01-hardening — done (e878aa4)
- What exists: deploy/systemd (units, `options.example`), docs/deploy/systemd.md, docs/security.md, internal/deploy/images.txt (digests), `deploy.Rebuild` (restore renders anew), limits in `backup.Pull`, `govulncheck` and `npm audit` in CI, actions pinned to commits.
- Next step will use: scripts/install-test.sh runs the units in a container with systemd (machine `machine` in deploy/install-test/clients.yml).
- Run: `scripts/install-test.sh`
- Decision: D-042, D-043.
- Open/problem: `remove` of the gateway script has still never run: it deletes things, the user has to agree first; taken over into 05-gate. No limit of connections on port 443 (docs/security.md, Known limits).

### phase-6/04-gate — done (b7e3eef)
- What exists: fixes from an independent review: own limit for the password of actions, no limit by address behind the tunnel, e-mail goes on without refused mailboxes, a worse problem is told at once, the heartbeat stops if alerts are dead, no markup from device names in webhooks, a cap on sessions and logins. docs/steps/phase-7/*.
- Next step will use: `govulncheck` and `npm audit` found nothing on 2026-12-28 (run by hand); actions in ci.yml are pinned to major versions only.
- Run: `go test -race ./internal/alert ./internal/api`
- Decision: D-041.
- Open/problem: `remove` of the gateway script has still never run: it deletes things, and the user has to agree first. Taken over into phase-7/01-hardening.

### phase-6/03-console-actions — done (83ac10e)
- What exists: internal/api/actions.go (`Actions`, `acting`, confirm, keys, gateway script, backup), `enroll.Targets`, `backup.Options.KeepAll`, web/src/action.tsx (`ActionDialog`, `useCan`), page "Add a device", buttons on the pages of sites and backups; `peergate serve --netbird-action-token --plan --backup-recipient`.
- Next step will use: `scripts/serve-test.sh` (makes and revokes a key in a browser), `scripts/install-test.sh` (backup from the console).
- Run: `go test ./internal/api ; scripts/serve-test.sh`
- Decision: D-040.
- Open/problem: NetBird 0.86.0 needs the role admin for keys (network_admin gets 403), so the file with the action token controls the whole network. The download of the script is not in the audit log, because it changes nothing and has no secret.

## Tried and rejected
- (nothing yet)
