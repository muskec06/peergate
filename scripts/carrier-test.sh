#!/usr/bin/env bash
# The fifth step of the pilot without real carriers: how much a site behind a mobile carrier
# gets, directly and over the relay of each server, what the relay costs a server, and how
# much traffic a site makes when nobody uses it. The carrier is played (deploy/server-test/
# carrier.py). Command output: /tmp/carrier-test.log.
#   scripts/carrier-test.sh         short measurements, only to see that all works
#   scripts/carrier-test.sh long    for the table in docs/deploy/sizing.md, about 8 minutes
set -euo pipefail
cd "$(dirname "$0")/.."
name=carrier-test
MAIL_PASSWORD=$(openssl rand -hex 16)
export MAIL_PASSWORD
. scripts/server-lib.sh
[ -d internal/web/dist/assets ] || die "build the console first: cd web && npm run build"
seconds=5 rest=15 # of each measurement
[ "${1:-}" != long ] || seconds=10 rest=60

step "two servers and a site"
prepare_site
machines server standby computer mail router-site carrier gateway inverter camera
admin_ssh server standby
pair
console
login
first_site
dc up -d phone meter >>"$log" 2>&1 || die "the phone"
join phone admins
address() { dc exec -T "$1" ip -4 -o addr show wt0 2>>"$log" | awk '{sub("/.*", "", $4); print $4}'; }
site=$(address gateway)
dc exec -T gateway iperf3 -s -D || die "iperf3"
wait_for 60 phone "the phone to reach the gateway" reaches phone "$site"

# carrier off, or carrier DOWN UP DELAY LOSS: another network for the site.
carrier() {
  dc exec -T carrier pkill -f carrier.py || true
  dc exec -T router-site sh /lan.sh carrier off
  if [ "$1" = off ]; then
    wait_for 30 phone "the site without a carrier" reaches phone "$site"
    return
  fi
  dc exec -T -d carrier python3 -u /carrier.py 192.168 "$@"
  wait_for 10 carrier "the carrier" dc exec -T router-site sh -c 'ip link set carrier0 up mtu 1500 && ip route replace default dev carrier0 table 77'
  dc exec -T router-site sh /lan.sh carrier on
  wait_for 30 phone "the site behind the carrier" reaches phone "$site"
}
# load SERVER SERVICE: processor time in ms and memory in MB until now.
load() {
  at "$1" on sh -c "curl -sS --unix-socket /var/run/docker.sock \"http://docker/containers/\$(cd /opt/peergate && docker compose ps -q $2)/stats?stream=false&one-shot=true\"" 2>>"$log" |
    jq -r '"\(.cpu_stats.cpu_usage.total_usage / 1e6 | floor) \((.memory_stats.usage - (.memory_stats.stats.total_inactive_file // .memory_stats.stats.inactive_file // 0)) / 1048576 | floor)"'
}
bytes() { dc exec -T "$1" sh -c "cat /sys/class/net/$2/statistics/rx_bytes /sys/class/net/$2/statistics/tx_bytes" | awk '{n += $1} END {print n}'; }
connection() { dc exec -T phone netbird status --json | jq -r '.peers.details[] | select(.fqdn | startswith("gateway")) | .connectionType'; }
is_connection() { reaches phone "$site"; [ "$(connection)" = "$1" ]; }
speed() { # speed [-R]: Mbit/s from the phone to the site, or back
  # On a line with losses the iperf3 server sometimes refuses a test, because it has not
  # finished the one before. iperf3 then ends with 0 and says it only in its output.
  for _ in 1 2 3; do
    dc exec -T meter iperf3 -c "$site" -t "$seconds" -J "$@" >"$work/iperf.json" 2>>"$log" || true
    ! jq -er '.end.sum_received.bits_per_second / 1e6 | . * 10 | round / 10' "$work/iperf.json" 2>>"$log" || return 0
    echo "iperf3: $(jq -r .error "$work/iperf.json")" >>"$log"
    sleep 2
  done
  die "iperf3 failed three times: $(jq -r .error "$work/iperf.json")"
}
slow=()
measure() { # measure NAME [LEAST]
  local rtt to from
  rtt=$(dc exec -T meter ping -c 10 -i 0.2 -q "$site" | tee -a "$log" | sed -n 's|^rtt.* = [^/]*/\([0-9]*\)[^/]*/.*|\1|p')
  to=$(speed)
  from=$(speed -R)
  printf '| %s | %s | %s | %s |\n' "$1" "$rtt" "$to" "$from" >>"$work/table.md"
  # What is too little even for a busy test machine and for losses at the wrong moment.
  awk -v t="$to" -v f="$from" -v least="${2:-1}" 'BEGIN {exit !(t >= least && f >= least)}' || slow+=("$1")
  tell "$1: $rtt ms, $to Mbit/s to the site, $from from it"
}
# idle NAME: what the site sends and receives when nobody uses it, but a connection is open.
idle() {
  local before month
  sleep 5
  before=$(bytes router-site "$line")
  sleep $rest
  reaches phone "$site" || die "the site is not connected"
  month=$((($(bytes router-site "$line") - before) * 30 * 86400 / rest / 1000000))
  tell "at rest, $1: $month MB in a month"
  [ "$month" -lt 4000 ] || die "a site at rest makes too much traffic"
}
line=$(dc exec -T router-site sh -c "ip -o -4 addr | awk '\$4 ~ /^1\\./ {print \$2}'")
all() { # all NAME: with each of the carriers
  carrier off && measure "none, $1" 50
  carrier 40 15 25 0 && measure "good, $1" 2
  carrier 8 2 60 1 && measure "weak, $1" 0.1
  carrier off
}
relay_of() { dc exec -T phone netbird status --json | jq -r '.peers.details[] | select(.fqdn | startswith("gateway")) | .relayAddress'; }
over() { is_connection Relayed && relay_of | grep "$1"; }
at_relays() { for h in server standby; do at "$h" on sh -c "cd /opt/peergate && docker compose $1 relay" >>"$log" 2>&1 || die "$1 the relay"; done; }

step "direct"
wait_for 60 phone "a direct connection" is_connection P2P
all direct
idle "a direct connection is open"

step "over a relay"
dc exec -T phone sh -c 'netbird down && netbird up --force-relay' >>"$log" 2>&1 || die "--force-relay"
for host in server standby; do
  relay=relay1 other=standby
  [ $host = server ] || relay=relay2 other=server
  at $other on sh -c 'cd /opt/peergate && docker compose stop -t 1 relay' >>"$log" 2>&1
  wait_for 90 phone "a connection over $relay" over $relay
  [ "$host" = standby ] || idle "a connection over a relay is open"
  read -r relay0 _ < <(load $host relay); read -r proxy0 _ < <(load $host traefik); net0=$(bytes $host eth0)
  to=$(speed); data=$(jq .end.sum_received.bytes "$work/iperf.json"); [ $host = standby ] || sent=$data
  read -r relay1 mem < <(load $host relay); read -r proxy1 _ < <(load $host traefik); net1=$(bytes $host eth0)
  tell "$relay: $to Mbit/s; processor time for 1 GB: relay $(((relay1 - relay0) * 1000000 / (data / 1000))) ms, Traefik $(((proxy1 - proxy0) * 1000000 / (data / 1000))) ms; memory of the relay $mem MB; the server moved $(((net1 - net0) * 100 / data)) % of the data"
  all "$relay"
  [ $host = standby ] || sleep 31 # the console looks at the relay every 30 seconds
  at $other on sh -c 'cd /opt/peergate && docker compose start relay' >>"$log" 2>&1
done
host=server

step "no connection is open"
dc exec -T phone netbird down >>"$log" 2>&1
closed_rest() { reaches() { :; }; idle "no connection is open"; }
closed_rest
[ "$(ask relay | jq '.months[0].sent')" -gt "$sent" ] || die "the console does not know the traffic of the relay"
printf '| Carrier, way | Delay, ms | To the site | From the site |\n| --- | --- | --- | --- |\n%s\n' "$(cat "$work/table.md")" | tee -a "$log"
[ ${#slow[@]} = 0 ] || die "too slow: ${slow[*]}"
echo "$name: passed in ${SECONDS}s"
