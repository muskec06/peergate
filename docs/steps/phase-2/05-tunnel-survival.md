# 05 — Tunnel survival during an outage

**Goal:** Measured answers to: what still works while management is down, and for how long?

**To do**
- In the lab, with direct and with relay-only clients: stop management (and separately the whole server) and record over time whether existing tunnels carry traffic, whether an idle (lazy) peer can be woken, and whether a restarted client gets back in.
- Run as long as is useful in the session, at least 30 minutes for the direct case, in the background; CI gets only a short version if it is stable.
- Seen in the phase-1 gate: after a server restart, clients exchange traffic over the relay before their connection to management is back. Measure how long each takes; `connected` in the API is about management only (matters for Phase 6).
- Compare with what the official docs say; note client and server version.
- Put the results into docs/PROJECT.md section 3 (it lists this as unknown) and into docs/deploy/failover.md: how urgent is a failover, and what must users not do meanwhile (for example restart devices).

**Done when:** a table with the measurements is in docs, with the way to repeat them.

**Out of scope:** changing NetBird's behavior, throughput measurements (Phase 8).
