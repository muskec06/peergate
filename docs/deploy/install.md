# Installing a server

The short form. For the first time follow [../guide.md](../guide.md).
Certificates and the host checklist: [hardening.md](hardening.md). Installing on
a real server happens only in the pilot phase.

1. Render the deployment on the server:
   `peergate init --role primary --domain <name> --acme-email <address> --out /opt/peergate`
2. Set `CF_DNS_API_TOKEN` in `/opt/peergate/.env`, or with `--tls files` put the
   certificate into `/opt/peergate/certs`.
3. `peergate check host --dir /opt/peergate` must show no `fail`.
4. Allow 443/tcp in the provider firewall only from your own address for now.
   Until the first admin exists, anyone who reaches the server can create it.
5. `peergate start --dir /opt/peergate`
6. Create the first administrator; it asks for the password:
   `peergate setup --url https://<name> --email <address> --name "<your name>"`
7. Log in at `https://<name>`.
8. Install the timers below.
9. Open the firewall for the ports in hardening.md.

Always start NetBird with `peergate start`, not with `docker compose up`: it looks
at the other server first. Docker itself never starts the NetBird container.

## With a standby: two more DNS names

Devices that cannot connect directly use a relay. The one built into the NetBird
server is lost together with it, so with a standby each server runs a relay of its
own, all the time, under a name of its own:

| Name (example) | Points to | Changes at a failover |
| --- | --- | --- |
| netbird.example.com | the primary | yes, to the standby |
| relay1.example.com | the primary, always | no |
| relay2.example.com | the standby, always | no |

Pass `--relays relay1.example.com,relay2.example.com` to `peergate init` on both
servers, in this order. All three records must be "DNS only" at Cloudflare. With
`--tls files` the certificate on each server must cover the domain and the name
of its own relay. `peergate check host` checks both names.

To add this to a server that is in use, start the standby first, then render the
primary again with `--force` and run `docker compose up -d`: the built-in relay
stops at that moment and the devices change over within seconds.

Then the standby:

1. From your computer copy the secrets of the primary, without storing them there:
   `ssh root@<primary> cat /opt/peergate/.env | ssh root@<standby> 'umask 077; cat > /root/primary.env'`
2. On the standby run `peergate init --role standby --secrets /root/primary.env`, the
   other options as on the primary. Then delete `/root/primary.env`.
3. The token of the primary for Cloudflare came along: put the standby's own token behind
   `CF_DNS_API_TOKEN=` in `/opt/peergate/.env`.
4. Start it once with `docker compose up -d` in `/opt/peergate`: database, Traefik and
   relay only. After up to two minutes `peergate check host --dir /opt/peergate` must show
   `pass` for both certificates.
5. Copies of the backups, both ways: [backup.md](backup.md). Then the same timers.

It runs no NetBird until a failover; see [failover.md](failover.md).

## Timers, the same on both servers

Each command does nothing on the server it is not meant for, so nothing has to be
switched over after a failover.

| Command (options `--dir`, `--out` and so on as in backup.md) | How often |
| --- | --- |
| `peergate start --if-down` | every minute |
| `peergate backup --if-active` | every six hours |
| `peergate backup pull` | every hour |

The first one brings NetBird back after a reboot or a crash. If the other server
took over meanwhile, it makes this server passive instead, and it fails loudly if
NetBird runs on both. The files for systemd are ready, see [systemd.md](systemd.md).

`scripts/install-test.sh` does all of this on the local machine with a test CA,
two clients and a restart, and removes everything afterwards.
