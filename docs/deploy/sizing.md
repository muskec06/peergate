# Sizing

**One processor and 2 GB of memory carry 1000 devices**, as long as only the plan gives
access. Two processors are the better choice: they cost little and leave room for a
backup, an upgrade or relay traffic at the same time.

**Disable the policy "Default" before the network grows** ([guide](../guide.md), part 5).
With it everyone may reach everyone, and each device keeps a list of all others.

Measured on 2026-12-28 with NetBird 0.86.0 and PostgreSQL 17.12, server and database
together on one processor: `scripts/load-test.sh 100`, `300`, `1000 500`, and
`ACCESS=everyone scripts/load-test.sh 1000 100`.

## NetBird

A fifth of the devices are gateways of a site each, a tenth are engineers.

| | 100 devices | 300 devices | 1000 devices |
| --- | --- | --- | --- |
| Real clients among them | 100 | 300 | 500 |
| First registration of all clients at once | 2.3 s | 5.9 s | 10.4 s |
| All clients back after a restart of the server | 3.5 s | 6.1 s | 5.3 s |
| Processor time for that: NetBird, PostgreSQL | 0.6 s, 1.0 s | 1.3 s, 1.4 s | 2.6 s, 1.9 s |
| Memory: NetBird, PostgreSQL | 57, 90 MB | 148, 91 MB | 290, 95 MB |
| Processor at rest | under 1 % | under 1 % | 1 % |
| Reading all devices over the API | 26 ms, 131 kB | 36 ms, 396 kB | 77 ms, 1.3 MB |

The same with the policy "Default", 1000 devices and only 100 real clients:

| | Plan only, 500 clients | Everyone, 100 clients |
| --- | --- | --- |
| All clients back after a restart | 5.3 s | 19 s |
| Processor time of NetBird for that | 2.6 s | 29 s |
| Processor in the seconds after | 1 % | 47 % |
| Memory of one client | 22 MB | 80 MB |

The work grows with devices times devices. Estimated from this, 1000 real devices would keep one processor
busy for about five minutes after every restart, and small gateways would run out of memory.

## peergate

| | 100 devices, 20 sites | 300, 60 | 1000, 200 |
| --- | --- | --- | --- |
| Reading NetBird, every 30 seconds | 0.06 s | 0.2 s | 1.3 s |
| Saving it | 1 ms | 2 ms | 39 ms |
| Database after 90 days, ten losses a day for each device | 15 MB | 47 MB | 118 MB |
| Memory of `peergate serve` | 60 MB | 63 MB | 71 MB |
| `plan apply` of all sites into an empty NetBird | 5 s | 8 s | 32 s |
| Slowest answer of the API | under 1 ms | 2 ms | 6 ms |
| Console: lists of sites and devices | 0.07 s | 0.08 s | 0.06 s |
| Console: search, most of it is the pause after the last key | 0.3 s | 0.3 s | 0.3 s |

A page of 100 devices is 28 kB, all 1000 are 266 kB. Reading NetBird takes one question for
each site. That is under 5 % of a processor with 200 sites, so it stays as it is; with many
more sites a longer `--interval` helps.

## Relay

Devices that cannot connect directly, often those behind mobile carriers, send all their
data over a server. Measured on 2026-12-29 with `scripts/carrier-test.sh long`, NetBird
0.86.0, everything on one machine with 4 processors, the site behind a **played** carrier:

| Carrier: down, up, delay one way, losses | Way | Round trip | To the site | From the site |
| --- | --- | --- | --- | --- |
| none | direct | 1 ms | 4 Gbit/s | 4 Gbit/s |
| | relay | 1 ms | 420 to 490 Mbit/s | 350 to 460 Mbit/s |
| 40, 15 Mbit/s, 25 ms, 0 % | direct | 52 ms | 36 Mbit/s | 14 Mbit/s |
| | relay | 53 ms | 24 to 33 Mbit/s | 12 Mbit/s |
| 8, 2 Mbit/s, 60 ms, 1 % | direct | 122 ms | 7 Mbit/s | 1.8 Mbit/s |
| | relay | 123 to 218 ms | 0.9 to 5.5 Mbit/s | 1.5 Mbit/s |

- **For each GB of data the server moves 2.6 GB**, in and out together. Look at what your
  provider counts: only what goes out, or both.
- A processor is busy for about 27 s with each GB, half for the relay, half for Traefik. So
  one processor ends at about 300 Mbit/s; the quota of the contract ends much earlier.
  The relay needs 11 MB of memory.
- On a line with losses the relay is much slower than a direct connection and changes a lot.
- A site that nobody uses needs 0.2 to 0.5 GB a month for the servers and a relayed
  connection, and **about 1.5 to 2 GB for each direct connection that is open**. NetBird closes one
  after 15 minutes without traffic, but a program that asks a device every few minutes
  keeps it open. This counts for the contract of the SIM card, not for the server.

### Measure a carrier
With an administrator's notebook in another network, and iperf3 there and on the gateway.
Agree on a limit in GB before: one run is 10 seconds of the full speed, 50 MB at 40 Mbit/s.
```
iperf3 -s                                # on the gateway; end it afterwards with Ctrl-C
ping <NetBird address of the gateway>    # on the notebook, from here on
netbird status -d                        # "Connection type" of the gateway, "Relay server address"
iperf3 -c <address>                      # to the site
iperf3 -c <address> -R                   # from the site
netbird down; netbird up --force-relay   # the same once more over the relay
netbird down; netbird up --force-relay=false
```
If iperf3 says "Connection refused" or "reset" on a line with losses, wait a moment and repeat.
Do each three times, at different hours. The devices choose the relay that answers first; to
measure the other one, stop the first for these minutes (`docker compose stop relay` in
`/opt/peergate`, then `start`): connections over it break for some seconds.

## What this does not say

- 500 of the 1000 devices were rows in the database that never connect; more real clients
  did not fit into the memory of the test machine. Expect up to twice the processor time.
- The clients were on the same machine, without TLS and Traefik, and without traffic.
- The carriers were played. The pilot measures real ones, and how many devices need the relay.
- The restart was short. After a longer outage clients wait up to about a minute before
  they try again (docs/PROJECT.md, section 3).
