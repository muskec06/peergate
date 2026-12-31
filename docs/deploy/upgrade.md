# Upgrades

A version of peergate brings fixed versions of NetBird, PostgreSQL and Traefik. So there
are two parts: the program, and the deployment. Both need a few minutes; the network is
away for some seconds only, and devices with the NetBird client of the version before
stay connected.

**NetBird cannot go back.** A new version changes its database. The only way back is the
backup from just before the upgrade, together with the peergate from before. Keep both.

Choose a quiet time, and do not upgrade on the day a version appears.

## 1. The program, on both servers

```
cp -p /usr/local/bin/peergate /usr/local/bin/peergate-before
systemctl stop peergate-serve
cp -p /var/lib/peergate/peergate.db /var/lib/peergate/peergate-before.db
install peergate_*/peergate /usr/local/bin/peergate
systemctl start peergate-serve
```
Leave out the lines for `peergate-serve` where the console does not run. The console brings
its database to the new version by itself. An older peergate refuses it afterwards and says
so; to go back, stop the console and put both `-before` files in place again.

Look into `deploy/systemd` of the new archive too: if the services have changed, install
them again as in [systemd.md](systemd.md).

## 2. A backup, on the active server

```
systemctl start peergate-backup
peergate check backups --dir /opt/peergate --out /var/backups/peergate
```
Copy the newest file to your computer and verify it ([backup.md](backup.md)). The upgrade
refuses to begin on the active server without a good backup of the last hour.

## 3. The standby

First the standby: it must never have an older NetBird than the backups it copies, or it
could not take over.

```
peergate upgrade --dir /opt/peergate             # shows the changes
peergate upgrade --dir /opt/peergate --confirm   # writes the files, starts nothing
docker compose --project-directory /opt/peergate up -d
```
Devices that use the relay of this server change to the other one meanwhile.

## 4. The active server

```
peergate upgrade --dir /opt/peergate
peergate upgrade --dir /opt/peergate --confirm
peergate start --dir /opt/peergate
```
Look at it: `peergate check host --dir /opt/peergate`, the dashboard, a device of a site.
Then make another backup, so that the standby can take over with the new version.

The files that were replaced are in `/opt/peergate/before-upgrade-<time>`. If you had
changed one by hand, do it again in the new file.

## If it fails

- It does not start: `cd /opt/peergate && docker compose logs --tail 50`.
  If images could not be downloaded, nothing is lost: repeat the last command.
- It starts, but something important does not work: go back.

**Going back** loses what was changed since the backup of step 2. With the old program and
that backup, on the active server; the private key comes from your computer and is not
stored:

```
ssh root@<server> peergate-before restore --file /var/backups/peergate/<backup> --key /dev/stdin --out /opt/peergate --replace <domain> < peergate-backup.key
```
Then `peergate-before start --dir /opt/peergate`. The devices come back by themselves. With
`--tls files` the certificate comes from the backup as well. The standby stays as it is: a
newer standby can take over from an older server.

An empty new server works too, without `--replace` ([backup.md](backup.md), "Restoring a
server"); stop the old one first with `peergate stop`.

If the new PostgreSQL has another main version, `peergate upgrade` refuses. That upgrade is
a restore into a new deployment.

## The weekly check

GitHub Actions looks every Monday for new versions and known vulnerabilities of everything a
deployment runs (`.github/workflows/weekly.yml`). It changes nothing. If a person has to look,
the run is red, and its summary says why. It asks about

- a new version of NetBird, its dashboard, OpenTofu or the provider, or a new one of the same main
  version of PostgreSQL (D-046) and of Traefik 3.7 (D-054);
- an image that was built anew under the same version, mostly with corrected packages;
- a critical vulnerability, one that is being attacked, or a severe one in the programs themselves.
  Of severe ones in other packages of an image it gives only the number: they come and go
  with each image, and only its makers can correct them;
- known vulnerabilities in the libraries of peergate and its console.

What to do when it is red:

1. A new version or image: take it into a new peergate, with the tests. Attacks are known: today.
2. A vulnerability without a new image: read what it needs. If it can wait, write a line with the
   reason and a date into `scripts/weekly-known.txt`; from that date on it is red again.
   If it cannot wait, close what it needs, or stop that part.
3. "Not checked": start it again (Actions, weekly, Run workflow).

GitHub writes to the person who made the schedule or changed it last, if their settings say so
(Settings, Notifications, Actions). In a public repository it stops the schedule after 60 days
without activity; the page of the workflow then shows a button to start it again.

By hand: `scripts/weekly-check.py`, about 1 minute, 5 GB of disk.

## The NetBird clients

They are updated on their own, not by peergate. Upgrade the servers first, then the
gateways one after the other, then the devices.

## Tested

`scripts/upgrade-test.sh` upgrades from the NetBird version before to the current one in CI,
with one client of each version, and goes back.
