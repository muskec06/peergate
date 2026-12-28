# The console

`peergate serve` runs the console: which sites are up, which devices are
connected, since when. It only reads from NetBird.

## Set up
On the active server, as root:

1. In the NetBird dashboard, create a service user with the role **Auditor** and
   an access token for it. The role reads everything and changes nothing.
2. Store the token: `umask 077; mkdir -p /etc/peergate /var/lib/peergate; cat > /etc/peergate/netbird-token`,
   paste it, Enter, Ctrl-D. peergate refuses a file that others can read.
3. Create a user of the console. It asks for the password:

       peergate user add ayse operator

   A `viewer` sees sites and devices, an `operator` also the audit log.
4. Start it, for example as a systemd service:

       peergate serve --netbird-url https://<domain> --netbird-token /etc/peergate/netbird-token --dir /opt/peergate

   With `--dir` (and `--backups`, if they are not in `/var/backups/peergate`) the
   console also shows whether the next failover would work.

   With `--alerts <file>` it tells about problems by e-mail and webhook, see
   [alerts.md](alerts.md).

## Open
The console only answers on the server itself (D-032). From your computer:

    ssh -L 8480:127.0.0.1:8480 root@<server>

and then http://localhost:8480 in the browser.

## Good to know
- "Connected" means connected to the management server. Devices keep reaching each
  other for a while without it, see [failover.md](deploy/failover.md).
- Whether the standby copies the backups is known from its visits: `peergate backup
  serve` notes them in `backup-served.json` beside the backups. The console cannot
  see whether a backup was ever tried with `peergate restore --verify`.
- "Missing" is a device that is offline although it was connected for at least 90 %
  of the week before.
- "Problems" lists what is wrong now: sites, missing devices, backups, standby,
  certificates and disks that are nearly full. Something counts once it has lasted
  for 2 minutes (`--problem-delay`). While NetBird cannot be read, the problems of
  sites and devices stay as they were.
- The traffic of the relay is read from its metrics, which a deployment publishes on
  `127.0.0.1:19090` only. Deployments made by an older peergate get this port when
  `peergate init` and `docker compose up -d` run again. Days and months are in UTC.
- If NetBird does not answer, the console shows the last known state and says how
  old it is. This also survives a restart of peergate.
- A site appears once the network plan is applied; see [plan.md](plan.md).
- Everything is in `/var/lib/peergate/peergate.db` (SQLite): users, sessions, the
  audit log and 90 days of connection history. Nothing in it is needed for NetBird.
- `peergate user disable <name>` locks somebody out at once.
- After 10 failed logins a name has to wait for 15 minutes; a restart of peergate
  ends the wait.
- You are logged out after 12 hours without a click, and after 7 days in any case.
- The console only answers as `localhost` or `127.0.0.1`. Browsers send its cookie to
  other services on localhost as well, so do not open unknown ones meanwhile.
