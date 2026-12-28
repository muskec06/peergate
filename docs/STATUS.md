# Status

Each session does the first "pending" or "partial" step in the table below.
Rules: CLAUDE.md -> "Session routine". When a phase ends, its gate step puts
the next phase's table here.

**Next step:** phase-2/05-tunnel-survival
**Report counter:** 0/4 completed steps (interim report at 4; phase report at phase end)
**Last report:** docs/reports/2026-12-28-phase-2-interim.md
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
| [02-restore](steps/phase-2/02-restore.md) | done | ed18715 |
| [03-standby-relay](steps/phase-2/03-standby-relay.md) | done | 0711806 |
| [04-failover](steps/phase-2/04-failover.md) | done | 6494560 |
| [05-tunnel-survival](steps/phase-2/05-tunnel-survival.md) | pending | |
| [06-gate](steps/phase-2/06-gate.md) | pending | |

## Handover notes (last 3)

Older notes: docs/history/phase-0.md, docs/history/phase-1.md, docs/history/phase-2.md

### phase-2/04-failover — done (6494560)
- What exists: internal/failover (`Open`, `Start`, `Stop`, `Plan`, `Failover`, probe of the other server), `backup.ReplaceData` (loads beside the live databases, then renames), internal/deploy/activation.go (`LoadActivation`, `SaveActivation`, renders traefik/routes.yaml for the state), internal/compose; commands `failover`, `start`, `stop`; `backup --if-active`; docs/deploy/failover.md; drill in scripts/failover-test.sh.
- Next step will use: scripts/failover-test.sh as a base for two servers and two clients; to stop management only, stop the container `netbird-server`; for a silent loss use `docker pause`, because a killed container still closes its connections.
- Run: `scripts/failover-test.sh` (about 100 seconds)
- Decision: D-025, D-026, D-027.
- Open/problem: failover.md says that connected devices stay connected; step 05 has to measure it. Without `--relays` the check of the other server only sees the domain. The user should confirm D-026 (DNS is changed by hand).

### phase-2/03-standby-relay — done (0711806)
- What exists: internal/backup/sync.go (`Pull`, `Serve`, `Look`), `peergate backup pull|serve`, `peergate check backups`; `init --relays a,b`, `Info.Relays`/`OwnRelay()`, `relay` service in the templates; `check host` checks the relay name; scripts/failover-test.sh (primary and standby on one machine) and CI job `failover`; `make_ca`/`make_certificate` in scripts/lib.sh.
- Next step will use: scripts/failover-test.sh (`localize`, `write_hosts ADDRESS` moves the domain, `active=standby` for wait_for); the standby keeps its own deployment files, so only the databases and the volume come from the backup.
- Run: `scripts/failover-test.sh` (about 45 seconds; log in /tmp/failover-test.log)
- Decision: D-023, D-024. Checked: NetBird 0.86.0 docs on external relays; with `relays.secret` empty the server uses `NB_AUTH_SECRET`, so config.yaml still holds no secret.
- Open/problem: relayed clients reconnected 1 to 10 seconds after their relay was gone. Behind Traefik the relay has no QUIC, only WebSocket.

### phase-2/02-restore — done (ed18715)
- What exists: internal/backup/restore.go (`Restore`, `Verify`, `RestoreOptions`), internal/cli/restore.go, `deploy.RequiredFiles`, `deploy.WriteFile`, `deploy.Images`; restore procedure in docs/deploy/backup.md; install-test.sh destroys the server, restores it and sees both clients return with the same IDs and addresses.
- Next step will use: `Verify` needs the private key, which the standby does not have; there only name, age and size of a copy can be checked. Step 04 can use the parts of `Restore` that load data into an existing directory.
- Run: `scripts/install-test.sh` (about 80 seconds)
- Decision: D-022.
- Open/problem: the private key is off the servers (D-020), so a failover needs a human who brings it; step 04 has to plan for that. install-test.sh publishes its ports on the Docker bridge address only (deploy/install-test/ports.yml).

## Tried and rejected
- (nothing yet)
