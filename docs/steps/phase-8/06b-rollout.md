# 06b — Rollout in groups

**Goal:** All sites and people are in the network, and the owner runs it alone.

**The owner approves in this session:** each group before it begins, by name.
**The owner provides:** the order of the sites and people, and who answers questions.

**To do** (tried in 06a with played sites: scripts/rollout-test.sh; the way is in docs/deploy/rollout.md)
- Groups that grow, about 5, 20, 100, the rest; at least two working days between them, and a list per group of what must work.
- Stop if a problem is open that is not understood, if a server is above half of its processor or memory, or if alerts are ignored because there are too many.
- After each group: devices missing, share of relayed traffic, time of `plan apply`; compare with docs/deploy/sizing.md.
- Handover: the owner enrolls a site, removes a lost device, upgrades and restores with the documents alone.
- A calendar: a drill twice a year, trial restore each month, tokens and keys before they expire, NetBird versions.

**Done when:** the last group works, the handover is done, and the phase-end report says what remains.

**The way back:** each group on its own: revoke its keys, delete its peers, `remove` on its gateways. The groups before go on.

**Out of scope:** new features; they go into a list for afterwards.
