# Status

Each session does the first "pending" or "partial" step in the table below.
Rules: CLAUDE.md -> "Session routine". When a phase ends, its gate step puts
the next phase's table here.

**Next step:** phase-8/01b-primary (waits for the owner's server; needs approval in that session)
**Report counter:** 2/4 completed steps (interim report at 4; phase report at phase end)
**Last report:** docs/reports/2026-12-29-phase-8-interim.md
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
| 8 | Pilot (real infrastructure) | 12 | active |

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

## Handover notes (last 3)

Older notes: docs/history/phase-0.md, docs/history/phase-1.md, docs/history/phase-2.md, docs/history/phase-3.md, docs/history/phase-4.md, docs/history/phase-5.md, docs/history/phase-6.md, docs/history/phase-7.md

### phase-8/06a-rehearsal — done (3d01fbe)
- What exists: scripts/rollout-test.sh (CI job `rollout`), deploy/server-test/crowd.sh (many clients in one container), docs/deploy/rollout.md (list per group, when to stop, way back, handover, calendar). 8/06 is split: 06a this, 06b real.
- Found and corrected: **after a failover the new server could stop itself** within seconds: the timer saw its own answer at the domain and took it for the other server (`checkOther` looks again whether NetBird runs here). `restore --replace` failed on a server with timers, because `peergate-start` started NetBird before the data was there (`deploy.Rebuild` writes "not active" first, the old directory moves before the containers go). A site could not be taken out of the plan: groups now change after the policies (`create_before_destroy`), and `plan apply` deletes peergate's keys for them (D-051).
- Measured: 125 devices need 6 to 8 % of a processor and 0.5 to 0.8 GB; a restore with 124 devices connected takes 21 s until all are back.
- Next step will use: docs/pilot.md. **01b to 06b touch real machines: begin only with the owner's approval in that session.**
- Run: `scripts/rollout-test.sh` (about 6 minutes, 4 GB of memory; removes nothing)
- Decision: D-051.
- Open/problem: a device deleted after a backup is known again after its restore (it did not connect by itself); the documents say to delete it once more. The disk of this session is full: check host needs 5 GB. The repository is still public.

### phase-8/05a-rehearsal — done (dabc5ba)
- What exists: scripts/carrier-test.sh (CI job `carrier`), deploy/server-test/carrier.py (plays a mobile carrier: delay, speed, losses; netem is not in every kernel), `lan.sh carrier on|off`. 8/05 is split: 05a this, 05b real carriers.
- Measured (docs/deploy/sizing.md, "Relay"): 2.6 GB on the server for each GB of data, 27 s of a processor, about 300 Mbit/s for one processor; with 1 % losses the relay is much slower than a direct connection; an open direct connection costs a site 1.5 to 2 GB a month.
- Documents: how to measure a real carrier with iperf3 and `--force-relay`; the console counts only the relay of its own server.
- Next step will use: docs/pilot.md. **01b to 05b touch real machines: begin only with the owner's approval in that session.**
- Run: `scripts/carrier-test.sh` (about 5 minutes; `long` for good numbers; removes nothing)
- Decision: none; QUIC for the relay was tried and rejected, see below.
- Open/problem: the numbers are from one machine and a played carrier. The disk of a session holds about eight runs of the tests with server-lib.sh. The repository is still public.

### phase-8/04a-rehearsal — done (c44de0a)
- What exists: scripts/drill-test.sh (CI job `drill`; `300s` for the times of real clients), a name server that keeps addresses too long and `dns.json` for changed records in internet.py; `pair`, `first_site`, `limits` and others moved from the tests of 02a and 03a to server-lib.sh. 8/04 is split: 04a this, 04b the real drill.
- Measured: the devices are back 5 to 7 minutes after the DNS change, because the NetBird client keeps the address of its server for 5 minutes; failover-test.sh could not see that (hosts file). Table in docs/deploy/failover.md; `peergate failover` says it, too.
- Corrected documents: after a failover the console and the alerts have to be started on the new server, and be prepared there before; a client that is started again after the DNS change is back at once.
- Next step will use: docs/pilot.md. **01b to 04b touch real machines: begin only with the owner's approval in that session.**
- Run: `scripts/drill-test.sh` (267 s; removes nothing; not at the same time as the other tests with server-lib.sh)
- Decision: D-050.
- Open/problem: not covered: phones in a mobile network, a real heartbeat service, connections that were quiet for 15 minutes. The repository is still public.

## Tried and rejected
- QUIC for the relay (8/05a): with its own certificate and 443/udp open it was not faster than WebSocket through Traefik behind a carrier with 1 % losses (1.5 to 1.9 against 0.9 to 5.5 Mbit/s), so the relay stays behind Traefik.
