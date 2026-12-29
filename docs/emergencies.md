# Emergencies

Find the page, do the steps in order. In all four cases: **tell the users not to restart
devices and not to switch NetBird off and on.** Connections that exist go on for a
while; a restarted device reaches nobody until the server is back.

| What you see | Go to |
| --- | --- |
| Dashboard and console do not answer | [The server is lost](#the-server-is-lost) |
| "Certificate not valid" in the browser or an alert | [The certificate has expired](#the-certificate-has-expired) |
| One site is missing, the others work | [A site is down](#a-site-is-down) |
| Nobody has the passwords or the keys any more | [The operator is gone](#the-operator-is-gone) |
| A device, token or server was stolen | [security.md](security.md) |

## The server is lost

1. Is it only the program? Log in with SSH and look:
   ```
   systemctl status docker
   systemctl list-timers 'peergate-*'
   journalctl -u peergate-start -n 20
   peergate check host --dir /opt/peergate
   ```
   `peergate-start` tries again every minute. If it says that the other server is active,
   that is right: use the other one.
2. No SSH: look into the panel of the provider. If the server is back within minutes,
   waiting loses nothing.
3. It does not come back and there is a standby: [deploy/failover.md](deploy/failover.md).
   Switch the old server off first. You need the private backup key. The devices come back
   within about 10 minutes after the change of the DNS record.
4. There is no standby: [deploy/backup.md](deploy/backup.md), "Restoring a server". You
   need a new server, the newest backup and the private backup key.

## The certificate has expired

Devices refuse the server until it is renewed; both servers refuse to start NetBird
beside one with an invalid certificate.

1. See what is wrong: `peergate check host --dir /opt/peergate`
2. With Let's Encrypt (the default), Traefik renews 30 days ahead, so it has failed for
   weeks. The reason is in its log:
   ```
   cd /opt/peergate && docker compose logs --tail 50 traefik
   ```
   Most often the Cloudflare token was deleted or has expired. Make a new one
   ([deploy/hardening.md](deploy/hardening.md)), put it into `.env` on **both** servers and
   run `docker compose up -d traefik`.
3. With certificates of your own: replace `certs/fullchain.pem` and `certs/privkey.pem`,
   then `docker compose restart traefik`.
4. Check again with step 1. The devices come back by themselves.

## A site is down

1. In the console open the site: since when, and which gateway.
2. Ask somebody there: is there power, is there internet? That is the reason most often.
3. On the gateway, on the spot or over another way:
   ```
   sh gateway-<site>.sh status
   netbird status
   ```
4. "Management: Disconnected": the gateway cannot reach the server. Check its DNS, its
   clock and whether a firewall blocks 443/tcp to the outside.
5. Connected, but the devices do not answer: is the gateway still in the LAN with its old
   address? Repair with `sh gateway-<site>.sh install`; it may run at any time.
6. The machine is broken: [deploy/enroll.md](deploy/enroll.md), "Replace a gateway".

## The operator is gone

So that it stays harmless, two people should have each of these: an administrator account
in NetBird, SSH access to both servers, access to the provider and to Cloudflare, and the
private backup key.

1. **A user of the console** is replaced on the server: `peergate user add <name> operator`,
   and `peergate user disable <name>` for the person who left.
2. **An administrator of NetBird**: another one blocks the account and deletes its access
   tokens and devices.
3. **SSH**: remove the key of the person from `authorized_keys` on both servers. Without
   any SSH access use the rescue console of the provider.
4. **Private backup key lost**: `peergate backup keygen` for a new pair, the new public key
   into `/etc/peergate/options` on both servers, a backup at once. The old backups cannot
   be read by anybody any more.
5. **No administrator of NetBird is left**: peergate has no way in, on purpose. Devices and
   sites go on working. Get help before you change anything on the server, and make a
   backup first: `systemctl start peergate-backup`.
6. If the person did not leave as a friend: [security.md](security.md), "A token or a
   password of the console".
