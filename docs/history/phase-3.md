# Phase 3

## Handover notes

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
