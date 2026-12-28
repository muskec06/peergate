# 03 — Standby sync and second relay

**Goal:** The standby always holds a recent verified backup, and relayed connections survive the loss of the primary.

**To do**
- Copy: the standby pulls new backups from the primary over SSH with a key that can do nothing else (or push; compare both, choose, record). Test between two containers, never between real hosts.
- The standby checks each copy and keeps its own retention, so that a broken or emptied primary cannot remove good backups. A stale copy is visible: age of the newest backup as a check in `peergate check`.
- Second relay: check the official scaling page for the current way. Known so far: setting `server.relays` in config.yaml turns the built-in relay off, so both servers would run a separate relay container, each under its own DNS name (which also needs a certificate and a record), with a shared secret.
- Render it with `peergate init` for both roles; STUN on both servers as well. Decide whether it is on by default.
- Test: two relay-only clients keep or regain their connection after the primary's relay stops. Extend scripts/install-test.sh or add a second script; both servers run on one machine under different ports or networks.
- The user must know about the additional DNS names; write them into docs/deploy/install.md.

**Done when:** the sync and the relay test pass in CI.

**Out of scope:** activating the standby (04), more than two relays, NetBird's commercial HA.
