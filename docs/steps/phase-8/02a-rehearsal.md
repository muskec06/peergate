# 02a — Rehearsal of the standby

**Goal:** everything of the standby that can be tried without real servers has been tried.

Nothing real is touched: two machines in the played internet of step 01a, and a played mail provider.

**To do**
- Install the standby as the documents say, with its own token; copies of the backups both ways over SSH; all timers on both servers.
- A device sees both relays. A copy is tried on another computer. A failover is refused while the primary is up.
- The console through an SSH tunnel, its page "Backups" in a browser, alerts by mail with STARTTLS and login.
- The relay of the standby goes off and comes back; a power cut of both servers.
- Correct what does not work; run the test in CI.

**Done when:** the test passes here and in Actions.

**Out of scope:** real infrastructure (02b), a failover (scripts/failover-test.sh, step 04).
