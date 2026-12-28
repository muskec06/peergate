# 02 — Inventory sync from NetBird

**Goal:** peergate knows the devices, groups and sites of the running NetBird and their recent past.

**To do**
- Read peers, groups, networks and policies through `internal/netbird` at an interval; the token comes from a file that only root can read, preferably of a service user with read-only rights (check which role is enough).
- NetBird stays the source of truth: the copy in SQLite can be thrown away. Kept for longer: when a device was connected or not (changes only, with retention).
- Bring devices and sites together through the `pg/` groups of the plan; the plan directory is optional.
- If NetBird does not answer, show the last known state with its age, never an empty fleet. `connected` is about management only: after a restore it is out of date (phase-2 notes).
- `GET /api/v1/peers|sites|status` with filter, sorting and pages.
- Test with 1000 generated peers: time and size of a sync.

**Done when:** a device that is stopped in the lab is shown as offline by the API after one interval.

**Out of scope:** connection type P2P or relayed, unless the API has it (check; otherwise decide in 05 where it comes from), alerts (Phase 6).
