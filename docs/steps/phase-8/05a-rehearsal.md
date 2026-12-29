# 05a — Rehearsal of the measurements behind a mobile carrier

**Goal:** the way to measure is tried, and what a relay costs a server is known before a contract is signed.

Nothing real is touched: the servers and the site of step 03a, with a played carrier between site and internet.

**To do**
- Carriers with a delay, a speed for each way and losses; a good and a weak one.
- For each: delay and throughput both ways, directly and over the relay of each server (`--force-relay`).
- What the relay costs: processor of the relay and of Traefik, memory, traffic of the server for each GB of data.
- Traffic of a site that nobody uses, and whether the console knows the traffic of the relay.
- The way to measure real carriers, for people, in docs/deploy/sizing.md; run the test in CI.

**Done when:** the test passes here and in Actions, and the numbers are in docs/deploy/sizing.md.

**Out of scope:** real carriers (05b), changing the relay.
