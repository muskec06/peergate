# 04 — Plan diff against live state

**Goal:** `peergate plan diff` shows what applying the plan would change in the running NetBird, before anyone confirms anything.

**To do**
- Read the live state through `internal/netbird` (read-only), compare with the plan, print added, changed and removed objects with the fields that differ; `--json` for the console.
- Objects outside the plan are listed as "not in the plan", never as "to be removed".
- Warn about changes that can lock people out: removal of a rule that administrators use, a disabled gateway, an address change of a site.
- Exit codes: 0 no difference, 2 differences, 1 error; usable in CI and for a drift alert later.
- Lab test: apply the example, change something by hand in NetBird, see it in the diff.

**Done when:** the lab test passes, and the diff after an apply is empty.

**Out of scope:** applying; repairing drift by itself.
