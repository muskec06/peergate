# Phase 8

## Handover notes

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
