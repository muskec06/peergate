# Add sites, gateways and devices

Checked with NetBird 0.86.1. All commands run on your own computer unless they
say otherwise. They need the address of the server and an API token of an
administrator:
```
export NB_MANAGEMENT_URL=https://netbird.example.com
read -rs NB_PAT && export NB_PAT
```
`peergate key` writes to an audit log on the computer where you run it: as root in
`/var/lib/peergate/peergate.db`, otherwise in your settings, on Linux in
`~/.config/peergate/peergate.db`. The console shows only the log of its own server.

## A new site
1. Add `sites/<site>.yaml` to the plan and apply it ([plan.md](../plan.md)). If
   another site has the same LAN, or homes of your people may have it (192.168.1.0/24),
   give this one a `virtual` range.
2. Write the script for its gateway and copy it to that machine:
   ```
   peergate gateway script my-plan <site> > gateway-<site>.sh
   ```
3. On the gateway, as root. This only looks and changes nothing:
   ```
   sh gateway-<site>.sh check
   ```
4. Make a key. It is shown once, works for one machine and ends after a day:
   ```
   peergate key gateway <site>
   ```
5. On the gateway; paste the key when it asks:
   ```
   sh gateway-<site>.sh install
   ```

The gateway is a Linux machine with systemd or OpenRC, `iproute2`, and `iptables`
if the site has a virtual range; it needs an address in every LAN of the site. If
it cannot download the NetBird client from GitHub, bring the file of the same
release and set `NETBIRD_TARBALL=<file>`; the script checks it.

- `install` may run again at any time. It repairs what is missing.
- After a change of the site's LANs, write the script again and run its `install`.
- `sh gateway-<site>.sh remove` takes back what `install` has made, and
  the machine leaves NetBird. If NetBird cannot be reached, it says so after some seconds:
  delete the machine in the dashboard then. The settings stay in `/var/lib/netbird`.
- The script turns on forwarding, so the gateway also forwards between its own
  networks. If they must stay apart, for example the plant and an office network,
  say so in the firewall of the machine.
- On a machine without systemd and OpenRC the script refuses to install. In a
  container use the official image with `restart: unless-stopped`: it ends if the
  server answers with an error at the start. Virtual ranges do not work there.

## Replace a gateway
Set up the new machine as above, with a new key. Both can run at the same time;
NetBird uses one that is connected. Then delete the old machine in the NetBird
dashboard, otherwise the console keeps showing it as missing. Do that at once if
the old machine was stolen: a deleted device can no longer connect.

## The device of a person
The role must be in the plan. Make a key, and give it to the person in a way that
others cannot read:
```
peergate key role <role>
```
| Device | How to join |
| --- | --- |
| Linux, macOS, Windows | Install the client, put the key into a file, run `netbird up --management-url https://<domain> --setup-key-file <file>` and delete the file |
| Android | In the app: menu, "Change Server", enter `https://<domain>`, "Add this device with a setup key" |
| iPhone, iPad | Set the server in the settings of the app. NetBird does not document the steps; try them once before you need them |

The command line takes the key also as `--setup-key <key>`, but then it stays in
the history of the shell.

A device that joined with a key belongs to nobody in NetBird and its login does
not end. If a person leaves or loses a device, delete the device in the dashboard.

## Keys
```
peergate key list
peergate key revoke <id>
```
A revoked or expired key enrolls no new device; devices that used it stay.
