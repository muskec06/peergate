# 06 — Backup and standby status page

**Goal:** The console shows whether the next failover would work.

**To do**
- From `backup-state.json`, `peergate check backups` and `peergate check host` (as packages, not as commands): last backup and result, size, age of the copy on the standby, last verified restore, activation state, expiry of certificates.
- How the active server learns about the standby: no new way in between the two servers without a decision; the DNS and HTTPS probe of internal/failover exists.
- Every bad state says what to do and links to the text in docs/deploy.

**Done when:** a failed and an old backup are visible as such in a test.

**Out of scope:** starting a backup or drill from the console (Phase 6).
