# 03 — Actions in the console

**Goal:** An operator does the daily work without a terminal.

**To do**
- For operators only: make a key for a site or role and revoke it (`internal/enroll`), download the gateway script, start a backup now.
- The console token is read-only (D-033). Actions use a second token, in a file that is optional; without it the buttons are not there.
- Every action asks for the password again if the last login is older than 15 minutes, and has a confirmation that names the target; it is in the audit log with the name of the user, not of the system.
- A new key is shown once and is not in the history of the browser or in a cache.
- A drill is not started from the console: it needs the standby and a person at both servers (D-006). The page shows the commands.

**Done when:** a browser test makes a key and revokes it; a viewer gets 403 for each action; the key is in no log and not in the database.

**Out of scope:** editing the plan, deleting devices, failover.
