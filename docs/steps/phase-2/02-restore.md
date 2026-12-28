# 02 — Restore and verification

**Goal:** `peergate restore` rebuilds a server from a backup, and every backup can be proven usable.

**To do**
- `peergate restore --file <backup> --key <file> --out <dir>`: verify the manifest, write the deployment directory, load the three databases, restore the data volume. Works on an empty host.
- Refuse to touch a directory or volumes that already hold data, unless the user names the target explicitly; say what would be lost.
- Image versions: restore with the versions of the backup; warn when this peergate would render others.
- `peergate restore --verify`: load the backup into temporary containers and check it (tables, one account, number of peers), then remove them. Nothing of a running deployment is touched.
- NetBird is not started by the restore; the user (or step 04) starts it.
- Test in CI: install, enroll clients, back up, destroy everything including volumes, restore, start; the clients reconnect without enrolling again and keep their IDs and addresses.
- docs/deploy/backup.md: restore procedure.

**Done when:** the CI test passes; a damaged file and a wrong key are refused before anything is written.

**Out of scope:** the standby and DNS (03, 04), upgrading NetBird during a restore.
