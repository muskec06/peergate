# Status

Each session does the first "pending" or "partial" step in the table below.
Rules: CLAUDE.md -> "Session routine". When a phase ends, its gate step puts
the next phase's table here.

**Next step:** phase-8/01b-primary (waits for the owner's server; needs approval in that session)
**Report counter:** 2/4 completed steps (interim report at 4; phase report at phase end)
**Last report:** docs/reports/2026-12-28-phase-7-phase-end.md
**Completed phases:** 0, 1, 2, 3, 4, 5, 6, 7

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
| 7 | Release | 7 | done |
| 8 | Pilot (real infrastructure) | 9 | active |

## Phase 8 — Pilot (real infrastructure)

| Step | Status | Commit |
| --- | --- | --- |
| [01a-rehearsal](steps/phase-8/01a-rehearsal.md) | done | e21f28c |
| [01b-primary](steps/phase-8/01b-primary.md) | pending | |
| [02a-rehearsal](steps/phase-8/02a-rehearsal.md) | done | 5455dac |
| [02b-standby](steps/phase-8/02b-standby.md) | pending | |
| [03a-rehearsal](steps/phase-8/03a-rehearsal.md) | pending | |
| [03b-first-site](steps/phase-8/03b-first-site.md) | pending | |
| [04-failover-drill](steps/phase-8/04-failover-drill.md) | pending | |
| [05-mobile-relay](steps/phase-8/05-mobile-relay.md) | pending | |
| [06-rollout](steps/phase-8/06-rollout.md) | pending | |

## Handover notes (last 3)

Older notes: docs/history/phase-0.md, docs/history/phase-1.md, docs/history/phase-2.md, docs/history/phase-3.md, docs/history/phase-4.md, docs/history/phase-5.md, docs/history/phase-6.md, docs/history/phase-7.md

### phase-8/02a-rehearsal — done (5455dac)
- What exists: scripts/standby-test.sh (CI job `standby`), scripts/server-lib.sh (shared with server-test.sh), deploy/server-test/mail.py, web/e2e/standby.mjs. 8/02 is split: 02a this, 02b the real server.
- Repaired: `check host` could never see the certificate for the domain on the standby (now read from Traefik's store, `hostcheck.storedCert`); a dead relay on the standby was not noticed (new problem `standby_relay_down`, `readiness.relayAt`).
- Corrected documents: the SSH key for copies belongs in /etc/peergate (the service does not see /root), root login, copying `.env`, a Cloudflare token for each server.
- Next step will use: docs/pilot.md. **01b and 02b touch real servers: begin only with the owner's approval in that session.**
- Run: `scripts/standby-test.sh` (134 s; not at the same time as server-test.sh; removes nothing)
- Decision: D-048.
- Open/problem: not covered: a real mail provider (spam folder), provider firewalls, two real networks. The repository is still public.

### phase-8/01a-rehearsal — done (e21f28c)
- What exists: scripts/server-test.sh (CI job `server`), deploy/server-test/ (internet.py plays 1.1.1.1, Cloudflare and Let's Encrypt with Pebble behind it), web/e2e/dashboard.mjs. 8/01 is split: 01a this, 01b the real server.
- Passed: certificates 9 s after the right token, a wrong token is seen in the log, renewal, verified backup, two devices with the second relay missing, the return after a reboot, every dashboard click of the documents.
- Corrected: the tour at the first login ("Skip to Dashboard"), "Access Control, Policies", "Users, Service Users".
- Next step will use: docs/pilot.md and docs/guide.md. **01b touches a real server: begin only with the owner's approval in that session.**
- Run: `scripts/server-test.sh` (removes nothing, prints the command for it; the network peergate-server-test stays)
- Open/problem: not covered: the real rules of Cloudflare and Let's Encrypt, a provider's firewall, SSH, kernel WireGuard. The repository is still public.

### phase-7/05-gate — done (1a9382d)
- What exists: docs/steps/phase-8/ (six steps; each names what the owner approves, provides, and the way back), the phase-end report.
- All tests passed on this machine.
- Next step will use: docs/pilot.md and docs/guide.md. **8/01 touches a real server: begin only with the owner's approval in that session.**
- Decision: stay on NetBird 0.86.0; 0.86.1 only changes the build of a client package.
- Open/problem: the repository is public although the licence is proprietary. Solved after the gate with the owner's go-ahead: `remove` of the gateway script works on Debian and Alpine, also without the server (18 s); it is now part of scripts/enroll-test.sh.

## Tried and rejected
- (nothing yet)
