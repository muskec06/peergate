#!/usr/bin/env bash
# Measures what devices can still do while the server is away. Not a test with
# an expected result: it prints what it sees. Results: docs/deploy/failover.md.
#   scripts/outage-test.sh stop   [MINUTES]  only NetBird is stopped
#   scripts/outage-test.sh silent [MINUTES]  the whole primary stops answering,
#                                            without closing any connection
#   scripts/outage-test.sh always [MINUTES]  like stop, but the devices keep all
#                                            connections open (lazy connections off)
# They can run at the same time. Command output: /tmp/outage-<mode>-test.log.
set -euo pipefail
cd "$(dirname "$0")/.."

mode=${1:-}
minutes=${2:-35}
case $mode in
  stop) subnet=10.232 ;;
  silent) subnet=10.233 ;;
  always) subnet=10.234 ;;
  *) echo "usage: $0 stop|silent|always [MINUTES]" >&2; exit 2 ;;
esac
name=outage-$mode
clients_file=deploy/outage-test/clients.yml
. scripts/two-servers.sh

status() { clients exec -T "$1" netbird status --json 2>>"$log"; }
# reach FROM TO: one ping by NetBird address.
reach() { clients exec -T "$1" ping -c 1 -W 2 "${ip[$2]}" >>"$log" 2>&1; }
# reach_within SECONDS FROM TO: prints how long it took, or "no".
reach_within() {
  local began=$SECONDS
  until reach "$2" "$3"; do
    [ $((SECONDS - began)) -lt "$1" ] || { echo no; return; }
    sleep 1
  done
  echo "after $((SECONDS - began))s"
}
# peer FROM TO: how FROM sees TO, without causing traffic.
peer() {
  status "$1" | jq -r --arg ip "${ip[$2]}" '.peers.details[] | select(.netbirdIp == $ip) | "\(.status) \(.connectionType)"'
}
say() { printf '%s-test: %4ds  %s\n' "$name" $((SECONDS - outage)) "$*"; }
all_managed() {
  for c in "${all[@]}"; do status "$c" | jq -e '.management.connected and .signal.connected' >/dev/null || return 1; done
}

prepare
start_servers
if [ "$mode" = always ]; then
  account=$(api GET "$url/api/accounts" | jq -c '.[0]')
  api PUT "$url/api/accounts/$(jq -r .id <<<"$account")" "$(jq '{settings: (.settings + {lazy_connection_enabled: false})}' <<<"$account")" >>"$log" ||
    die "could not switch lazy connections off"
fi
all=(client-a client-busy client-quiet client-idle client-restarted client-relay-a client-relay-b)
# The relay clients shall use the relay of the server that will be lost.
standby stop relay >>"$log" 2>&1
clients up -d >>"$log" 2>&1 || die "the clients did not start"
wait_for 120 client-a "all clients to be connected to management" all_managed
declare -A ip
for c in "${all[@]}"; do ip[$c]=$(status "$c" | jq -r '.netbirdIp | split("/")[0]'); done
outage=$SECONDS
for pair in "client-a client-busy" "client-a client-quiet" "client-a client-restarted" "client-relay-a client-relay-b"; do
  read -r from to <<<"$pair"
  took=$(reach_within 60 "$from" "$to")
  [ "$took" != no ] || die "$from does not reach $to"
done
standby start relay >>"$log" 2>&1
sleep 20 # connections change from the relay to a direct one
for c in client-busy client-quiet client-idle client-restarted; do echo "$name-test: before: client-a sees $c: $(peer client-a $c)"; done
echo "$name-test: before: client-relay-a sees client-relay-b: $(peer client-relay-a client-relay-b)"

outage=$SECONDS
if [ "$mode" != silent ]; then
  docker stop "$(primary ps -q netbird-server)" >>"$log"
else
  primary pause >>"$log" 2>&1
fi
say "the outage begins"

declare -A last=()
# note KEY VALUE: say it if it has changed.
note() { [ "${last[$1]:-}" = "$2" ] || { last[$1]=$2; say "$1: $2"; }; }
idle_done='' restart_done=''
while [ $((SECONDS - outage)) -lt $((minutes * 60)) ]; do
  reach client-a client-busy && note "traffic on a direct connection" ok || note "traffic on a direct connection" FAILS
  reach client-relay-a client-relay-b && note "traffic over a relay" ok || note "traffic over a relay" FAILS
  note "quiet direct connection, seen by client-a" "$(peer client-a client-quiet)"
  if [ -z "$idle_done" ] && [ $((SECONDS - outage)) -ge 45 ]; then
    idle_done=1
    say "first contact with a device that was idle: $(reach_within 45 client-a client-idle)"
  fi
  if [ -z "$restart_done" ] && [ $((SECONDS - outage)) -ge 100 ]; then
    restart_done=1
    clients restart client-restarted >>"$log" 2>&1
    say "contact with a device that was restarted: $(reach_within 60 client-a client-restarted)"
    say "the restarted device reaches others: $(reach_within 20 client-restarted client-a)"
  fi
  sleep 10
done
say "contact with the quiet device: $(reach_within 45 client-a client-quiet)"

outage=$SECONDS
if [ "$mode" != silent ]; then primary up -d >>"$log" 2>&1; else primary unpause >>"$log" 2>&1; fi
say "the server is back"
for pair in "client-a client-busy" "client-relay-a client-relay-b" "client-a client-quiet" "client-a client-idle" "client-a client-restarted"; do
  read -r from to <<<"$pair"
  took=$(reach_within 240 "$from" "$to")
  say "$from reaches $to: $([ "$took" = no ] && echo no || echo yes)"
done
until all_managed; do [ $((SECONDS - outage)) -lt 400 ] || break; sleep 2; done
say "all devices connected to management: $(all_managed && echo yes || echo no)"
