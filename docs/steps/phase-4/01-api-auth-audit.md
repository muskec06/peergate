# 01 — HTTP API skeleton, local auth, audit log

**Goal:** `peergate serve` runs an API that only known users reach, and every change is in one audit log.

**To do**
- `internal/store`: SQLite in one file, schema versions with migrations at start. Choose a driver without cgo so that peergate stays one static binary; check license and maintenance, record both.
- Users of the console are peergate's own (local auth): name, password hash (argon2id or bcrypt), role `viewer` or `operator`. `peergate user add|passwd|list|disable` on the server; the password is read from the terminal, never an argument.
- Sessions: random token in a cookie (HttpOnly, Secure, SameSite=Strict), only its hash in the database, expiry, logout, limit for failed logins. Changing calls also need a check against cross-site requests.
- API under `/api/v1`, JSON, one error format with a code that the console translates. `GET /healthz` without login.
- Move the audit log (`internal/audit`, JSON lines) into SQLite, with the same `netbird.Auditor`; keep the file for `plan apply` on other machines. Logins and user changes are audited, too.
- Listen on loopback by default. Decide how the console is published behind Traefik (own name, reachable only inside NetBird?) and record it.

**Done when:** tests cover login, expiry, roles, limits and the audit log; `peergate serve` runs in the lab.

**Out of scope:** the web pages (03), NetBird data (02), single sign-on.
