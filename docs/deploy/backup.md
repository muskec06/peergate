# Backup and restore

A backup is one encrypted file with everything needed to rebuild the server: the
three NetBird databases, the NetBird data volume, the rendered files, `.env` and
the user's certificate, if there is one. The server keeps running meanwhile.
Certificates from Let's Encrypt are not included; Traefik requests new ones.

## Key

On your own computer, not on a server:

    peergate backup keygen --out peergate-backup.key

Store the file in two places off the servers. Without it no backup can be read;
with it anyone can read all of them. The servers get only the public key
(`age1...`), so a server cannot read its own old backups.

## Making a backup

    peergate backup --dir /opt/peergate --out /var/backups/peergate --recipient age1...

- The result is `peergate-backup-<domain>-<UTC time>.tar.age`, mode 0600. A failed
  run leaves no file, removes no old backup and exits with code 1.
- Kept by default: all backups of the last 24 hours, and the newest of each of
  the last 7 days, 4 weeks and 6 months (`--keep-daily`, `--keep-weekly`,
  `--keep-monthly`). Files with other names are never touched.
- The outcome of the last run is in `backup-state.json` in the deployment
  directory.
- The databases are dumped one after the other. A change made in these seconds
  can be in one dump and not in the other.
- During the run the unencrypted dumps are in a private directory inside the
  deployment directory. It needs about as much free space as the databases.
- The files must also leave the server, see "Copies on the standby".

## Copies on the standby

The standby fetches new backups over SSH. The primary has no access to the
standby, so whoever takes it over cannot delete the copies there (but can offer bad ones, see
[../security.md](../security.md)); and the key of
the standby can do nothing on the primary but read these encrypted files.

1. On the standby: `ssh-keygen -t ed25519 -N "" -f /etc/peergate/pull-key`. Not below
   `/root`, which the service cannot see.
2. On the primary, one line in `/root/.ssh/authorized_keys`:

       command="/usr/local/bin/peergate backup serve --out /var/backups/peergate --domain <domain>",restrict ssh-ed25519 AAAA...

3. On the standby, connect once with
   `ssh -i /etc/peergate/pull-key -o UserKnownHostsFile=/etc/peergate/known_hosts root@<primary>`
   and compare the host key before accepting it (on the primary:
   `ssh-keygen -lf /etc/ssh/ssh_host_ed25519_key.pub`); end with Ctrl-D. `<primary>` is
   the name of its relay, which always leads to it.
4. On the standby, set `PEERGATE_PULL` in `/etc/peergate/options`; the timer in
   [systemd.md](systemd.md) then runs this every hour:

       peergate backup pull --dir /opt/peergate --out /var/backups/peergate --from root@<primary> --ssh-key /etc/peergate/pull-key --known-hosts /etc/peergate/known_hosts

   Try it at once: `systemctl start peergate-pull`.

Do the same the other way round, with a second key: after a failover the old
primary is the standby and has to copy from the new one.

A pull fetches only backups newer than the newest copy and never deletes a copy
because it is gone on the primary; the standby has its own retention. The checksum
of each file is compared, but whether the content is good shows only
`peergate restore --verify`, which needs the private key.

`peergate check backups --dir /opt/peergate --out /var/backups/peergate` works on
both servers and fails if the newest backup is older than 13 hours (`--max-age`)
or the last run failed. It warns if a backup is less than half as big as the one
before.

## Checking a backup

    peergate restore --file <backup> --key peergate-backup.key --verify

Checks every checksum and loads the databases into a temporary PostgreSQL
container without network, which is removed again. Do it on your own computer
(it needs Docker), so that the private key never gets to a server, and do it
regularly: only a backup that was loaded once is known to work.

## Restoring a server

This is for a new or an empty server. If the standby is there, use
[failover.md](failover.md) instead.

Needed: a host that passes `peergate check host`, the backup and the private key.

1. Make sure the old server is off or cannot be reached any more. Two servers for
   the same domain corrupt the network state.
2. Copy the backup and the key to the new server.
3. `peergate restore --file <backup> --key peergate-backup.key --out /opt/peergate`
4. Delete the key from the server.
5. `peergate check host --dir /opt/peergate`
6. `peergate start --dir /opt/peergate`
7. Point the DNS record of the domain to the new server. The devices reconnect by
   themselves with their old addresses; nobody enrolls again.

What was changed after the backup is lost: devices enrolled since then must enroll
again, and policies changed since then must be changed again. **Devices deleted since then,
for example stolen ones, are known to NetBird again: delete them once more, at once.**
In the test such a device did not connect by itself, but do not rely on that.

If there is a deployment already, the restore refuses and says what it found. With
`--replace <domain of that deployment>` it first proves in a temporary container
that the backup works, then deletes the old containers and databases and moves the
old files to `<dir>.replaced-<time>`. That directory holds secrets; delete it when
it is no longer needed. A restore that fails in the middle removes what it made.

If a restore was killed, for example because the server went down, run it again with
`--replace <domain>`. Until then `peergate start` refuses, because the data is not
complete. With `--replace` there may be a second `<dir>.replaced-<time>` then; your own
files are in the older one. A lost SSH connection does not end a restore.

Only the databases, the secrets, the certificate and the choices in `peergate.json`
come from the backup. Everything that says what runs is rendered by this peergate,
with its image versions; it refuses a backup of a newer NetBird. Changes made by hand
to the rendered files are lost.

Restore only backups from your own servers, and after a break-in only one from before
it: the encryption hides the content, but does not prove who made the file. See
[../security.md](../security.md).

## Every six hours with systemd

See [systemd.md](systemd.md). The backup runs as root: whoever may use Docker is root.

## The file format

An [age](https://age-encryption.org) file with a tar archive inside, whose first
entry `manifest.json` lists size and SHA-256 of all others. In an emergency it can
be opened without peergate: `age -d -i peergate-backup.key <file> | tar x`.
