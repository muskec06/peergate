# 01 — Backup

**Goal:** `peergate backup` writes one encrypted file from which a server can be rebuilt completely.

**To do**
- `peergate backup --dir <deployment> --out <dir>`: consistent dumps of the three databases (netbird, netbird_activity, netbird_idp) with `pg_dump` inside the running PostgreSQL container, the NetBird data volume (check what it still holds: with all stores in PostgreSQL and geolocation off it was empty in phase-1/01), and the deployment directory with `.env`. Re-check NetBird's official backup and PostgreSQL store pages.
- The server keeps running. State in the result whether the three dumps can differ by a moment and why that is acceptable, or avoid it.
- A manifest inside: format version, time in UTC, role, domain, image versions, size and SHA-256 of each part.
- Encryption with a public key, so that the server cannot read its own old backups; the private key stays off the servers. Choose the format (age is the candidate; one dependency) and record it.
- Retention: keep daily, weekly and monthly copies; deletes only files it recognizes as its own backups, and never the newest one.
- Written atomically with mode 0600; a failed run leaves no partial file and exits non-zero. A systemd timer example in docs/deploy/backup.md.
- State of the last run in peergate's own state (SQLite is introduced here if it is needed; otherwise a small file), for the console and alerts later.
- Unit tests, and a lab or install-test check that makes a real backup.

**Done when:** a backup of a running deployment is made and its manifest verified in CI.

**Out of scope:** restore (02), copying to the standby (03), alerts (Phase 6), object storage.
