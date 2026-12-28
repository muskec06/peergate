# 01 — Health checks

**Goal:** One list says what is wrong with the network right now.

**To do**
- `internal/health`: collects problems with a stable code, the object it is about, a severity and the time since when: everything from `readiness.Report.Problems`, NetBird not readable (`Source.Problem`), a site down or degraded, a device that is missing (`Device.Missing`), little free space on the disk of the backups.
- The relay: number of active connections and transferred bytes from the metrics of the NetBird server (port 9090, `relay_peers_active`, `relay_transfer_*`; checked with 0.86.0). The port must stay closed to the internet. NetBird does not say centrally which device is relayed; the console says so and names `peergate-gateway status`.
- A problem has a life of its own in the database: open since, closed at; a short interruption (under 2 minutes) is not a problem yet.
- `/api/v1/health` and a page "Health"; the overview shows the count.

**Done when:** in the lab a stopped gateway becomes a problem and closes again after it returns; a restart of peergate does not open it anew.

**Out of scope:** sending anything (02), charts.
