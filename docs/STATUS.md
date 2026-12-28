# Status

Each session does the first "pending" or "partial" step in the table below.
Rules: CLAUDE.md -> "Session routine". When a phase ends, its gate step puts
the next phase's table here.

**Next step:** phase-3/01-plan-schema
**Report counter:** 0/4 completed steps (interim report at 4; phase report at phase end)
**Last report:** docs/reports/2026-12-28-phase-2-phase-end.md
**Completed phases:** 0, 1, 2

## Phases

| Phase | Name | Steps | Status |
| --- | --- | --- | --- |
| 0 | Foundation | 4 | done |
| 1 | Deploy kit | 4 | done |
| 2 | Backup and failover | 6 | done |
| 3 | Network plan | 6 | active |
| 4 | API and read-only console | 7 | pending |
| 5 | Enrollment and gateways | 4 | pending |
| 6 | Monitoring and actions | 4 | pending |
| 7 | Release | 5 | pending |
| 8 | Pilot (real infrastructure) | 6 | pending |

## Phase 3 — Network plan

| Step | Status | Commit |
| --- | --- | --- |
| [01-plan-schema](steps/phase-3/01-plan-schema.md) | pending | |
| [02-ip-validator](steps/phase-3/02-ip-validator.md) | pending | |
| [03-terraform-export](steps/phase-3/03-terraform-export.md) | pending | |
| [04-plan-diff](steps/phase-3/04-plan-diff.md) | pending | |
| [05-plan-apply](steps/phase-3/05-plan-apply.md) | pending | |
| [06-gate](steps/phase-3/06-gate.md) | pending | |

## Handover notes (last 3)

Older notes: docs/history/phase-0.md, docs/history/phase-1.md, docs/history/phase-2.md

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

## Tried and rejected
- (nothing yet)
