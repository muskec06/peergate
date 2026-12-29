# 05b — Throughput behind a mobile carrier

**Goal:** Known speed, delay and traffic volume, so that the servers have the right place and contract.

**The owner approves in this session:** test traffic over the servers and the mobile
contract, with a limit in GB that is agreed before.
**The owner provides:** a gateway or notebook with a SIM card of each carrier in use, and
the traffic quota of both servers.

**To do** (tried in 05a with a played carrier: scripts/carrier-test.sh; the way is in docs/deploy/sizing.md, "Measure a carrier")
- For each carrier: direct or relayed (`netbird status`), delay, throughput both ways, over each relay.
- Load of the relay meanwhile: processor, memory, bandwidth; compare with docs/deploy/sizing.md, "Relay".
- Traffic of a normal day of the first site, idle and in use; estimate for all sites from it.
- Decide: is the place of the servers right, is the quota enough, is the alert for the relay set right?

**Done when:** the numbers are in docs/deploy/sizing.md with a clear answer for the planned number of sites.

**The way back:** nothing is changed; stop the test and delete its files.

**Out of scope:** changing the provider; that would be a step of its own.
