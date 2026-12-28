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
