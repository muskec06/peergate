# 01 — peergate init

**Goal:** `peergate init` renders a complete, reviewable deployment directory for a primary or standby server.

**To do**
- `peergate init --role primary|standby --domain <name> --out <dir>` renders docker-compose.yml, NetBird config.yaml, PostgreSQL init file, reverse proxy config and dashboard env from templates embedded in the binary. Start from deploy/lab, which already runs NetBird on PostgreSQL.
- Services: combined NetBird server, dashboard, PostgreSQL, reverse proxy (Traefik, as in NetBird's quickstart). All images pinned to a version; same NetBird version as the lab, defined in one place.
- All three NetBird stores (main, activity, IdP) in PostgreSQL, with a real password; PostgreSQL has no published port.
- Reverse proxy routes, from the official external reverse proxy page (re-check): `/relay*` and `/ws-proxy/*` WebSocket; `/signalexchange.SignalExchange/*` and `/management.ManagementService/*` gRPC over h2c; `/api/*` and `/oauth2/*` HTTP; everything else to the dashboard. UDP 3478 is published directly, not through the proxy.
- Secrets (relay secret, store encryption key, database password) are generated once into one file with mode 0600. A second run keeps them and never overwrites a changed file without `--force`; `--force` never replaces secrets.
- The standby gets the same secrets from the primary's file (`--secrets <file>`) and is rendered so that management does not start by itself (D-006).
- Decide whether GeoLite2 stays on: the server exits at start if it cannot download it. Record the decision.
- Tests: golden files for both roles, secret handling, input validation; rendered YAML passes `docker compose config` when Docker is available.

**Done when:** both roles render; tests pass; no secret appears on stdout or in a file other than the secrets file.

**Out of scope:** certificates and TLS settings (02), starting the stack (03), copying to a server, the second relay (Phase 2).
