# The console

`peergate serve` runs the console: which sites are up, which devices are
connected, since when. It only reads from NetBird, unless you allow actions.

## Set up
On the active server, as root. With a standby, do steps 2 and 3 there too, so that the
console can move with a failover ([failover.md](deploy/failover.md)):

1. In the NetBird dashboard (Users, Service Users), create a service user with the role **Auditor** and
   an access token for it. The role reads everything and changes nothing.
2. Store the token: `umask 077; mkdir -p /etc/peergate /var/lib/peergate; cat > /etc/peergate/netbird-token`,
   paste it, Enter, Ctrl-D. peergate refuses a file that others can read.
3. Create a user of the console. It asks for the password:

       peergate user add ayse operator

   A `viewer` sees sites and devices, an `operator` also the audit log.
4. Start it, as a service with [systemd.md](deploy/systemd.md) or by hand:

       peergate serve --netbird-url https://<domain> --netbird-token /etc/peergate/netbird-token --dir /opt/peergate

   With `--dir` (and `--backups`, if they are not in `/var/backups/peergate`) the
   console also shows whether the next failover would work.

   With `--alerts <file>` it tells about problems by e-mail and webhook, see
   [alerts.md](alerts.md).

## Actions
Each of these is offered to operators only, and only if its option is set:

| Option of `peergate serve` | Action |
| --- | --- |
| `--netbird-action-token <file>` | Make and revoke keys for devices and gateways |
| `--plan <directory>` | Download the script that sets up the gateway of a site |
| `--backup-recipient <age1...>`, with `--dir` | Make a backup now; needs root for Docker |

- The action token belongs to a second service user, with the role **Admin**: NetBird
  0.86.0 lets no smaller role make keys. Whoever reads this file controls the whole
  network. Leave the option out if keys made with `peergate key` are enough.
- Before a change the console asks for the password, if it was typed more than 15
  minutes ago; the script changes nothing and has no secret, so it does not ask. Every action is in the audit log with the name of the operator.
- A key is shown once. It is neither in the database nor in a log.
- A backup from the console removes no old ones; the timer does that.
- Failover and drills are not in the console on purpose (D-006).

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
- A device whose power or internet line fails says no goodbye. NetBird shows it as
  connected for another 2 to 6 minutes, until its server gives up the connection; an
  alert comes 2 minutes after that. A client that is stopped is seen at once.
  After a long outage a device needs up to 2 minutes to come back, because it asks less often.
- "Missing" is a device that is offline although it was connected for at least 90 %
  of the week before.
- "Problems" lists what is wrong now: sites, missing devices, backups, standby,
  certificates and disks that are nearly full. Something counts once it has lasted
  for 2 minutes (`--problem-delay`). While NetBird cannot be read, the problems of
  sites and devices stay as they were. The relay of the standby is asked once a minute.
- The traffic of the relay is read from its metrics, which a deployment publishes on
  `127.0.0.1:19090` only. Deployments made by an older peergate get this port when
  `peergate init` and `docker compose up -d` run again. Days and months are in UTC.
  Only the relay of this server is counted. Devices choose the relay that answers first, so
  add the one of the standby: see the traffic there in the panel of its provider.
- If NetBird does not answer, the console shows the last known state and says how
  old it is. This also survives a restart of peergate.
- A site appears once the network plan is applied; see [plan.md](plan.md).
- Everything is in `/var/lib/peergate/peergate.db` (SQLite): users, sessions, the
  audit log and 90 days of connection history. Nothing in it is needed for NetBird.
- `peergate user disable <name>` locks somebody out at once.
- After 100 failed logins within 15 minutes a name has to wait; a restart of peergate
  ends the wait. Sessions that are open go on. A user has at most 20 of them.
- You are logged out after 12 hours without a click, and after 7 days in any case.
- The console only answers as `localhost` or `127.0.0.1`. Browsers send its cookie to
  other services on localhost as well, so do not open unknown ones meanwhile.
