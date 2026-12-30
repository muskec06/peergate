# Status

Each session does the first "pending" or "partial" step in the table below.
Rules: CLAUDE.md -> "Session routine". When a phase ends, its gate step puts
the next phase's table here.

**Next step:** phase-8/01b-primary (waits for the owner's server; needs approval in that session)
**Report counter:** 0/4 completed steps (interim report at 4; phase report at phase end)
**Last report:** docs/reports/2026-12-30-phase-8-interim.md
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
| 8 | Pilot (real infrastructure) | 14 | active |

## Phase 8 — Pilot (real infrastructure)

| Step | Status | Commit |
| --- | --- | --- |
| [01a-rehearsal](steps/phase-8/01a-rehearsal.md) | done | e21f28c |
| [01b-primary](steps/phase-8/01b-primary.md) | pending | |
| [02a-rehearsal](steps/phase-8/02a-rehearsal.md) | done | 5455dac |
| [02b-standby](steps/phase-8/02b-standby.md) | pending | |
| [03a-rehearsal](steps/phase-8/03a-rehearsal.md) | done | 3dc2fe7 |
| [03b-first-site](steps/phase-8/03b-first-site.md) | pending | |
| [04a-rehearsal](steps/phase-8/04a-rehearsal.md) | done | c44de0a |
| [04b-failover-drill](steps/phase-8/04b-failover-drill.md) | pending | |
| [05a-rehearsal](steps/phase-8/05a-rehearsal.md) | done | dabc5ba |
| [05b-mobile-relay](steps/phase-8/05b-mobile-relay.md) | pending | |
| [06a-rehearsal](steps/phase-8/06a-rehearsal.md) | done | 3d01fbe |
| [06b-rollout](steps/phase-8/06b-rollout.md) | pending | |
| [07-fault-injection](steps/phase-8/07-fault-injection.md) | done | c3a7c44 |
| [08-versions](steps/phase-8/08-versions.md) | done | aae6fb7 |

## Handover notes (last 3)

Older notes: docs/history/phase-0.md, docs/history/phase-1.md, docs/history/phase-2.md, docs/history/phase-3.md, docs/history/phase-4.md, docs/history/phase-5.md, docs/history/phase-6.md, docs/history/phase-7.md

### phase-8/08-versions — done (aae6fb7)
- What exists: NetBird 0.86.1 (server, relay, clients of the tests, checksums in internal/enroll/gateway.go), OpenTofu 1.13.14 (GHSA-9jm2-7fph-28cr). Dashboard 2.104.0, PostgreSQL 17.12 and provider 0.0.11 are the newest already. Checked on 2026-12-30.
- 0.86.1 only changes a client package by its release notes. The way from 0.86.0 was tried once by hand; upgrade-test.sh goes on beginning at 0.85.2.
- Traefik stays on 3.7.23: the three advisories of 3.8.0 are fixed in 3.7.20, and 3.8 has other defaults for DNS-01.
- Next step will use: docs/pilot.md. **01b to 06b touch real machines: begin only with the owner's approval in that session.** Without servers: a weekly check of versions and images, then more tests of the CLI and clients.
- Run: `scripts/upgrade-test.sh`. A lab from before has to go first: `scripts/lab.sh down`.
- Decision: D-054.
- Open/problem: 3.7 of Traefik gets security fixes only, without a date for their end. The repository is still public.

### phase-8/07-fault-injection — done (c3a7c44)
- What exists: scripts/fault-test.sh (CI job `fault`; a docker that kills peergate at command N), `deploy.Lock`/`TryLock` (flock on the deployment directory), `Activation.Unfinished`, `removeAbandoned` in restore.go.
- Found and corrected: `peergate stop` while the timer looked for the other server: NetBird started again after it. A killed restore could be started with an empty database (`start --activate`). A lost SSH connection ended a failover or restore halfway. Killed runs left decrypted files and a database with the whole network. A stop could be lost in a power cut.
- Measured: about 100 moments, always right after the same command again; a failover never broke anything there, also before.
- Next step will use: docs/pilot.md. **01b to 06b touch real machines: begin only with the owner's approval in that session.** 
- Run: `scripts/fault-test.sh` (about 6 minutes; `scripts/fault-test.sh 7 20` only these commands, 1 minute)
- Decision: D-053.
- Open/problem: an empty `.peergate-restore-*` stays for an hour after a killed run, on purpose. Not covered: a full or broken disk. That a decision survives a power cut (fsync of the directory) is not tested. The repository is still public.

### phase-8/06a-rehearsal — done (3d01fbe)
- What exists: scripts/rollout-test.sh (CI job `rollout`), deploy/server-test/crowd.sh (many clients in one container), docs/deploy/rollout.md (list per group, when to stop, way back, handover, calendar). 8/06 is split: 06a this, 06b real.
- Found and corrected: **after a failover the new server could stop itself** within seconds: the timer saw its own answer at the domain and took it for the other server (`checkOther` looks again whether NetBird runs here). `restore --replace` failed on a server with timers, because `peergate-start` started NetBird before the data was there (`deploy.Rebuild` writes "not active" first, the old directory moves before the containers go). A site could not be taken out of the plan: groups now change after the policies (`create_before_destroy`), and `plan apply` deletes peergate's keys for them (D-051).
- Measured: 125 devices need 6 to 8 % of a processor and 0.5 to 0.8 GB; a restore with 124 devices connected takes 21 s until all are back.
- Next step will use: docs/pilot.md. **01b to 06b touch real machines: begin only with the owner's approval in that session.**
- Run: `scripts/rollout-test.sh` (about 6 minutes, 4 GB of memory)
- Decision: D-051, D-052 (tests remove their containers when they pass).
- Open/problem: a device deleted after a backup is known again after its restore (it did not connect by itself); the documents say to delete it once more. The repository is still public.

## Tried and rejected
- QUIC for the relay (8/05a): with its own certificate and 443/udp open it was not faster than WebSocket through Traefik behind a carrier with 1 % losses (1.5 to 1.9 against 0.9 to 5.5 Mbit/s), so the relay stays behind Traefik.
