#!/usr/bin/env bash
# The last step of the pilot without real sites: docs/deploy/rollout.md with groups of 5,
# 20 and 100 devices, all of them official clients. After each group the list of that page;
# then a lost device, a restore while everybody is connected, and one group taken back.
# Needs about 4 GB of memory. Command output: /tmp/rollout-test.log.
set -euo pipefail
cd "$(dirname "$0")/.."
name=rollout-test
MAIL_PASSWORD=$(openssl rand -hex 16)
export MAIL_PASSWORD
. scripts/server-lib.sh
[ -d internal/web/dist/assets ] || die "build the console first: cd web && npm run build"

step "two servers and the first site"
prepare_site
machines server standby computer mail router-site router-home gateway inverter camera crowd
admin_ssh server standby
pair
console
login
first_site

address() { dc exec -T "$1" ip -4 -o addr show wt0 2>>"$log" | awk '{sub("/.*", "", $4); print $4}'; }
now_ms() { date +%s%3N; }
seconds() { echo "$((($(now_ms) - $1) / 1000)).$((($(now_ms) - $1) / 100 % 10)) s"; }
# apply: the plan as it is in $work/my-plan; sets took.
apply() {
  local code start
  owner peergate plan check my-plan || die "plan check: $(tail -3 "$work/said")"
  start=$(now_ms)
  owner peergate plan apply --state my-plan-state my-plan || true
  code=$(sed -n 's/.*--confirm \([0-9a-f]*\).*/\1/p' "$work/said")
  [ -n "$code" ] || die "the first look: $(tail -3 "$work/said")"
  cp "$work/said" "$work/changes.txt"
  owner peergate plan apply --state my-plan-state --confirm "$code" my-plan || die "apply: $(tail -3 "$work/said")"
  took=$(seconds "$start")
}
# sites FROM TO: into the plan. All have the same LAN.
sites() {
  local i
  for i in $(seq "$1" "$2"); do
    printf 'name: Plant %d\ntags: [%s]\nlans:\n  plant:\n    cidr: 192.168.1.0/24\n    virtual: 10.200.%d.0/24\n    devices: {inverter: 192.168.1.11}\n' \
      "$i" "$( ((i % 2)) && echo solar || echo wind)" "$i" >"$work/my-plan/sites/plant-$i.yaml"
  done
}
# crowd NAME FROM TO KEY-ARGUMENTS...: that many devices with one key.
crowd() { as_owner peergate key "${@:4}" 2>>"$log" | dc exec -T crowd sh /crowd.sh "$1" "$2" "$3" >>"$log" 2>&1 || die "devices $1 $2 to $3"; }
gateways() { local i; for i in $(seq "$1" "$2"); do crowd plant "$i" "$i" gateway "plant-$i"; done; }
count() { ask "devices?state=$1&limit=1" | jq .total; }
all_there() { [ "$(count connected)" = "$1" ] && [ "$(count missing)" = 0 ]; }
no_site() { [ "$(ask "sites?state=$1&limit=1" | jq .total)" = 0 ]; }
nothing_open() { [ "$(ask health | jq '.open | length')" = 0 ]; }
used() { # processor time in ms and memory in MB of the whole server
  curl -sS --unix-socket /var/run/docker.sock "http://docker/containers/$(dc ps -q server)/stats?stream=false&one-shot=true" |
    jq -r '"\(.cpu_stats.cpu_usage.total_usage / 1e6 | floor) \((.memory_stats.usage - (.memory_stats.stats.total_inactive_file // .memory_stats.stats.inactive_file // 0)) / 1048576 | floor)"'
}
# look WHEN DEVICES: the list of docs/deploy/rollout.md after a group.
look() {
  local a b mem start
  start=$(now_ms)
  wait_for 120 server "all $2 devices in the console ($1)" all_there "$2"
  tell "$1: all $2 devices are connected after $(seconds "$start")"
  for state in down degraded empty; do no_site $state || die "a site is $state ($1)"; done
  wait_for 30 server "no open problem ($1): $(ask health | jq -c '[.open[].code]')" nothing_open
  owner peergate plan diff my-plan || die "the plan and NetBird differ ($1): $(tail -3 "$work/said")"
  limits "$1"
  read -r a _ < <(used)
  sleep 10
  read -r b mem < <(used)
  tell "$1: the server uses $(((b - a) / 100)) % of a processor and $mem MB"
}

step "group 1: 5 devices"
dc up -d notebook phone >>"$log" 2>&1 || die "the clients"
join notebook engineers
join phone admins
crowd engineer 1 2 role --uses 2 engineers
wait_for 60 notebook "the notebook to reach the inverter" answers notebook 10.200.1.11 "the inverter"
# shellcheck disable=SC2034 # used by limits
phone=$(address phone) site=$(address gateway) notebook=$(address notebook)
default false
look "group 1" 5

step "group 2: 20 devices"
sites 2 5
apply
tell "plan apply with 5 sites: $took"
wait_for 20 server "the console to know the new sites" closed no_site empty
nothing_open || die "a site without a gateway is an alert"
gateways 2 5
crowd engineer 3 18 role --uses 16 engineers
look "group 2" 25

step "group 3: 100 devices"
sites 6 25
apply
tell "plan apply with 25 sites: $took"
gateways 6 25
crowd reader 1 20 role --uses 20 monitoring
crowd engineer 19 78 role --uses 60 engineers
look "group 3" 125

step "a lost device"
service peergate-backup
lost=$(ask "devices?q=notebook&limit=1" | jq -r '.items[0].id')
start=$(now_ms)
api DELETE "$url/api/peers/$lost" >>"$log" || die "delete the device" # a person does it in the dashboard
wait_for 20 notebook "the lost device to be cut off" closed answers notebook 10.200.1.11 "the inverter"
tell "the lost device is cut off after $(seconds "$start")"
dc exec -T notebook sh -c 'netbird down; timeout 10 netbird up' >>"$log" 2>&1 || true
closed answers notebook 10.200.1.11 "the inverter" || die "the lost device came back by itself"

step "a restore, with 124 devices connected"
start=$(now_ms)
# shellcheck disable=SC2016 # for the shell there
computer "${ssh[@]}" root@relay1.pilot.test 'peergate restore --file "$(ls -t /var/backups/peergate/*.age | head -1)" --key /dev/stdin --out /opt/peergate --replace '$domain \
  <"$work/backup.key" >>"$log" 2>&1 || die "the restore"
adapt
on peergate start --dir /opt/peergate >>"$log" 2>&1 || die "start after the restore"
wait_for 90 server "the API after the restore" api GET "$url/api/groups"
tell "the API answers $(seconds "$start") after the begin of the restore"
back() { [ "$(count connected)" -ge 124 ]; }
wait_for 180 server "the devices after the restore" back
tell "124 devices are back after $(seconds "$start")"
# The backup is older than the deletion, so NetBird knows the lost device again.
known() { [ "$(ask 'devices?q=notebook&limit=1' | jq .total)" = 1 ]; }
wait_for 60 server "the lost device to be known again" known
dc exec -T notebook timeout 20 netbird up >>"$log" 2>&1 || true
for _ in $(seq 5); do ! answers notebook 10.200.1.11 "the inverter" || break; done
if answers notebook 10.200.1.11 "the inverter"; then tell "the lost device can use the network again"; else tell "the lost device is in the list again, but not connected"; fi
lost=$(ask "devices?q=notebook&limit=1" | jq -r '.items[0].id')
api DELETE "$url/api/peers/$lost" >>"$log" || die "delete the device again"
wait_for 60 server "124 devices without the lost one" all_there 124

step "group 3 is taken back"
as_owner peergate key gateway plant-6 >/dev/null 2>>"$log" || die "a key that nobody used"
for id in $(api GET $url/api/setup-keys | jq -r '.[] | select(.valid and (.auto_groups | length > 0)) | .id'); do
  owner peergate key revoke "$id" || die "revoke: $(cat "$work/said")"
done
start=$(now_ms)
api GET $url/api/peers | jq -r '.[] | select(.name | test("^(reader-[0-9]+|plant-([6-9]|[12][0-9])|engineer-(19|[2-7][0-9]))$")) | .id' >"$work/group3"
[ "$(wc -l <"$work/group3")" = 100 ] || die "group 3 has $(wc -l <"$work/group3") devices"
while read -r id; do api DELETE "$url/api/peers/$id" >>"$log" || die "delete a device"; done <"$work/group3"
for i in $(seq 6 25); do mv "$work/my-plan/sites/plant-$i.yaml" "$work/old/"; done
apply
tell "group 3 is gone after $(seconds "$start")"
wait_for 60 server "24 devices" all_there 24
owner peergate plan diff my-plan || die "something of group 3 is left in NetBird: $(tail -3 "$work/said")"
five_sites() { [ "$(ask 'sites?limit=1' | jq .total)" = 5 ]; }
wait_for 20 server "the console to forget the sites of group 3" five_sites
wait_for 60 phone "the phone to reach the inverter" answers phone 10.200.1.11 "the inverter"
wait_for 60 server "no open problem" nothing_open
sleep 5
all_there 24 || die "devices of group 3 come back"

for secret in "$password" "$API_TOKEN" "$MAIL_PASSWORD" "$(grep AGE "$work/backup.key")"; do
  ! grep -qF -e "$secret" "$log" || die "a secret is in the log"
done
echo "$name: passed in ${SECONDS}s"
