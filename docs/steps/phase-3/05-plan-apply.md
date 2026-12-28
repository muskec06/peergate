# 05 — Plan apply

**Goal:** `peergate plan apply` changes NetBird after a confirmed diff, and every change is in the audit log (CLAUDE.md, D-007).

**To do**
- Without confirmation the command only shows the diff and a code that stands for it. `--confirm <code>` applies; if the diff is another one by then, nothing happens.
- OpenTofu does the work, but talks to a proxy on the loopback address, not to NetBird. The proxy sends every call through `internal/netbird`, so that writes are audited. OpenTofu never gets the real token; writes outside groups, networks and policies are refused.
- Before applying, compare what OpenTofu is about to do with the diff that was shown; refuse if they differ (lost or foreign state file).
- `internal/audit`: append-only log file, one JSON line before and one after each call.
- docs/plan.md: where the state directory lives and that it must be kept.

**Done when:** the lab test applies through this command, and the audit log holds every change of the run.

**Out of scope:** the console, applying without a person, SQLite (Phase 4).
