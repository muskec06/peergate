# Status

Each session does the first "pending" or "partial" step in the table below.
Rules: CLAUDE.md -> "Session routine". When a phase ends, its gate step puts
the next phase's table here.

**Next step:** phase-1/03-install-test
**Report counter:** 2/4 completed steps (interim report at 4; phase report at phase end)
**Last report:** docs/reports/2026-12-28-phase-0-phase-end.md
**Completed phases:** 0

## Phases

| Phase | Name | Steps | Status |
| --- | --- | --- | --- |
| 0 | Foundation | 4 | done |
| 1 | Deploy kit | 4 | active |
| 2 | Backup and failover | 6 | pending |
| 3 | Network plan | 5 | pending |
| 4 | API and read-only console | 7 | pending |
| 5 | Enrollment and gateways | 4 | pending |
| 6 | Monitoring and actions | 4 | pending |
| 7 | Release | 5 | pending |
| 8 | Pilot (real infrastructure) | 6 | pending |

## Phase 1 — Deploy kit

| Step | Status | Commit |
| --- | --- | --- |
| [01-init](steps/phase-1/01-init.md) | done | 02a5b4c |
| [02-tls-hardening](steps/phase-1/02-tls-hardening.md) | done | fab95a8 |
| [03-install-test](steps/phase-1/03-install-test.md) | pending | |
| [04-gate](steps/phase-1/04-gate.md) | pending | |

## Handover notes (last 3)

Phase 0 notes: docs/history/phase-0.md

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

### phase-0/04-gate — done (6cc9744)
- What exists: step files in docs/steps/phase-1, phase report in docs/reports, Phase 0 table and notes in docs/history/phase-0.md.
- Next step will use: deploy/lab (compose, config.yaml, postgres-init.sql) as the model for the templates; `cli.Run` with the `init` entry in `planned`; NetBird version in scripts/lab.sh.
- Run: `scripts/lab.sh up && go test -tags lab ./...`
- Decision: none. Checked: ports, proxy routes and state files in the official quickstart, external reverse proxy and configuration files pages.
- Open/problem: `NETBIRD_STORE_ENGINE_POSTGRES_DSN`, `NB_AUTH_SECRET` and `NB_STORE_ENCRYPTION_KEY` can keep secrets out of config.yaml; how to do that for the activity and IdP store DSNs is not checked yet.

## Tried and rejected
- (nothing yet)
