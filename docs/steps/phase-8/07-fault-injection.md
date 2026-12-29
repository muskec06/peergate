# 07 — Interrupt a failover and a restore at every moment

**Goal:** whatever interrupts them, the same command again is enough, and until then nothing runs that should not.

Added while the servers of the owner are not ready; asked for by the owner. Nothing real is touched.

**To do**
- A test that kills `failover` and `restore --replace` before and during every docker command, with real Docker
  and PostgreSQL, and then does what a person would do; also a lost SSH connection. In CI.
- The commands that start, stop or replace a deployment, at the same time.
- Correct what this finds; say in the documents what to do after an interruption.

**Done when:** the test passes in Actions at all moments, and fails with the code before.

**Out of scope:** backup and pull (their tests cover interruptions), faults of the disk, new versions of NetBird.
