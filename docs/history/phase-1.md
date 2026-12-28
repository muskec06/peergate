# Phase 1 — Deploy kit (finished 2026-12-28)

| Step | Status | Commit |
| --- | --- | --- |
| [01-init](../steps/phase-1/01-init.md) | done | 02a5b4c |
| [02-tls-hardening](../steps/phase-1/02-tls-hardening.md) | done | fab95a8 |
| [03-install-test](../steps/phase-1/03-install-test.md) | done | 69cf73a |
| [04-gate](../steps/phase-1/04-gate.md) | done | e973c40 |

## Handover notes

### phase-1/04-gate — done (e973c40)
- What exists: step files in docs/steps/phase-2, phase report in docs/reports, Phase 1 table and notes in docs/history/phase-1.md.
- Next step will use: `deploy.Load(dir)`, `deploy.SecretsName`, the service `postgres` and volume `netbird_data` of the rendered Compose file (project `peergate`), the `commands` map in internal/cli/cli.go; scripts/install-test.sh as the place for an end-to-end check.
- Run: `scripts/install-test.sh`
- Decision: none.
- Open/problem: Actions failed at random because some GitHub runners run their own `outbound-proxy` on 127.0.0.2:443; solved in phase-2/02. The gate run found a race in install-test.sh (after a restart, peers reach each other before management lists them as connected); the script now waits for both. Code that calls Docker Compose must take the project name as an option, because the tests run under other project names than `peergate`.

### phase-1/04-gate — done (e973c40)
- What exists: step files in docs/steps/phase-2, phase report in docs/reports, Phase 1 table and notes in docs/history/phase-1.md.
- Next step will use: `deploy.Load(dir)`, `deploy.SecretsName`, the service `postgres` and volume `netbird_data` of the rendered Compose file (project `peergate`), the `commands` map in internal/cli/cli.go; scripts/install-test.sh as the place for an end-to-end check.
- Run: `scripts/install-test.sh`
- Decision: none.
- Open/problem: Actions failed at random because some GitHub runners run their own `outbound-proxy` on 127.0.0.2:443; solved in phase-2/02. The gate run found a race in install-test.sh (after a restart, peers reach each other before management lists them as connected); the script now waits for both. Code that calls Docker Compose must take the project name as an option, because the tests run under other project names than `peergate`.

### phase-1/03-install-test — done (69cf73a)
- What exists: scripts/install-test.sh (primary over TLS, two clients through the published ports, one relay-only, restart with kept volumes, standby), scripts/lib.sh shared with lab.sh, deploy/install-test/clients.yml, internal/lab/install_test.go (tag `install`), CI job `install`, docs/deploy/install.md.
- Next step will use: `scripts/install-test.sh` as one of the gate checks.
- Run: `scripts/install-test.sh` (about 1 minute; log in /tmp/install-test.log)
- Decision: D-019. Checked version: NetBird 0.86.0 (`NB_FORCE_RELAY` in the client).
- Open/problem: until the first admin exists, anyone who reaches a new server can create it; install.md closes the firewall until then. A peergate command for that step is a candidate for Phase 2 or the pilot. The dashboard check is skipped in the cloud session (no IPv6) and runs in Actions.

### phase-1/02-tls-hardening — done (fab95a8)
- What exists: `init --tls acme|files --acme-email`, rendered peergate.json (role, domain, TLS mode) with `deploy.Load(dir)`; internal/hostcheck (`Run(ctx, Host(), dir)`), internal/cli/check.go; docs/deploy/hardening.md; CI runs `check host`.
- Next step will use: `init --tls files` with the certificate in certs/fullchain.pem and certs/privkey.pem, then `check host --dir <dir>`.
- Run: `go run ./cmd/peergate check host`
- Decision: D-018. Checked: Traefik 3.7.23 ACME options, lego Cloudflare provider (`CF_DNS_API_TOKEN`).
- Open/problem: ACME was started against an unreachable CA only; a real certificate is first requested in the pilot. In the cloud session `check host` exits 1, because its kernel has no IPv6.

### phase-1/01-init — done (02a5b4c)
- What exists: internal/deploy (deploy.go `Init(Options)`, secrets.go, templates/, versions.env as the only place for image versions, golden files in testdata), internal/cli/init.go; `commands` map in internal/cli/cli.go for real subcommands.
- Next step will use: `deploy.Options`, templates/traefik.yaml and docker-compose.yml (routers have `tls: {}`, so Traefik serves its self-signed default certificate for now); extra keys such as a DNS token may be added to `.env`, unknown keys are kept.
- Run: `go run ./cmd/peergate init --role primary --domain netbird.test --out /tmp/p`; golden files: `go test ./internal/deploy -update`
- Decision: D-015, D-016, D-017. Database password reaches all three stores through `PGPASSWORD`.
- Open/problem: started by hand in the session: API, OIDC, gRPC, relay WebSocket and dashboard answer through Traefik; clients through TLS are tested in step 03. After a failover, a returning old primary would start its server again: solve in Phase 2.
