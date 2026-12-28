# Status

Each session does the first "pending" or "partial" step in the table below.
Rules: CLAUDE.md -> "Session routine". When a phase ends, its gate step puts
the next phase's table here.

**Next step:** phase-0/02-lab
**Report counter:** 1/4 completed steps (interim report at 4; phase report at phase end)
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
| [02-lab](steps/phase-0/02-lab.md) | pending | |
| [03-netbird-client](steps/phase-0/03-netbird-client.md) | pending | |
| [04-gate](steps/phase-0/04-gate.md) | pending | |

## Handover notes (last 3)

### phase-0/01-skeleton — done (fcbc5b0)
- What exists: cmd/peergate (main), internal/cli (Run, planned commands), internal/version; scripts/setup.sh, scripts/progress.py; CI (build, vet, gofmt, test); LICENSE (proprietary), THIRD_PARTY.md, docs structure.
- Next step will use: `cli.Run(args, stdout, stderr) int`; add real subcommands by replacing entries in `planned`.
- Run: `bash scripts/setup.sh && go test ./...`
- Decision: D-001..D-012 recorded at planning.
- Open/problem: Docker is not usable in the cloud session container, so lab tests must be iterated through GitHub Actions.

## Tried and rejected
- (nothing yet)
