# Status

Each session does the first "pending" or "partial" step in the table below.
Rules: CLAUDE.md -> "Session routine". When a phase ends, its gate step puts
the next phase's table here.

**Next step:** phase-3/06-gate
**Report counter:** 1/4 completed steps (interim report at 4; phase report at phase end)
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
| [01-plan-schema](steps/phase-3/01-plan-schema.md) | done | e0fe076 |
| [02-ip-validator](steps/phase-3/02-ip-validator.md) | done | 381d25e |
| [03-terraform-export](steps/phase-3/03-terraform-export.md) | done | 14fabf5 |
| [04-plan-diff](steps/phase-3/04-plan-diff.md) | done | 6bec95d |
| [05-plan-apply](steps/phase-3/05-plan-apply.md) | done | 6bec95d |
| [06-gate](steps/phase-3/06-gate.md) | pending | |

## Handover notes (last 3)

Older notes: docs/history/phase-0.md, docs/history/phase-1.md, docs/history/phase-2.md

### phase-3/05-plan-apply — done (6bec95d)
- What exists: internal/plan/apply.go, `Client.Proxy` in internal/netbird, internal/audit (`Entry`, `Sink`, `Log`, `File`), `peergate plan check|export|diff|apply`, docs/plan.md, scripts/plan-test.sh.
- Next step will use: `audit.Sink`.
- Run: `scripts/plan-test.sh`
- Decision: D-030.
- Open/problem: the lab test does not cover the removal of a site or `tofu destroy`; removals are covered by unit tests of the diff only.

### phase-3/04-plan-diff — done (6bec95d)
- What exists: internal/plan/diff.go (plan against NetBird, change by change); 200 sites with 12000 devices are checked, exported and compared in 25 ms.
- Next step will use: `Diff.Code()`, which changes when the diff changes.
- Run: `go test ./internal/plan`
- Decision: none.

### phase-3/03-terraform-export — done (14fabf5)
- What exists: internal/plan/export.go (`Export` to Terraform JSON), testdata/example.tf.json.
- Next step will use: names with `plan.NamePrefix`; the same objects are compared by the diff.
- Run: `go test ./internal/plan`
- Decision: D-029. Checked: provider netbirdio/netbird 0.0.11 refuses `ports` together with `port_ranges`.

## Tried and rejected
- (nothing yet)
