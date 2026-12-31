# Failover

When the primary is lost, the standby takes over with the newest backup. A human
does it; nothing here happens by itself.

**Is it urgent?** Less so in the first minutes, more with time (measured, see
docs/PROJECT.md section 3). Devices that exchange traffic directly go on. But:

- A direct connection without traffic closes after 15 minutes and cannot reopen.
- Devices that are not connected at the moment cannot reach each other.
- If the whole server is gone, connections over its relay stop within seconds.
- Changes and logins do not work.

**Tell everybody: do not restart devices or NetBird, do not switch it off and on.**
A restarted device reaches nobody until a server is back; then it returns by itself.

If the primary will be back within minutes, waiting loses nothing; a failover
loses every change since the newest backup.

## The primary is lost

1. **Make sure the primary is off.** Switch it off in the panel of its provider.
   Not answering is not enough: two active servers are worse than none.
2. On the standby, look at what would happen. Nothing is changed:

       peergate failover --dir /opt/peergate --backups /var/backups/peergate

   Read the age of the backup. Everything changed since then will be lost.
3. From the computer that has the private key, so that it never lies on a server:

       ssh root@<standby> peergate failover --dir /opt/peergate --backups /var/backups/peergate --key /dev/stdin --confirm <domain> < peergate-backup.key

4. Change the DNS record as the command shows it: only the domain, not the relays.
   At Cloudflare: DNS, Records, Edit; "DNS only", TTL 1 minute.
5. Check: `peergate check host --dir /opt/peergate` and the dashboard. Devices come
   back by themselves, with their old addresses, **within about 10 minutes after the
   change of the record**. The TTL of 1 minute does not help them: the NetBird client
   keeps the address of its server for 5 minutes on its own. For a device that cannot
   wait, start its client again (`netbird down; netbird up`, or off and on in the
   app), but only now, 2 minutes after the change. A site also needs its gateway back.
6. Start the console here, it was lost with the primary, and the alerts with it:
   `systemctl enable --now peergate-serve`
7. Tell the people who enrolled a device or changed a policy after the backup. Delete
   devices again that were deleted after it: NetBird knows them once more.

**The command was interrupted** (Ctrl-C, the server went down): run it again, that is
enough at any moment. A lost SSH connection does not end it; look with
`peergate check host --dir /opt/peergate` whether it is done. If it says that NetBird
runs on this server already, go on with the DNS record.

If NetBird ends while it starts, the command starts it again and says so. If it says in the
end that NetBird does not answer, look at why (`docker compose logs netbird-server` in
`/opt/peergate`), then run the same command again.

If something answers like NetBird but with an invalid certificate, neither server
starts: renew that certificate or stop NetBird there.

If the command says that the other server is active although it is off, something
else answers. Only if you are certain, add `--other-server-is-off`.

## Before it happens

The console and the alerts run on the active server. Nobody is told by them when that
server is gone: set up the heartbeat ([alerts.md](../alerts.md)). Prepare the console on
the standby as well, but do not start it there: `/etc/peergate/netbird-token`,
`alerts.yaml` with its password files, `PEERGATE_SERVE` in `/etc/peergate/options`, and
the users of the console ([console.md](../console.md)). They are not in the backups.

## The old primary comes back

Its timer sees that the standby is active and makes it passive; Docker never
starts NetBird by itself. To be safe, run `peergate stop --dir /opt/peergate` on
it. It now copies the backups of the active server and can take over in turn.
Its console starts too and only says that this is not the active server; switch it off:
`systemctl disable --now peergate-serve`.

If `peergate start` ever reports TWO ACTIVE SERVERS: run `peergate stop` on the
one the domain does not lead to.

## Changing over on purpose, or going back

Without losing anything; NetBird is away for about a minute. A is active, B takes
over.

1. On A: `peergate stop --dir /opt/peergate`
2. On A, one last backup, without `--if-active`:
   `peergate backup --dir /opt/peergate --out /var/backups/peergate --recipient age1...`
3. On B: `peergate backup pull ...` as in its timer.
4. On B: steps 2 to 6 from above. On A switch off the console.

To give up before step 4: on A `peergate start --activate --dir /opt/peergate`.

## What happens to the data

The databases change over in one moment after the backup was loaded and checked;
if anything fails before, nothing has changed. The databases that were there stay
in PostgreSQL as `netbird_replaced` and so on until the next failover to this
server.

## Tested

`scripts/fault-test.sh` kills a failover and a restore at every command they give to
Docker, and does the same command again.

`scripts/failover-test.sh` runs all of this in CI with two servers on one machine
and prints the times. On 2026-12-28: API after 4 s, devices connected again after
9 s, on purpose after 15 s. There the devices find the new address at once.

`scripts/drill-test.sh 300s` does it with DNS, a site, a notebook and a phone, each
behind its own router or name server, all connections relayed. On 2026-12-29, NetBird
0.86.0, seconds since the power cut or since "peergate stop":

| | Primary lost | On purpose |
| --- | --- | --- |
| API answers, DNS record changed | 41 | 21 |
| Notebook connected | 353 | 22 (client started again) |
| Phone connected, its name server keeps addresses for 90 s | 366 | 173 |
| Gateway of the site connected | 468 | 122 |
| Longest time in which the notebook did not reach the site | 426 | 189 |

A person adds the time to notice and to decide. What a drill with real servers has to
add: phones in a mobile network, and name servers that keep addresses even longer.
