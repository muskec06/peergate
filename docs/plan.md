# The network plan

The plan is a directory of YAML files that says which sites, networks and roles
exist and who may reach what. Keep it in a git repository of your own (private:
it describes your network). `examples/plan/` is a complete example.

```
organization.yaml     overlay range, pool for virtual ranges, roles, access rules
sites/<site>.yaml     name, tags, LANs, devices without a client; the file name is the ID
```

## Change the network
```
peergate plan check my-plan
export NB_MANAGEMENT_URL=https://netbird.example.com
read -rs NB_PAT && export NB_PAT        # API token of an administrator
peergate plan diff my-plan
peergate plan apply --state my-plan-state my-plan                   # shows the diff and a code
peergate plan apply --state my-plan-state --confirm <code> my-plan  # makes the changes
```
- `apply` needs OpenTofu (`tofu`) on the same machine. It downloads the NetBird
  provider at the first run.
- The code belongs to exactly this diff on this server. If something changes in
  the meantime, the command shows the new diff and does nothing.
- **Keep the state directory** and back it up. It holds the state of OpenTofu
  (`terraform.tfstate`) and the audit log (`audit.jsonl`), but no token. Without
  the state, `apply` refuses to work instead of creating everything twice.
- `diff` ends with exit code 2 if NetBird differs from the plan, so it can also
  find changes that somebody made by hand.

## What the plan owns
Every object of the plan has a name that begins with `pg/`. Everything else in
NetBird is listed as "not in the plan" and stays as it is. Devices are not in the
plan: they join `pg/role/...` and `pg/gateway/...` when they are enrolled, and
applying the plan does not touch the members of a group.

**The policy "Default"**, which NetBird creates itself, lets every device reach
every other one. As long as it is enabled, the access rules of the plan limit
nothing between devices. Disable it by hand once the plan is applied and tested;
`diff` warns until then.

The overlay range is only compared. Set it in NetBird before the first device is
enrolled; later every device would get a new address.

## Targets of access rules
| Target | Means |
| --- | --- |
| `role:engineers` | the devices of a role |
| `site:konya` | all LANs of a site |
| `site:konya/plant`, `site:konya/plant/inverter-1` | one LAN, one device |
| `tag:solar`, `site:*` | the LANs of all sites with a tag, of all sites |
| `gateway:konya`, `gateway:*` | the gateways themselves, for example for SSH |

Taking out a site also deletes the setup keys that peergate has made for it, because
NetBird keeps a group as long as a key names it. Delete a key made in the dashboard
for such a group yourself. The devices stay, without the rights of the group.

Renaming a site file is a new site: the old one is removed and its gateways have
to join the new group. Change `name:` instead, which is only a description.

## Two sites with the same LAN
This is also for one site whose LAN is common at homes, such as 192.168.0.0/24 or
192.168.1.0/24: without a virtual range a notebook at such a home reaches the device
at home with that address, not the one at the site, and nothing tells it.

Give each a `virtual` range of the same size from `virtual_pool`; `plan check`
suggests a free one. The others then reach 192.168.10.11 in Konya as 10.200.1.11
and in Ankara as 10.200.2.11. The gateway translates one to one.

This translation has to happen behind NetBird's own filter, in a second network
namespace of the gateway. NetBird drops packets that were translated before, and
marking them as allowed would switch off the access rules for that LAN.
`scripts/same-lan-test.sh` shows the setup that works.
