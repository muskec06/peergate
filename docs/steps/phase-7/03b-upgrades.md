# 03b — Upgrades

**Goal:** A version of peergate can be replaced by the next one, and so can NetBird.

**To do**
- Upgrade of peergate: replace the binary; the database is migrated, and an older binary refuses a newer database with a clear message (check that it does).
- Upgrade of NetBird: `versions.env`, `init` and `docker compose up -d` in the order backup, standby, primary; what to do if it fails. Tested from the version before to the current one in the lab, clients of the old version included.
- The way back from a failed upgrade is the restore; time it.

**Done when:** a test upgrades a deployment with data and connected clients and goes back.

**Out of scope:** package repositories, automatic updates, publishing a release (needs the owner's word).
