# Phase 2 — Backup and failover (finished 2026-12-28)

| Step | Status | Commit |
| --- | --- | --- |
| [01-backup](../steps/phase-2/01-backup.md) | done | 2ec0e39 |
| [02-restore](../steps/phase-2/02-restore.md) | done | ed18715 |
| [03-standby-relay](../steps/phase-2/03-standby-relay.md) | done | 0711806 |
| [04-failover](../steps/phase-2/04-failover.md) | done | 6494560 |
| [05-tunnel-survival](../steps/phase-2/05-tunnel-survival.md) | done | 1406468 |
| [06-gate](../steps/phase-2/06-gate.md) | done | 70af8c4 |

## Handover notes

### phase-2/06-gate — done (70af8c4)
- What exists: step files in docs/steps/phase-3 (6 steps, "plan apply" was added), phase report, Phase 2 table and notes in docs/history/phase-2.md.
- Next step will use: `commands` in internal/cli/cli.go (`plan` is still a placeholder there), `deploy.EdgeSubnet`, the client in internal/netbird.
- Run: `scripts/install-test.sh`, `scripts/failover-test.sh`
- Decision: none.
- Open/problem: install-test.sh and outage-test.sh cannot run at the same time (port 3478).

### phase-2/05-tunnel-survival — done (1406468)
- What exists: scripts/outage-test.sh (`stop`, `silent`, `always`), deploy/outage-test/clients.yml, scripts/two-servers.sh (shared with failover-test.sh); table in docs/PROJECT.md section 3, "Is it urgent?" in docs/deploy/failover.md.
- Next step will use: nothing new; Phase 5 needs `restart: unless-stopped` for gateways in containers (the official image ends when the server answers with an error at the start).
- Run: `scripts/outage-test.sh stop 35` (not in CI)
- Decision: none. Checked: client and server 0.86.0, official page how-to/lazy-connection.
- Open/problem: quiet connections close after 15 minutes and cannot reopen while the server is away; with lazy connections off they stay. Whether to turn them off is for Phase 8, with the load test of Phase 7.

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

### phase-2/01-backup — done (2ec0e39)
- What exists: internal/backup (`Run(ctx, Options)`, `Read(path, key, visit)`, `NewKey`, `LoadKey`, `LoadState`, retention), internal/cli/backup.go (`backup`, `backup keygen`, shared `parseFlags`), `deploy.Files(dir)`; docs/deploy/backup.md; install-test.sh backs up the running server and checks the file.
- Next step will use: `backup.Read` (its data is proven intact only after it returns without an error, so restore into a temporary place first), parts `databases/<name>.dump` (pg_dump custom format), `netbird_data.tar`, `deployment/<file>`; `Manifest.Images`.
- Run: `go run ./cmd/peergate backup --help`; `scripts/install-test.sh`
- Decision: D-020, D-021. Checked: NetBird's backup page (stops the server, because it assumes SQLite) and age 1.4.0.
- Open/problem: the NetBird data volume is empty with all stores in PostgreSQL; it is backed up anyway. Let's Encrypt certificates are not in the backup.
