# 04 — Load test

**Goal:** Known limits before 1000 devices depend on it.

**To do**
- Simulate many peers against the lab server with the public API and official clients; as many real clients as the machine carries, the rest as rows that only the console and the API see.
- Measure CPU, memory, database and answer times of NetBird and peergate for 100, 300 and 1000 devices; reconnect of all at once after a restart of the server.
- The console with 1000 devices and 200 sites: size of answers, time to show, 90 days of history in the database.
- Compare with the guess in docs/PROJECT.md section 6 and correct it.

**Done when:** a table with the numbers is in docs/deploy/sizing.md, and what was too slow is fixed or written down.

**Out of scope:** throughput behind a mobile carrier (pilot), tuning NetBird itself.
