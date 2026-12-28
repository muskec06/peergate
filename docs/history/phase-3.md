# Phase 3 — Network plan (finished 2026-12-28)

| Step | Status | Commit |
| --- | --- | --- |
| [01-plan-schema](../steps/phase-3/01-plan-schema.md) | done | e0fe076 |
| [02-ip-validator](../steps/phase-3/02-ip-validator.md) | done | 381d25e |
| [03-terraform-export](../steps/phase-3/03-terraform-export.md) | done | 14fabf5 |
| [04-plan-diff](../steps/phase-3/04-plan-diff.md) | done | 6bec95d |
| [05-plan-apply](../steps/phase-3/05-plan-apply.md) | done | 6bec95d |
| [06-gate](../steps/phase-3/06-gate.md) | done | 9424d4b |

## Handover notes

### phase-3/06-gate — done (9424d4b)
- What exists: step files in docs/steps/phase-4, phase report, Phase 3 table and notes in docs/history/phase-3.md.
- Next step will use: `audit.Sink` for an audit log in SQLite.
- Run: `scripts/plan-test.sh ; scripts/same-lan-test.sh`
- Decision: none.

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

### phase-3/02-ip-validator — done (381d25e)
- What exists: internal/plan/addresses.go (overlaps, the same LAN at two sites, suggestions from the pool), scripts/same-lan-test.sh (two sites with the same LAN in the lab).
- Next step will use: `LAN.Seen()` and `LAN.SeenAddr()`, the addresses that NetBird gets.
- Run: `scripts/same-lan-test.sh`
- Decision: D-028.
- Open/problem: the gateway has to translate in a second network namespace; the script in the test is the base for Phase 5.

### phase-3/01-plan-schema — done (e0fe076)
- What exists: internal/plan/plan.go (`Load` returns the plan and its problems with file and line; YAML, one file for the organization and one for each site), examples/plan.
- Next step will use: `Plan.Sites`, `LAN.CIDR`, `LAN.Virtual`, `Plan.VirtualPool`.
- Run: `go test ./internal/plan`
- Decision: none; go.yaml.in/yaml/v3 is new (THIRD_PARTY.md).
