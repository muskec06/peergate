# Phase 7 — Release (finished 2026-12-28)

| Step | Status | Commit |
| --- | --- | --- |
| [01-hardening](../steps/phase-7/01-hardening.md) | done | e878aa4 |
| [02a-guide](../steps/phase-7/02a-guide.md) | done | 86d6bd3 |
| [02b-emergencies](../steps/phase-7/02b-emergencies.md) | done | 52105e5 |
| [03a-packages](../steps/phase-7/03a-packages.md) | done | e27a658 |
| [03b-upgrades](../steps/phase-7/03b-upgrades.md) | done | 1607d5d |
| [04-load-test](../steps/phase-7/04-load-test.md) | done | f4beb75 |
| [05-gate](../steps/phase-7/05-gate.md) | done | 1a9382d |

## Handover notes

### phase-7/05-gate — done (1a9382d)
- What exists: docs/steps/phase-8/ (six steps; each names what the owner approves, provides, and the way back), the phase-end report.
- All tests passed on this machine.
- Next step will use: docs/pilot.md and docs/guide.md. **8/01 touches a real server: begin only with the owner's approval in that session.**
- Decision: stay on NetBird 0.86.0; 0.86.1 only changes the build of a client package.
- Open/problem: the repository is public although the licence is proprietary. Solved after the gate with the owner's go-ahead: `remove` of the gateway script works on Debian and Alpine, also without the server (18 s); it is now part of scripts/enroll-test.sh.

### phase-7/04-load-test — done (f4beb75)
- What exists: scripts/load-test.sh (deploy/load-test/, internal/api/load_test.go with tag `load`, web/e2e/load-time.mjs), docs/deploy/sizing.md; `write_tofu` moved to scripts/lib.sh.
- Measured on one processor: 1000 devices (500 real clients) back 5 s after a restart with 2.6 s of processor time and 290 MB; peergate reads all in 1.3 s, answers in 6 ms, 118 MB after 90 days. Nothing had to be made faster.
- With the policy "Default" 100 clients among 1000 devices cost 29 s and 80 MB for each client.
- Run: `scripts/load-test.sh 300` (it stops the clients if less than 2 GB of memory is left; the first version filled this machine up)
- Decision: D-047.
- Open/problem: 500 of the 1000 were rows without a connection; TLS, Traefik and relay traffic were not part of it (pilot).

### phase-7/03b-upgrades — done (1607d5d)
- What exists: `peergate upgrade` (internal/cli/upgrade.go, `deploy.PlanUpgrade`, `deploy.Upgrade`, `deploy.OlderVersion`), docs/deploy/upgrade.md, scripts/upgrade-test.sh (CI job `upgrade`), deploy/upgrade-test/machines.yml (servers with Docker inside).
- Measured 0.85.2 -> 0.86.0: API after 3 s, both clients (old and new version) after 6 s; back with the old peergate and the backup: API after 18 s, clients after 22 s.
- Next step will use: machines.yml if the load test needs a server of its own.
- Run: `scripts/upgrade-test.sh` (removes nothing, prints the command for it)
- Decision: D-046.
- Fixed on the way: serve-test failed at times on CI, because the browser asked while the test restarts peergate (web/e2e/watch-site.mjs).
- Open/problem: NetBird 0.86.1 appeared on 2026-12-28, not taken yet (05-gate decides). Tested only on an empty server: going back with `--replace` on the same one is covered by install-test without a version change.

### phase-7/02b-emergencies — done (52105e5)
- What exists: docs/guide.md followed on five bare Debian containers (server with Docker inside, computer, gateway, notebook, device): parts 2 to 6 work, the device answers 2 s after the notebook joined, also without the policy "Default"; the server came back by its timer 82 s after a reboot. docs/emergencies.md, docs/tr/, docs/pilot.md; `ownDB` (internal/cli/db.go).
- Next step will use: `scripts/release.sh` archives, as unpacked in this trial.
- Run: `go test ./internal/cli -run Docs`
- Decision: D-045.
- Open/problem: not tried: Let's Encrypt and Cloudflare (a certificate of our own instead), the dashboard (no IPv6 in this kernel; its steps went over the API), downloads from GitHub, alerts by e-mail. All belong to the pilot.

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
