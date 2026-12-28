# 01b — Traffic of the relay

**Goal:** The console shows how much goes over the relay, because that costs bandwidth of the VPS.

**To do**
- Number of active connections and transferred bytes from the metrics of the relay (port 9090, `relay_peers_active`, `relay_transfer_sent_bytes_total`; checked with 0.86.0). With a standby the relay is a container of its own.
- The port is published on loopback only; `peergate check host` and the install test prove that it is closed from outside.
- Totals per day in the database, so that a month can be compared with the traffic quota of the VPS.
- NetBird does not say centrally which device is relayed; the console says so and names `peergate-gateway status`.

**Done when:** in the lab forced relay traffic is counted; the install test shows the port closed from outside.

**Out of scope:** traffic of single devices, charts.
