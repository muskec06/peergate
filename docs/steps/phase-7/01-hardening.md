# 01 — Security review and hardening

**Goal:** Nothing known to be weak goes to a real server.

**To do**
- `govulncheck` for the Go code and `npm audit` for the console, both in CI; a finding that cannot be fixed is written down with its reason.
- An independent review of what no gate has reviewed as a whole: `peergate init` and its files, backup and restore as root, the gateway script, the published ports.
- Try `remove` of the gateway script on a bare test machine. It deletes what `install` made there and has never run; ask the user for a go-ahead first.
- systemd units for `peergate serve`, backup and pull as files in the repository, with the narrowest sandbox that still works (Docker access makes the backup equal to root; say so).
- Actions in CI pinned to commits; the images of a deployment pinned by digest, as in versions.env.
- What a stolen token, database, backup or notebook means, and what to do then: docs/security.md, at most one page for each.

**Done when:** CI runs both scanners, the units work in a container with systemd, the review has no open finding of high severity.

**Out of scope:** an outside penetration test, real servers.
