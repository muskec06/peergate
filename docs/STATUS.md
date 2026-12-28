# Status

Each session does the first "pending" or "partial" step in the table below.
Rules: CLAUDE.md -> "Session routine". When a phase ends, its gate step puts
the next phase's table here.

**Next step:** phase-0/04-gate
**Report counter:** 3/4 completed steps (interim report at 4; phase report at phase end)
**Last report:** none yet
**Completed phases:** none

## Phases

| Phase | Name | Steps | Status |
| --- | --- | --- | --- |
| 0 | Foundation | 4 | active |
| 1 | Deploy kit | 4 | pending |
| 2 | Backup and failover | 6 | pending |
| 3 | Network plan | 5 | pending |
| 4 | API and read-only console | 7 | pending |
| 5 | Enrollment and gateways | 4 | pending |
| 6 | Monitoring and actions | 4 | pending |
| 7 | Release | 5 | pending |
| 8 | Pilot (real infrastructure) | 6 | pending |

## Phase 0 — Foundation

| Step | Status | Commit |
| --- | --- | --- |
| [01-skeleton](steps/phase-0/01-skeleton.md) | done | fcbc5b0 |
| [02-lab](steps/phase-0/02-lab.md) | done | d46b775 |
| [03-netbird-client](steps/phase-0/03-netbird-client.md) | done | 949ef4f |
| [04-gate](steps/phase-0/04-gate.md) | pending | |

## Handover notes (last 3)

### phase-0/03-netbird-client — done (949ef4f)
- What exists: internal/netbird: client.go (`New`, `APIError`, `IsNotFound`, retry), audit.go (`Auditor`), types.go, api.go (peers, groups, setup keys, policies, routes, networks with resources and routers, audit events, account); fixtures in testdata; internal/lab/netbird_test.go.
- Next step will use: nothing new; the gate runs all checks. Later phases: `netbird.New(Config{BaseURL, Token, Auditor})`, `Auditor.Begin(ctx, Change) (done func(Result), err error)`.
- Run: `go test ./internal/netbird`; with the lab up: `go test -tags lab ./internal/lab`
- Decision: D-014. Checked version: OpenAPI document of NetBird 0.86.0; no endpoint used here is paginated.
- Open/problem: NetBird PUT replaces the whole object (a group update without peers empties the group), so build updates with the `Request()` methods. NetBird 0.86.0 ignores `enabled: false` when creating a network router; the client corrects it with a second call. Deleting a missing group answers 400, not 404.

### phase-0/02-lab — done (d46b775)
- What exists: deploy/lab (compose, config.yaml, postgres-init.sql), scripts/lab.sh (up, down, status, logs), internal/lab/lab_test.go (tag `lab`), CI job `lab`; scripts/setup.sh now starts dockerd, so the lab also runs in the cloud session.
- Next step will use: `LAB_API_URL` and `LAB_API_TOKEN` from data/lab/lab.env (written by `lab.sh up`); header `Authorization: Token <PAT>`.
- Run: `scripts/lab.sh up && go test -tags lab ./...`
- Decision: D-013. Checked version: NetBird 0.86.0; first admin and token via `POST /api/setup` with `NB_SETUP_PAT_ENABLED=true`.
- Open/problem: peers connect lazily, so a healthy peer without traffic shows "Idle", not connected (matters for Phase 6 health). The server exits at start if it cannot download GeoLite2; the lab disables it with `NB_DISABLE_GEOLOCATION` (matters for Phase 1).

### phase-0/01-skeleton — done (fcbc5b0)
- What exists: cmd/peergate (main), internal/cli (Run, planned commands), internal/version; scripts/setup.sh, scripts/progress.py; CI (build, vet, gofmt, test); LICENSE (proprietary), THIRD_PARTY.md, docs structure.
- Next step will use: `cli.Run(args, stdout, stderr) int`; add real subcommands by replacing entries in `planned`.
- Run: `bash scripts/setup.sh && go test ./...`
- Decision: D-001..D-012 recorded at planning.
- Open/problem: none (the Docker limitation noted here was solved in step 02).

## Tried and rejected
- (nothing yet)
