# 04a — Rehearsal of the failover drill

**Goal:** everything of the drill that can be tried without real servers has been tried, and its times are known.

Nothing real is touched: both servers of step 02a and the site of step 03a, in the played internet.

**To do**
- Before: a fresh backup on the standby, the page "Backups" green, the console prepared on the standby.
- The primary loses its power; a person takes over from the own computer with the documented commands and changes the DNS record. Times of the API and of each device; how long a notebook misses the site.
- A name server that keeps the old address longer than it should.
- The old primary comes back and stays passive; a change made on the standby survives the way back on purpose.
- Correct what does not work; run the test in CI.

**Done when:** the test passes here and in Actions, and the times are in docs/deploy/failover.md.

**Out of scope:** real infrastructure (04b), phones in a mobile network, automatic failover (D-006).
