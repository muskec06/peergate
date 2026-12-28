# Phase 7

## Handover notes

### phase-7/01-hardening — done (e878aa4)
- What exists: deploy/systemd (units, `options.example`), docs/deploy/systemd.md, docs/security.md, internal/deploy/images.txt (digests), `deploy.Rebuild` (restore renders anew), limits in `backup.Pull`, `govulncheck` and `npm audit` in CI, actions pinned to commits.
- Next step will use: scripts/install-test.sh runs the units in a container with systemd (machine `machine` in deploy/install-test/clients.yml).
- Run: `scripts/install-test.sh`
- Decision: D-042, D-043.
- Open/problem: `remove` of the gateway script has still never run: it deletes things, the user has to agree first; taken over into 05-gate. No limit of connections on port 443 (docs/security.md, Known limits).
