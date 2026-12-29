# Services

The files in `deploy/systemd/` run peergate on both servers. They expect the binary
in `/usr/local/bin`, the deployment in `/opt/peergate` and the backups in
`/var/backups/peergate`.

    install -d -m 700 /etc/peergate /var/lib/peergate /var/backups/peergate
    install -m 600 deploy/systemd/options.example /etc/peergate/options
    install -m 644 deploy/systemd/peergate-* /etc/systemd/system/
    systemctl daemon-reload

Fill in `/etc/peergate/options`, then on both servers:

    systemctl enable --now peergate-start.timer peergate-backup.timer peergate-pull.timer

and on the active server the console, after a user was added (see ../console.md):

    systemctl enable --now peergate-serve.service

All timers can be on at both servers: a backup is only made by the active server, and
only the other one copies. `systemctl list-timers 'peergate-*'` shows when each ran,
`journalctl -u peergate-backup` what it said.

## What they may do
- `peergate-serve` and `peergate-pull` see no Docker, no home directories and may write
  only below the directories of peergate.
- `peergate-start` and `peergate-backup` talk to Docker. That is as good as root on the
  whole server; the other limits only help against mistakes.

To offer backups in the console, give it Docker too, with `systemctl edit peergate-serve`:

    [Unit]
    Requires=docker.service
    After=docker.service
    [Service]
    InaccessiblePaths=
    Environment=DOCKER_CONFIG=/var/lib/peergate/docker
    ReadWritePaths=/opt/peergate /var/backups/peergate

and add `--backup-recipient age1...` to `PEERGATE_SERVE`. Whoever takes over the console
then has the server. Without this the console cannot do more than its tokens allow.
