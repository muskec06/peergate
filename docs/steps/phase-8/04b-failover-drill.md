# 04b — Failover drill with DNS

**Goal:** The time of a real failover is known, and two people can do it.

**The owner approves in this session:** that the primary is switched off, the change of the
DNS record, and the time at which it happens.
**The owner provides:** an evening on which the network may be away for an hour, both
operators, the private backup key, somebody at the site.

**To do** (all of it was tried in 04a without real servers: scripts/drill-test.sh)
- Before: the readiness page is green, a fresh backup, the console is prepared on the standby, a heartbeat is set up (docs/alerts.md), everybody knows. Give up at once if something of this is missing.
- The second operator does it from docs/emergencies.md alone; this session watches and takes the times: noticed, decided, API, DNS, each device back.
- Measure what the lab could not: resolvers that keep the old address longer, a phone in a mobile network, connections that were quiet for more than 15 minutes.
- Decide about lazy connections with these numbers and docs/deploy/sizing.md.
- The old primary comes back: does it stay passive? Then change over on purpose, back to it.

**Done when:** a table of the times is in docs/deploy/failover.md, all devices are back, and both servers have the roles they had before.

**The way back:** docs/deploy/failover.md, "Changing over on purpose, or going back". If the standby does not start, switch the primary on again and set the DNS record back.

**Out of scope:** automatic failover (D-006).
