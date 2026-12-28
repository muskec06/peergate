# Permanent decisions

Read by every session. One line: `D-NNN | date | step | decision | reason`.
A changed decision is not deleted; append "-> replaced by D-MMM".

| No | Date | Step | Decision | Reason |
| --- | --- | --- | --- | --- |
| D-001 | 2026-12-28 | planning | Base is self-hosted NetBird, unmodified; peergate is an operations layer, not a VPN | Mature WireGuard mesh with UI and API; writing a control plane or crypto is risk without value |
| D-002 | 2026-12-28 | planning | Scope: up to ~1000 devices, several networks, one primary and one cold-standby VPS | User scope; active-active HA needs NetBird's commercial license |
| D-003 | 2026-12-28 | planning | NetBird store is PostgreSQL from day one | Recommended for production; consistent dumps while running; no later migration |
| D-004 | 2026-12-28 | planning | No NetBird AGPL server code in this repo; only REST API, official Terraform provider, unmodified images | Keeps peergate's proprietary license clean |
| D-005 | 2026-12-28 | planning | Single organization; no multi-tenancy | User choice; a self-hosted NetBird deployment is a single account |
| D-006 | 2026-12-28 | planning | Failover is manual (script run by a human after an alert), never automatic | Two management servers active at once would corrupt state |
| D-007 | 2026-12-28 | planning | Plan apply reuses the official NetBird Terraform provider; peergate generates and validates, does not reimplement reconciliation | Avoids competing with a free official tool |
| D-008 | 2026-12-28 | planning | Backend Go single binary with embedded web console; own state in SQLite | One file to deploy next to a compose file; same ecosystem as NetBird |
| D-009 | 2026-12-28 | planning | Console is React + TypeScript + Vite; Turkish and English via i18n from the first screen | User choice; same web stack as the user's other projects |
| D-010 | 2026-12-28 | planning | License: proprietary, all rights reserved, copyright Mustafa Keceli; repo public only so GitHub Actions can run, later private | User choice; an open license could not be withdrawn after publication |
| D-011 | 2026-12-28 | planning | Tests run against a container lab (NetBird server + client containers) locally and in GitHub Actions; real CGNAT relay speed and real DNS failover are user field tests in the pilot | These two cannot be reproduced in CI |
| D-012 | 2026-12-28 | planning | Repository language is English; replies to the user are Turkish; runbrief is not used | User preference |
| D-013 | 2026-12-28 | phase-0/02 | Lab pins NetBird 0.86.0 (`scripts/lab.sh`), puts all NetBird stores (main, activity, IdP) in PostgreSQL and keeps client defaults, including lazy connections | Repeatable tests on the setup D-003 describes; an upgrade is a deliberate change |
| D-014 | 2026-12-28 | phase-0/03 | `internal/netbird` refuses state-changing calls without an Auditor or when the audit entry cannot be written; writes are retried only after HTTP 429 | No unlogged change; other failures may already have been applied |
| D-015 | 2026-12-28 | phase-1/01 | Geolocation and anonymous metrics are off in every deployment; country and city are not available in posture checks or peer data | The server exits at start if it cannot download GeoLite2, which could block a failover |
| D-016 | 2026-12-28 | phase-1/01 | Traefik gets its routes from a rendered file, not from Docker labels | No access to the Docker socket, which equals root on the host |
| D-017 | 2026-12-28 | phase-1/01 | Secrets live only in the deployment's `.env` (0600) and are never regenerated; on a standby, NetBird server and dashboard are in the Compose profile `active` | Lost keys make the database unusable; D-006 |
| D-018 | 2026-12-28 | phase-1/02 | Default certificate: Let's Encrypt through DNS-01 at Cloudflare (user's DNS provider); alternative: certificate files provided by the user | The standby needs a valid certificate while the domain points to the primary |
| D-019 | 2026-12-28 | phase-1/03 | `NB_SETUP_PAT_ENABLED` is off in the rendered deployment; it is set in the shell for the first start only and the next plain `docker compose up -d` turns it off | Token creation at setup must not stay on, and nothing has to be edited |
| D-020 | 2026-12-28 | phase-2/01 | Backups are encrypted with age (Go library filippo.io/age, the first dependency) to a public key; the private key is made by `peergate backup keygen` and stays off the servers | A stolen server or copy reveals no old backups; the file can be opened without peergate |
| D-021 | 2026-12-28 | phase-2/01 | The three databases are dumped one after the other with `pg_dump` while NetBird runs; the last run is recorded in `backup-state.json` in the deployment directory | No outage for a backup; SQLite is not needed yet |
| D-022 | 2026-12-28 | phase-2/02 | A restore refuses to run over an existing deployment unless `--replace <its domain>` is given; then the backup is loaded into a temporary container first, and the old files are moved aside | A mistyped command must not destroy a running server |
| D-023 | 2026-12-28 | phase-2/03 | The standby pulls backups over SSH with a key bound to `peergate backup serve`; it takes only files newer than its newest copy and has its own retention | A lost or hostile primary has no way to delete or rewrite the copies |
| D-024 | 2026-12-28 | phase-2/03 | With `init --relays a,b` both servers run the official relay image (with STUN) behind Traefik under a DNS name of their own; optional, because it needs two more names, but recommended with a standby | Relayed connections survive the loss of either server; the built-in relay cannot be used next to external ones |
| D-025 | 2026-12-28 | phase-2/04 | Docker never starts NetBird (`restart: "no"`); `peergate start` does, by hand or by a timer, and first asks the other server at its relay name, which does not move at a failover. A server that finds the other one active steps back by itself; becoming active always needs a human | A returning primary must stay passive. Tested: with `on-failure` Docker starts the container again after a reboot |
| D-026 | 2026-12-28 | phase-2/04 | peergate shows the DNS change at a failover but does not make it (decided by Claude while the user was away; the user can change it) | The step takes a human a minute; a wrong automatic change would cut off all devices |
| D-027 | 2026-12-28 | phase-2/04 | On a server that is not active, Traefik closes connections for the domain instead of answering with errors | Seen in the drill: devices kept the open connection to the old server, got 502 forever and never looked up the new address |
| D-028 | 2026-12-28 | phase-3/02 | Sites with the same LAN get a virtual range from a pool; the gateway translates one to one in a second network namespace, behind NetBird's filter | Tested: NETMAP in front of NetBird is dropped by it, and marking the packets would bypass the access rules |
