# Status

Each session does the first "pending" or "partial" step in the table below.
Rules: CLAUDE.md -> "Session routine". When a phase ends, its gate step puts
the next phase's table here.

**Next step:** phase-8/01b-primary (waits for the owner's server; needs approval in that session)
**Report counter:** 3/4 completed steps (interim report at 4; phase report at phase end)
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
| 8 | Pilot (real infrastructure) | 10 | active |

## Phase 8 — Pilot (real infrastructure)

| Step | Status | Commit |
| --- | --- | --- |
| [01a-rehearsal](steps/phase-8/01a-rehearsal.md) | done | e21f28c |
| [01b-primary](steps/phase-8/01b-primary.md) | pending | |
| [02a-rehearsal](steps/phase-8/02a-rehearsal.md) | done | 5455dac |
| [02b-standby](steps/phase-8/02b-standby.md) | pending | |
| [03a-rehearsal](steps/phase-8/03a-rehearsal.md) | done | 3dc2fe7 |
| [03b-first-site](steps/phase-8/03b-first-site.md) | pending | |
| [04a-rehearsal](steps/phase-8/04a-rehearsal.md) | pending | |
| [04b-failover-drill](steps/phase-8/04b-failover-drill.md) | pending | |
| [05-mobile-relay](steps/phase-8/05-mobile-relay.md) | pending | |
| [06-rollout](steps/phase-8/06-rollout.md) | pending | |

## Handover notes (last 3)

Older notes: docs/history/phase-0.md, docs/history/phase-1.md, docs/history/phase-2.md, docs/history/phase-3.md, docs/history/phase-4.md, docs/history/phase-5.md, docs/history/phase-6.md, docs/history/phase-7.md

### phase-8/03a-rehearsal — done (3dc2fe7)
- What exists: scripts/site-test.sh (CI job `site`), deploy/server-test/lan.sh and new machines (site and home behind routers), GitHub played in internet.py; console, mail and SSH helpers moved from standby-test.sh to server-lib.sh. 8/03 is split: 03a this, 03b the real site.
- Repaired: a site whose line or power fails stayed "connected" in NetBird for 16 minutes (970 s measured, now 116 s; about 5 minutes if NetBird has nothing to send), so console and alerts were silent: `tcp_retries2` 8 for Traefik.
- Corrected documents: a LAN common at homes needs a `virtual` range, otherwise a notebook reaches the device at home; how long an outage takes to be seen.
- Next step will use: docs/pilot.md. **01b, 02b and 03b touch real machines: begin only with the owner's approval in that session.**
- Run: `scripts/site-test.sh` (185 s; removes nothing; not at the same time as server-test.sh and standby-test.sh)
- Decision: D-049.
- Open/problem: not covered: Windows, macOS, phones, kernel WireGuard. The repository is still public. Each run of the server tests leaves about 1.5 GB in stopped containers.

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

## Tried and rejected
- (nothing yet)
