# 02 — Lab

**Goal:** A reproducible container lab that every later test uses: one NetBird server and two clients that can ping each other over the overlay.

**To do**
- Check the current official self-hosted docs for the image names, required config and the supported way to create the first admin and a setup key without a browser. Record the NetBird version used.
- `deploy/lab/docker-compose.yml`: NetBird server (combined image if that is the current default) with PostgreSQL (D-003), no public DNS or real TLS needed; two client containers joining with a setup key. Clients may run userspace WireGuard (CI runners may lack the kernel module).
- `scripts/lab.sh up|down|status|logs`: quiet, logs to /tmp/lab.log, waits until both peers are connected, fails with a clear message otherwise.
- Go test behind build tag `lab` that asserts both peers are connected and one pings the other's overlay IP.
- CI: a `lab` job that runs `scripts/lab.sh up` and the `lab` tests; keep it under ~10 minutes.

**Note:** Docker may be unavailable in the cloud session container (`scripts/setup.sh` reports it). Then develop the compose file and script carefully, push, and iterate on the GitHub Actions `lab` job; read its logs with `gh run view --log-failed` (tail only).

**Done when:** lab test passes locally and in Actions; fast tests unaffected.

**Out of scope:** peergate features, real domains, relay behind NAT simulation (later), the web console.

**If blocked:** if the server cannot be bootstrapped headlessly, write what was tried in "Tried and rejected", pick the closest workable approach (for example an API token seeded through the database or an embedded IdP setting) and record it as a decision.
