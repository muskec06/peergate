# 03 — Terraform export

**Goal:** `peergate plan export` turns the plan into a Terraform configuration for the official NetBird provider (D-007).

**To do**
- Check the provider's current version and its resources for groups, policies, networks, resources and routers; pin the version. Write Terraform JSON (`.tf.json`) or HCL, choose and record.
- Deterministic output: the same plan gives the same bytes; stable resource addresses, so that renaming a site is not a delete and create by accident.
- No token in the files; the provider reads it from the environment.
- Test against the lab: export, `terraform apply` (or OpenTofu, check both licenses for our use), change, apply, destroy. The writes of Terraform do not go through `internal/netbird`; decide how they reach peergate's audit log (CLAUDE.md demands it) and record the decision.
- Where the state file lives and that it is backed up.

**Done when:** the example plan is applied to the lab in CI and a second apply changes nothing.

**Out of scope:** running Terraform from peergate without the user, the console.
