# Backup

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
- The files must also leave the server; copying them to the standby is Phase 2
  step 03.

## Every six hours with systemd

`/etc/systemd/system/peergate-backup.service`:

    [Unit]
    Description=peergate backup
    Requires=docker.service
    After=docker.service

    [Service]
    Type=oneshot
    ExecStart=/usr/local/bin/peergate backup --dir /opt/peergate --out /var/backups/peergate --recipient age1...

`/etc/systemd/system/peergate-backup.timer`:

    [Unit]
    Description=peergate backup every six hours

    [Timer]
    OnCalendar=*-*-* 00/6:15:00 UTC
    RandomizedDelaySec=5min
    Persistent=true

    [Install]
    WantedBy=timers.target

Then `systemctl daemon-reload` and `systemctl enable --now peergate-backup.timer`.

## The file format

An [age](https://age-encryption.org) file with a tar archive inside, whose first
entry `manifest.json` lists size and SHA-256 of all others. In an emergency it can
be opened without peergate: `age -d -i peergate-backup.key <file> | tar x`.
