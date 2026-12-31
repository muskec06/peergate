# Phase 8

## Handover notes

### phase-8/06a-rehearsal — done (3d01fbe)
- What exists: scripts/rollout-test.sh (CI job `rollout`), deploy/server-test/crowd.sh (many clients in one container), docs/deploy/rollout.md (list per group, when to stop, way back, handover, calendar). 8/06 is split: 06a this, 06b real.
- Found and corrected: **after a failover the new server could stop itself** within seconds: the timer saw its own answer at the domain and took it for the other server (`checkOther` looks again whether NetBird runs here). `restore --replace` failed on a server with timers, because `peergate-start` started NetBird before the data was there (`deploy.Rebuild` writes "not active" first, the old directory moves before the containers go). A site could not be taken out of the plan: groups now change after the policies (`create_before_destroy`), and `plan apply` deletes peergate's keys for them (D-051).
- Measured: 125 devices need 6 to 8 % of a processor and 0.5 to 0.8 GB; a restore with 124 devices connected takes 21 s until all are back.
- Next step will use: docs/pilot.md. **01b to 06b touch real machines: begin only with the owner's approval in that session.**
- Run: `scripts/rollout-test.sh` (about 6 minutes, 4 GB of memory)
- Decision: D-051, D-052 (tests remove their containers when they pass).
- Open/problem: a device deleted after a backup is known again after its restore (it did not connect by itself); the documents say to delete it once more. The repository is still public.

### phase-8/05a-rehearsal — done (dabc5ba)
- What exists: scripts/carrier-test.sh (CI job `carrier`), deploy/server-test/carrier.py (plays a mobile carrier: delay, speed, losses; netem is not in every kernel), `lan.sh carrier on|off`. 8/05 is split: 05a this, 05b real carriers.
- Measured (docs/deploy/sizing.md, "Relay"): 2.6 GB on the server for each GB of data, 27 s of a processor, about 300 Mbit/s for one processor; with 1 % losses the relay is much slower than a direct connection; an open direct connection costs a site 1.5 to 2 GB a month.
- Documents: how to measure a real carrier with iperf3 and `--force-relay`; the console counts only the relay of its own server.
- Next step will use: docs/pilot.md. **01b to 05b touch real machines: begin only with the owner's approval in that session.**
- Run: `scripts/carrier-test.sh` (about 5 minutes; `long` for good numbers; removes nothing)
- Decision: none; QUIC for the relay was tried and rejected, see below.
- Open/problem: the numbers are from one machine and a played carrier. The repository is still public.

### phase-8/04a-rehearsal — done (c44de0a)
- What exists: scripts/drill-test.sh (CI job `drill`; `300s` for the times of real clients), a name server that keeps addresses too long and `dns.json` for changed records in internet.py; `pair`, `first_site`, `limits` and others moved from the tests of 02a and 03a to server-lib.sh. 8/04 is split: 04a this, 04b the real drill.
- Measured: the devices are back 5 to 7 minutes after the DNS change, because the NetBird client keeps the address of its server for 5 minutes; failover-test.sh could not see that (hosts file). Table in docs/deploy/failover.md; `peergate failover` says it, too.
- Corrected documents: after a failover the console and the alerts have to be started on the new server, and be prepared there before; a client that is started again after the DNS change is back at once.
- Next step will use: docs/pilot.md. **01b to 04b touch real machines: begin only with the owner's approval in that session.**
- Run: `scripts/drill-test.sh` (267 s; removes nothing; not at the same time as the other tests with server-lib.sh)
- Decision: D-050.
- Open/problem: not covered: phones in a mobile network, a real heartbeat service, connections that were quiet for 15 minutes. The repository is still public.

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
