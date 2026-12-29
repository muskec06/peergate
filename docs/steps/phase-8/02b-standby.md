# 02b — Standby server, backup and alerts

**Goal:** The loss of the primary would cost an hour at most, not the network.

**The owner approves in this session:** changes on the second server, an SSH key by which
the standby fetches backups, and messages to the addresses for alerts.
**The owner provides:** the second server with its Cloudflare token, a mail account or a
webhook, two operators for the console.

**To do** (all of it was tried in 02a without real servers: scripts/standby-test.sh)
- Install the standby (docs/deploy/install.md, "With a standby"), fetching of backups (docs/deploy/backup.md), all timers on both servers.
- Both relays seen by a client (`netbird status`).
- Console and alerts on a machine that is chosen here (docs/console.md); alerts through a real mail provider, also in the spam folder. Switch the relay of the standby off and see the alert come (2 to 3 minutes) and go.
- Decide with the owner: is the optional action token used? It controls the whole network, because NetBird 0.86.0 lets only admins make keys.
- `check backups` on the standby; a trial restore on the owner's computer.

**Done when:** the readiness page of the console is green, and the alert of a relay that was switched off has arrived.

**The way back:** `peergate stop` on the standby and disable its timers; the primary goes on alone. Remove the SSH key of the standby on the primary.

**Out of scope:** a failover (step 04).
