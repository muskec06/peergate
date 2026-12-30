# From an empty server to a reached device

(Türkçe: [tr/kilavuz.md](tr/kilavuz.md))

One server, one site, one person. It takes about an hour, most of it waiting for DNS
and accounts. A second server for failover comes afterwards: the last section.

## What you need
| | |
| --- | --- |
| A server | Debian or Ubuntu, 1 CPU, 2 GB RAM, 20 GB free disk, a public IPv4 address, root over SSH |
| A domain at Cloudflare | here `netbird.example.com`; replace it everywhere |
| Your computer | Linux or macOS with SSH; for the network plan also [OpenTofu](https://opentofu.org) 1.13.14 or newer (a security fix) |
| A machine in the site | Linux with systemd or OpenRC, root, an address in the LAN of the site |
| The program `peergate` | on the server and on your computer, in `/usr/local/bin` |

`peergate version` must work on both. Unpack the archive you were given. Without one build it with
`CGO_ENABLED=0 go build ./cmd/peergate`; for the console build `web/` before that.

## 1. Name and token
1. In Cloudflare add an A record `netbird` with the address of the server, **DNS only**
   (grey cloud), TTL 1 minute.
2. My Profile, API Tokens, Create Token, Custom: Zone / Zone / Read and Zone / DNS / Edit,
   for this zone only. Keep the page open until step 2.3.

## 2. The server
As root on the server:

1. Install Docker: https://docs.docker.com/engine/install/. `docker compose version` must
   show 2 or later.
2. Write the deployment:
   ```
   peergate init --role primary --domain netbird.example.com --acme-email you@example.com --out /opt/peergate
   ```
   Copy `/opt/peergate/.env` to a safe place off the server: without it nobody can use
   the database.
3. Put the token behind `CF_DNS_API_TOKEN=` in `/opt/peergate/.env`.
4. In the firewall of the provider allow 443/tcp **only from your own address** and from
   the server itself; until step 6 anybody who gets there could become the administrator.
5. Look, then start:
   ```
   peergate check host --dir /opt/peergate
   peergate start --dir /opt/peergate
   ```
   Every `fail` of the check must be gone before the start. The certificate needs up to two
   minutes: until then the next command says that the certificate is not valid.
6. Create the first administrator. Use a password from a password manager:
   ```
   peergate setup --url https://netbird.example.com --email you@example.com --name "Your Name"
   ```
7. Open the firewall for everybody: 80/tcp, 443/tcp, 3478/udp. SSH only for you.
8. Log in at `https://netbird.example.com`. The first time NetBird offers a tour that would
   add devices and rules of its own: choose "Skip to Dashboard".

## 3. Backup
1. On your computer, not on the server:
   ```
   peergate backup keygen --out peergate-backup.key
   ```
   Store the file in two safe places. Copy the public key that is shown (`age1...`).
2. On the server, in the directory of the unpacked archive, install the services as in
   [deploy/systemd.md](deploy/systemd.md), with the public key in `/etc/peergate/options`.
   With one server leave `peergate-pull.timer` out.
3. Make a backup now and look at it:
   ```
   systemctl start peergate-backup
   ls -l /var/backups/peergate
   ```
4. Copy it to your computer and prove that it works (needs Docker there):
   ```
   peergate restore --file <backup> --key peergate-backup.key --verify
   ```

## 4. The network plan
1. On your computer copy `examples/plan` to `my-plan`, a git repository of your own. Put
   your site, its LAN and your roles into it; [plan.md](plan.md) explains the files.
2. In the dashboard: Settings, Networks, "Network Range": enter the range of
   `organization.yaml`, before the first device joins. `peergate plan diff` says whether
   the two agree.
3. In the dashboard: Users, your own user, Access Tokens, Create Access Token, for one
   day. Copy it at once, it is shown only once. Then:
   ```
   export NB_MANAGEMENT_URL=https://netbird.example.com
   read -rs NB_PAT && export NB_PAT
   peergate plan check my-plan
   peergate plan apply --state my-plan-state my-plan
   ```
   The last one shows what it would do and a code. Repeat it with `--confirm <code>`.

## 5. The site and the person
1. The gateway of the site: [deploy/enroll.md](deploy/enroll.md), "A new site".
2. Your notebook: the same page, "The device of a person".
3. From the notebook open a device in the site, for example its web page, by the address
   in the plan. **It is reached: the network works.**
4. In the dashboard, Access Control, Policies: disable the policy "Default". Try again what must be
   reached, and also what must not.

## 6. The console and alerts
[console.md](console.md), then [alerts.md](alerts.md). Send yourself a test alert.

## Then
- The standby server: [deploy/install.md](deploy/install.md), "With a standby". Practise
  the change-over once while nobody depends on it: [deploy/failover.md](deploy/failover.md).
- All other sites and people, the handover and a calendar: [deploy/rollout.md](deploy/rollout.md).
- What to do if something breaks: [emergencies.md](emergencies.md); if something is stolen:
  [security.md](security.md).
- A new version of peergate or NetBird: [deploy/upgrade.md](deploy/upgrade.md).
- Certificates and the checklist for the host: [deploy/hardening.md](deploy/hardening.md).
