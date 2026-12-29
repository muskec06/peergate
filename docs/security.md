# If something is stolen

Who holds what, what it is good for, and what to do. The first thing in every case:
note the time, and keep the logs (`journalctl`, the audit log of the console, the
activity in the NetBird dashboard) before anything is rebuilt.

## What protects what

| Thing | Where | Gives |
| --- | --- | --- |
| `.env` | both servers | everything NetBird encrypts: its database, relay access; with Let's Encrypt also the DNS zone |
| Private backup key | off the servers, two places | every backup ever made |
| Read token | server of the console | the whole network plan and device list, no change |
| Action token (optional) | server of the console | full control over NetBird |
| Backup SSH keys | each server for the other | encrypted backups, nothing else |
| Setup key | the person who enrolls | one device, until it is used or expires |
| Webhook secret, mail password | `alerts.json` | forged or missing alerts |

**Both servers are equally trusted.** Each has the same `.env` and a valid certificate
for the domain. Whoever controls the standby can pretend to be the active server; the
primary then steps back at its next start and stays passive. Protect the standby like
the primary, and take an alert about a server that became passive seriously.

## A notebook or phone

It is a member of the network until it is removed; its key works without a password.

1. NetBird dashboard, Peers: delete the device. It is cut off within seconds. After a
   restore or failover with an older backup NetBird knows it again: delete it once more.
2. If a person was signed in on it: block the user, end their sessions, new password.
3. If an administrator used it: treat it as a stolen token (below) and look for SSH keys
   to the servers on it. If the private backup key was on it: see "A backup".
4. Check the activity log for devices, keys and policies added since the loss.

## A token or a password of the console

1. NetBird dashboard, the service user of the console: delete the token. It stops at once.
2. For the action token, look at everything changed since: users, tokens, setup keys,
   policies, routes. Delete what nobody knows. `peergate plan diff` shows what differs
   from the plan.
3. Make a new token, put it in the file the service reads, restart `peergate-serve`.
4. For a password: `peergate user passwd <name>` sets a new one, which also ends the sessions.

The console listens on loopback only, so its password is of no use without SSH access.
With the read token alone nobody can change anything, but the thief knows the network.

## The database, or a copy of the disk

This is `.env` and everything it opens: keys of the server, hashes of passwords and
tokens, the encrypted user data, names and addresses of all devices. The devices' own
private keys are not in it; traffic recorded earlier stays unreadable.

1. Assume the server itself is not trusted any more: go on with "A server".

## A backup

Without the private key a backup is useless. With it, it is the same as the database.

1. Backup stolen, key safe: nothing urgent.
2. Key stolen or lost: `peergate backup keygen` for a new pair, the new public key in
   `/etc/peergate/options` on both servers, make a backup at once and verify it. Delete
   old copies that you do not need, wherever they lie: the old key opens them for ever.
3. Both stolen: like a stolen database.

## A server

1. Take it off the network at the provider. Do not start NetBird anywhere yet.
2. Change what it knew, from a clean computer: the DNS token, the SSH keys of the
   administrators and of the backups, mail password, webhook secret.
3. Choose a backup from **before** the break-in. A server that was taken over can make
   backups that look right: the encryption does not prove who made them. In a database
   from such a backup the thief's administrators and policies come back, and loading it
   can run commands in the database container. peergate renders the Compose file itself
   and takes no program from the backup, but it cannot tell a good database from a bad one.
4. Set up a new host (docs/deploy/hardening.md), restore, and before the domain points
   to it: delete unknown users, tokens and keys in the dashboard.
5. The other server had the same secrets. Rebuild it too.
6. The secrets in `.env` cannot be exchanged under an existing database today. If they
   were read, the safe way is a new deployment: apply the plan again and enroll all
   devices again (docs/deploy/enroll.md).

The standby's copies can be spoiled too: the primary cannot delete them, but bad ones
that arrive for weeks push the good ones out by age. So verify a backup every month on
your own computer and **keep that copy there**. The standby refuses files that are
larger than offered, stops when its disk gets full and gives up after three hours.

## Known limits

- Who may use Docker on a server is root there: the backup and start services are.
- The connections on port 443 have no limit for each address. Someone who opens very
  many can keep others out; the tunnels between devices that exist go on. The firewall of
  the provider is the place for a limit.
- `govulncheck` and `npm audit` run in CI with every change; there is no scan of the
  images, which are pinned by digest and change only with a peergate version.
