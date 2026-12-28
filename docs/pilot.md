# What the pilot needs from the owner

Nothing here goes into the repository. Real names and addresses are kept under `data/`.

| Needed | Details | By |
| --- | --- | --- |
| Two servers, better at two providers | Debian or Ubuntu, 1 CPU, 2 GB RAM, 20 GB free, public IPv4, firewall of the provider | first step |
| Three DNS names at Cloudflare | the domain and one for each relay, all "DNS only"; see [deploy/install.md](deploy/install.md) | first step |
| A Cloudflare token for each server | this zone only: Zone Read, DNS Edit | first step |
| An address for Let's Encrypt | gets a message if a certificate is about to expire | first step |
| SSH keys of the administrators | two people, keys only | first step |
| Two places off the servers | for the private backup key | first backup |
| A mail account that may send by SMTP with TLS | and who gets the alerts; or the address of a webhook | alerts |
| The list of sites | name, LANs, important devices, which sites use the same LAN | network plan |
| A Linux machine at the first site | systemd or OpenRC, root, somebody on the spot | first gateway |
| The roles and who may reach what | begin with administrators and one more | network plan |
| Two operators | names for the console, and who runs a failover | console |
| A time for the drill | an evening on which the network may be away for an hour | failover drill |

The owner approves each step that touches a server, a DNS record or a device, in the
session in which it happens.
