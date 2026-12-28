# Status

Each session does the first "pending" or "partial" step in the table below.
Rules: CLAUDE.md -> "Session routine". When a phase ends, its gate step puts
the next phase's table here.

**Next step:** phase-7/03b-upgrades
**Report counter:** 0/4 completed steps (interim report at 4; phase report at phase end)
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
| [03b-upgrades](steps/phase-7/03b-upgrades.md) | pending | |
| [04-load-test](steps/phase-7/04-load-test.md) | pending | |
| [05-gate](steps/phase-7/05-gate.md) | pending | |

## Handover notes (last 3)

Older notes: docs/history/phase-0.md, docs/history/phase-1.md, docs/history/phase-2.md, docs/history/phase-3.md, docs/history/phase-4.md, docs/history/phase-5.md, docs/history/phase-6.md, docs/history/phase-7.md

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

## Tried and rejected
- (nothing yet)
