# 01 — Setup keys per site and role

**Goal:** One command gives a key that puts a device into the right groups, and nothing more.

**To do**
- `peergate key gateway <site>` and `peergate key role <role>`: only for sites and roles that are in NetBird as `pg/...` (D-029); short life, limited number of uses, auto groups set, name that says who made it and for what.
- The key is shown once and never stored or logged; the audit log holds the ID, the groups and who asked.
- List and revoke keys made by peergate; keys made by hand are shown but not touched.
- The console token stays read-only (D-033); this command uses its own token.

**Done when:** in the lab a device with a gateway key is in `pg/gateway/<site>` and in no other group of the plan; a used-up, expired and revoked key is refused.

**Out of scope:** buttons in the console (Phase 6), enrolling real devices.
