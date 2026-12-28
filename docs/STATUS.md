# Status

Each session does the first "pending" or "partial" step in the table below.
Rules: CLAUDE.md -> "Session routine". When a phase ends, its gate step puts
the next phase's table here.

**Next step:** phase-2/02-restore
**Report counter:** 1/4 completed steps (interim report at 4; phase report at phase end)
**Last report:** docs/reports/2026-12-28-phase-1-phase-end.md
**Completed phases:** 0, 1

## Phases

| Phase | Name | Steps | Status |
| --- | --- | --- | --- |
| 0 | Foundation | 4 | done |
| 1 | Deploy kit | 4 | done |
| 2 | Backup and failover | 6 | active |
| 3 | Network plan | 5 | pending |
| 4 | API and read-only console | 7 | pending |
| 5 | Enrollment and gateways | 4 | pending |
| 6 | Monitoring and actions | 4 | pending |
| 7 | Release | 5 | pending |
| 8 | Pilot (real infrastructure) | 6 | pending |

## Phase 2 — Backup and failover

| Step | Status | Commit |
| --- | --- | --- |
| [01-backup](steps/phase-2/01-backup.md) | done | 2ec0e39 |
| [02-restore](steps/phase-2/02-restore.md) | pending | |
| [03-standby-relay](steps/phase-2/03-standby-relay.md) | pending | |
| [04-failover](steps/phase-2/04-failover.md) | pending | |
| [05-tunnel-survival](steps/phase-2/05-tunnel-survival.md) | pending | |
| [06-gate](steps/phase-2/06-gate.md) | pending | |

## Handover notes (last 3)

Older notes: docs/history/phase-0.md, docs/history/phase-1.md

### phase-2/01-backup — done (2ec0e39)
- What exists: internal/backup (`Run(ctx, Options)`, `Read(path, key, visit)`, `NewKey`, `LoadKey`, `LoadState`, retention), internal/cli/backup.go (`backup`, `backup keygen`, shared `parseFlags`), `deploy.Files(dir)`; docs/deploy/backup.md; install-test.sh backs up the running server and checks the file.
- Next step will use: `backup.Read` (its data is proven intact only after it returns without an error, so restore into a temporary place first), parts `databases/<name>.dump` (pg_dump custom format), `netbird_data.tar`, `deployment/<file>`; `Manifest.Images`.
- Run: `go run ./cmd/peergate backup --help`; `scripts/install-test.sh`
- Decision: D-020, D-021. Checked: NetBird's backup page (stops the server, because it assumes SQLite) and age 1.4.0.
- Open/problem: the NetBird data volume is empty with all stores in PostgreSQL; it is backed up anyway. Let's Encrypt certificates are not in the backup.

### phase-1/04-gate — done (e973c40)
- What exists: step files in docs/steps/phase-2, phase report in docs/reports, Phase 1 table and notes in docs/history/phase-1.md.
- Next step will use: `deploy.Load(dir)`, `deploy.SecretsName`, the service `postgres` and volume `netbird_data` of the rendered Compose file (project `peergate`), the `commands` map in internal/cli/cli.go; scripts/install-test.sh as the place for an end-to-end check.
- Run: `scripts/install-test.sh`
- Decision: none.
- Open/problem: Actions run 52280201014 failed because something on the runner listened on 443/tcp in two jobs; the runs before and after it passed with the same image. Cause unknown; CI now prints the listening programs on failure, so look there first if it returns. The gate run found a race in install-test.sh (after a restart, peers reach each other before management lists them as connected); the script now waits for both. Code that calls Docker Compose must take the project name as an option, because the tests run under other project names than `peergate`.

## Tried and rejected
- (nothing yet)
