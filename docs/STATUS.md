# Status

Each session does the first "pending" or "partial" step in the table below.
Rules: CLAUDE.md -> "Session routine". When a phase ends, its gate step puts
the next phase's table here.

**Next step:** phase-7/04-load-test
**Report counter:** 1/4 completed steps (interim report at 4; phase report at phase end)
**Last report:** docs/reports/2026-12-28-phase-7-interim.md
**Completed phases:** 0, 1, 2, 3, 4, 5, 6

## Phases

| Phase | Name | Steps | Status |
| --- | --- | --- | --- |
| 0 | Foundation | 4 | done |
| 1 | Deploy kit | 4 | done |
| 2 | Backup and failover | 6 | done |
| 3 | Network plan | 6 | done |
| 4 | API and read-only console | 7 | done |
| 5 | Enrollment and gateways | 4 | done |
| 6 | Monitoring and actions | 5 | done |
| 7 | Release | 7 | active |
| 8 | Pilot (real infrastructure) | 6 | pending |

## Phase 7 — Release

| Step | Status | Commit |
| --- | --- | --- |
| [01-hardening](steps/phase-7/01-hardening.md) | done | e878aa4 |
| [02a-guide](steps/phase-7/02a-guide.md) | done | 86d6bd3 |
| [02b-emergencies](steps/phase-7/02b-emergencies.md) | done | 52105e5 |
| [03a-packages](steps/phase-7/03a-packages.md) | done | e27a658 |
| [03b-upgrades](steps/phase-7/03b-upgrades.md) | done | 1607d5d |
| [04-load-test](steps/phase-7/04-load-test.md) | pending | |
| [05-gate](steps/phase-7/05-gate.md) | pending | |

## Handover notes (last 3)

Older notes: docs/history/phase-0.md, docs/history/phase-1.md, docs/history/phase-2.md, docs/history/phase-3.md, docs/history/phase-4.md, docs/history/phase-5.md, docs/history/phase-6.md, docs/history/phase-7.md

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

## Tried and rejected
- (nothing yet)
