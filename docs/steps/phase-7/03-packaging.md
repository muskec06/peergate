# 03 — Packages and upgrades

**Goal:** A version of peergate can be installed, and replaced by the next one.

**To do**
- A tag builds binaries for Linux amd64 and arm64 (and the CLI for Windows and macOS) with the console inside, the version in `peergate version`, checksums and the licences of everything included.
- Upgrade of peergate: replace the binary; the database is migrated, and an older binary refuses a newer database with a clear message (check that it does).
- Upgrade of NetBird: `versions.env`, `init` and `docker compose up -d` in the order backup, standby, primary; what to do if it fails. Tested from the version before to the current one in the lab, clients of the old version included.
- The way back from a failed upgrade is the restore; time it.

**Done when:** a test upgrades a deployment with data and connected clients and goes back, and a tag in a test makes all files.

**Out of scope:** package repositories, automatic updates, publishing a release (needs the owner's word).
