# 03 — NetBird API client

**Goal:** One Go package that is the only way peergate talks to NetBird.

**To do**
- `internal/netbird`: typed client for the REST API subset needed later: peers, groups, setup keys, policies, routes/networks, audit events, accounts/settings. Check field names against the current API docs; do not guess.
- Context, timeouts, retry on transient errors, pagination where the API has it.
- Every state-changing method takes an audit hook (interface) so later phases can log it; reads do not.
- Unit tests with an HTTP test server and small recorded fixtures; `lab`-tagged tests against the real lab for list peers, create/delete group, create setup key.

**Done when:** unit and lab tests pass; no other package imports net/http to reach NetBird.

**Out of scope:** CLI commands, sync into SQLite, Terraform.
