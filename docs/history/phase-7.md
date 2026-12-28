# Phase 7

## Handover notes

### phase-7/03a-packages — done (e27a658)
- What exists: scripts/release.sh (archives for 5 platforms in dist/<version>, LICENSES.txt, SHA256SUMS; two runs on one commit give the same sums), run by CI in job `web`.
- Next step will use: `scripts/release.sh v1.2.3` for the old and new binary of an upgrade test; the refusal of a newer database is in `store.migrate` and tested.
- Run: `scripts/release.sh v0.0.0-try` (needs the built console; refuses to overwrite)
- Open/problem: a new npm package of the console must be added to the licences in the script, it fails otherwise. A workflow for a tag needs the owner's word.

### phase-7/02a-guide — done (86d6bd3)
- What exists: docs/guide.md, `peergate setup` (internal/cli/setup.go, `netbird.SetUp`), docs test (internal/cli/docs_test.go: dead links, unknown options), README without plans.
- Next step will use: docs/guide.md as it stands, on a bare Debian container (image `peergate-lab-debian` has systemd).
- Run: `go test ./internal/cli -run Docs`
- Decision: D-044.
- Open/problem: menu names were read from the dashboard 2.104.0 image, check them again at an update. The binary must be built with `CGO_ENABLED=0`, otherwise it does not run on Alpine (done in 03a).

### phase-7/01-hardening — done (e878aa4)
- What exists: deploy/systemd (units, `options.example`), docs/deploy/systemd.md, docs/security.md, internal/deploy/images.txt (digests), `deploy.Rebuild` (restore renders anew), limits in `backup.Pull`, `govulncheck` and `npm audit` in CI, actions pinned to commits.
- Next step will use: scripts/install-test.sh runs the units in a container with systemd (machine `machine` in deploy/install-test/clients.yml).
- Run: `scripts/install-test.sh`
- Decision: D-042, D-043.
- Open/problem: `remove` of the gateway script has still never run: it deletes things, the user has to agree first; taken over into 05-gate. No limit of connections on port 443 (docs/security.md, Known limits).
