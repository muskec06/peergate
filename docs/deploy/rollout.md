# Rollout: all sites and people

In groups that grow, for example 5, 20, 100 devices and then the rest. Between two groups
are at least two working days. Before the first one: the failover was practised
([failover.md](failover.md)), and the policy "Default" is off ([guide](../guide.md), part 5).

## Before each group
- A list with names: which sites, which people, who is on the spot, who answers questions.
- A backup, and the plan with the new sites, checked and applied ([plan.md](../plan.md)).
  A site without a gateway is no alert; the console shows it as empty.
- Keys on the day they are used ([enroll.md](enroll.md)): for each gateway its own; for
  devices of the same role one key for as many devices as there are, `--uses 20`.

## After each group
| What must be so | Where |
| --- | --- |
| Every device of the list is there and connected, none is missing | console, Devices |
| No site is down, degraded or empty | console, Sites |
| No open problem that nobody understands | console, Problems |
| `peergate plan diff my-plan` finds nothing | your computer |
| One person of each role reaches what the plan allows, and not what it does not allow | a device of that role |
| Processor and memory of the server under a half | `docker stats --no-stream`, `free -m` |
| Traffic of the relay, times 2.6, fits the quota for all devices to come | console, Relay; [sizing.md](sizing.md) |

**Stop, and add nobody,** if one of these is not so and the reason is not known, or if there
are so many alerts that people no longer read them. More devices make it only harder to find.

For comparison, from `scripts/rollout-test.sh` with official clients on one machine:

| | 5 devices, 1 site | 25 devices, 5 sites | 125 devices, 25 sites |
| --- | --- | --- | --- |
| `plan apply`, both runs together | | 2 s | 3 s |
| New devices connected, after the last key | 2 s | 4 s | 6 s |

With 125 devices the whole server used 6 to 8 % of a processor and 0.5 to 0.8 GB of memory.

## Taking a group back
The groups before go on meanwhile.

1. `peergate key list`, and `peergate key revoke <id>` for each key of the group that is
   not used up.
2. On its gateways `sh gateway-<site>.sh remove`. Delete all other devices of the group in the
   NetBird dashboard, Peers.
3. Take the files of its sites out of the plan and apply it. This also deletes the keys
   that peergate has made for these sites.

## Handover
The owner does each of these once alone, with the documents only. What was unclear is
corrected in the document.

- [ ] Add a site with its gateway: [enroll.md](enroll.md)
- [ ] Remove a lost device, and see that it is cut off: [security.md](../security.md)
- [ ] Upgrade both servers: [upgrade.md](upgrade.md)
- [ ] Restore a backup on an empty server: [backup.md](backup.md), "Restoring a server"
- [ ] Find the private backup key in both places
- [ ] Say who runs a failover, and who does it if that person is away

## Calendar
Put these into a calendar that two people see. An alert tells some of them, but late.

| When | What |
| --- | --- |
| Each month | `peergate restore --verify` with the newest backup ([backup.md](backup.md)); a test alert; updates of the operating system on both servers |
| Each month | New versions of peergate. Not on the day a version appears. Has the weekly check run each Monday? ([upgrade.md](upgrade.md)) |
| Twice a year | The failover drill ([failover.md](failover.md)) |
| Twice a year | Go through users, devices and tokens in the dashboard, and delete what nobody knows |
| Two weeks before it ends | The token of the console. NetBird ends it on the date chosen when it was made; the console then cannot read NetBird and says so |
| Two weeks before it ends | The Cloudflare tokens of both servers, if they have an end. Without them the certificates are not renewed |
| When a person leaves | [emergencies.md](../emergencies.md), "The operator is gone", and their devices |
