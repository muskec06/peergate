# Phase 6 — Monitoring and actions (finished 2026-12-28)

| Step | Status | Commit |
| --- | --- | --- |
| [01-health-checks](../steps/phase-6/01-health-checks.md) | done | b375399 |
| [01b-relay-traffic](../steps/phase-6/01b-relay-traffic.md) | done | afabb3c |
| [02-alerts](../steps/phase-6/02-alerts.md) | done | afabb3c |
| [03-console-actions](../steps/phase-6/03-console-actions.md) | done | 83ac10e |
| [04-gate](../steps/phase-6/04-gate.md) | done | b7e3eef |

## Handover notes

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
