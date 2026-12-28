# Phase 2

## Handover notes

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
