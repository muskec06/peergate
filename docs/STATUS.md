# Status

Each session does the first "pending" or "partial" step in the table below.
Rules: CLAUDE.md -> "Session routine". When a phase ends, its gate step puts
the next phase's table here.

**Next step:** phase-5/04-gate
**Report counter:** 3/4 completed steps (interim report at 4; phase report at phase end)
**Last report:** docs/reports/2026-12-28-phase-4-phase-end.md
**Completed phases:** 0, 1, 2, 3, 4

## Phases

| Phase | Name | Steps | Status |
| --- | --- | --- | --- |
| 0 | Foundation | 4 | done |
| 1 | Deploy kit | 4 | done |
| 2 | Backup and failover | 6 | done |
| 3 | Network plan | 6 | done |
| 4 | API and read-only console | 7 | done |
| 5 | Enrollment and gateways | 4 | active |
| 6 | Monitoring and actions | 4 | pending |
| 7 | Release | 5 | pending |
| 8 | Pilot (real infrastructure) | 6 | pending |

## Phase 5 — Enrollment and gateways

| Step | Status | Commit |
| --- | --- | --- |
| [01-setup-keys](steps/phase-5/01-setup-keys.md) | done | d87cb7e |
| [02-gateway-script](steps/phase-5/02-gateway-script.md) | done | c7c328e |
| [03-enrollment-test](steps/phase-5/03-enrollment-test.md) | done | c7c328e |
| [04-gate](steps/phase-5/04-gate.md) | pending | |

## Handover notes (last 3)

Older notes: docs/history/phase-0.md, docs/history/phase-1.md, docs/history/phase-2.md, docs/history/phase-3.md, docs/history/phase-4.md

### phase-5/03-enrollment-test — done (c7c328e)
- What exists: scripts/enroll-test.sh, deploy/enroll-test (bare Debian 12 and Alpine 3.22), profile `enroll` in deploy/lab, docs/deploy/enroll.md.
- Next step will use: nothing new.
- Run: `scripts/enroll-test.sh` (after plan-test.sh and serve-test.sh)
- Decision: none.
- Open/problem: the lab has no kernel WireGuard; NetBird documents no steps for iPhone; a replaced gateway has to be deleted by hand.

### phase-5/02-gateway-script — done (c7c328e)
- What exists: internal/enroll/gateway.sh.tmpl (check, install, status, remove), `enroll.GatewayScript`, `peergate gateway script <dir> <site>`, `deploy.NetBirdVersion`.
- Next step will use: the script reads the key from stdin; `NETBIRD_TARBALL` replaces the download.
- Run: `scripts/enroll-test.sh`
- Decision: D-036.
- Open/problem: `remove` has never run, neither here nor in CI; test it before the pilot. The checksums in gateway.go belong to NetBird 0.86.0 and change with versions.env.

### phase-5/01-setup-keys — done (d87cb7e)
- What exists: internal/enroll/keys.go (`NewKey`, `Keys`, `Revoke`), `peergate key gateway|role|list|revoke`.
- Next step will use: `peergate key gateway <site>` writes only the key to stdout.
- Run: `go test ./internal/enroll`
- Decision: D-035.
- Open/problem: used and revoked keys are refused in the lab; an expired one is not tested, because NetBird makes no key for less than a day.

## Tried and rejected
- (nothing yet)
