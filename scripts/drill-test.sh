#!/usr/bin/env bash
# The fourth step of the pilot without real servers: the failover drill of docs/emergencies.md
# and docs/deploy/failover.md, with a site, a notebook and a phone that find the servers by
# DNS. The primary loses its power, a person takes over from the own computer and changes
# the record; the old primary comes back; then the change back on purpose. Prints the times
# (scripts/server-lib.sh). Command output: /tmp/drill-test.log.
#   scripts/drill-test.sh          the clients keep the address of the server for 30 seconds
#   scripts/drill-test.sh 300s     5 minutes, as real ones do, and one has a careless name server: for the
#                                  numbers in docs/deploy/failover.md, about 20 minutes, not in CI
set -euo pipefail
cd "$(dirname "$0")/.."
name=drill-test
MAIL_PASSWORD=$(openssl rand -hex 16)
export MAIL_PASSWORD
CACHE_TTL=${1:-30s} # NB_MGMT_CACHE_TTL of the client, which NetBird has for tests
export CACHE_TTL
[ $# = 0 ] || CARELESS=yes # the phone asks a name server that keeps addresses longer than it should
. scripts/server-lib.sh
[ -d internal/web/dist/assets ] || die "build the console first: cd web && npm run build"

step "two servers, a site and a home"
prepare_site
machines server standby computer mail router-site router-home gateway inverter camera printer
admin_ssh server standby
pair
console
login
dc exec -T gateway sh -c "mkdir -p /etc/systemd/system/netbird.service.d && printf '[Service]\nEnvironment=NB_MGMT_CACHE_TTL=$CACHE_TTL\n' >/etc/systemd/system/netbird.service.d/test.conf"
first_site

step "a notebook at home and a phone"
dc up -d notebook phone >>"$log" 2>&1 || die "the clients"
join notebook engineers
join phone admins
address() { dc exec -T "$1" ip -4 -o addr show wt0 2>>"$log" | awk '{sub("/.*", "", $4); print $4}'; }
wait_for 60 notebook "the notebook to reach the inverter" answers notebook 10.200.1.11 "the inverter"
wait_for 60 phone "the phone to reach the inverter" answers phone 10.200.1.11 "the inverter"
# shellcheck disable=SC2034 # used by limits
phone=$(address phone) site=$(address gateway) notebook=$(address notebook)
default false
limits "before the drill"
page() { (cd web && node e2e/standby.mjs http://localhost:8480 ayse <<<"$password") >>"$log" 2>&1; }
peers() { api GET $url/api/peers | jq -c '[.[] | [.hostname, .ip]] | sort'; }
before=$(peers)

step "before the drill: a fresh backup on the standby, and a green page"
service peergate-backup
at standby service peergate-pull
[ "$(at standby copies)" = "$(copies)" ] || die "the standby does not have the newest backup"
page || die "the page Backups is not green"
# As docs/deploy/failover.md says, the console waits on the standby, too.
from() { computer "${ssh[@]}" "root@$1.pilot.test" "${@:2}"; } # from RELAY COMMAND...: a person at the own computer
for f in netbird-token alerts.yaml smtp-password; do from relay1 cat /etc/peergate/$f | computer "${ssh[@]}" root@relay2.pilot.test "umask 077; cat >/etc/peergate/$f"; done
at standby on peergate user add ayse operator <<<"$password" >>"$log" 2>&1 || die "the user of the console on the standby"
at standby option PEERGATE_SERVE "$(on sed -n 's/^PEERGATE_SERVE=//p' /etc/peergate/options)"


# watch FILE: every second, whether the notebook reaches the inverter.
watch() { while kill -0 $$ 2>/dev/null; do if answers notebook 10.200.1.11 "the inverter"; then echo "$SECONDS ok"; else echo "$SECONDS no"; fi; sleep 1; done >"$1"; }
gap() { awk '$2 == "ok" {last = $1; next} {if ($1 - last > max) max = $1 - last} END {print max + 0}' "$1"; } # the longest time without an answer
connected() { api GET $url/api/peers | jq -e --arg h "$1" --arg t "$2" '.[] | select(.hostname == $h) | .connected and .last_seen > $t'; }
failover() { computer "${ssh[@]}" "root@$1.pilot.test" peergate failover --dir /opt/peergate --backups /var/backups/peergate "${@:2}" >"$work/said" 2>&1; }
# take_over RELAY ADDRESS [DEVICE]: steps 2 to 5 of docs/deploy/failover.md, with the time
# since "began". The client of DEVICE is started again after the change of the record.
take_over() {
  local d since jobs=()
  failover "$1" && grep -q 'Nothing was changed' "$work/said" || die "the look: $(cat "$work/said")"
  since=$(date -u +%FT%TZ)
  failover "$1" --key /dev/stdin --confirm $domain <"$work/backup.key" || die "the failover: $(tail -3 "$work/said")"
  cat "$work/said" >>"$log"
  grep -q 'This server is active: 3 peers' "$work/said" && ! grep -q WARNING "$work/said" || die "the failover: $(cat "$work/said")"
  grep -qF "$domain -> $2" "$work/said" || die "the change of the DNS record is not shown"
  # shellcheck disable=SC2034 # used by lib.sh
  CURL_OPTS=(--cacert "$work/root.crt" --resolve "$domain:443:$2")
  echo "{\"$domain\": \"$2\"}" >"$work/dns.new" && mv "$work/dns.new" "$work/dns.json" # the person, at Cloudflare
  tell "$((SECONDS - began))s: the API answers on the new server, the DNS record is changed"
  [ -z "${3:-}" ] || dc exec -T "$3" sh -c 'netbird down; netbird up' >>"$log" 2>&1 || die "the client of the $3 does not start again"
  for d in gateway notebook phone; do
    (wait_for 600 "$d" "the $d to come back" connected "$d" "$since"; tell "$((SECONDS - began))s: the $d is back") & jobs+=($!)
  done
  for d in "${jobs[@]}"; do wait "$d" || die "not all devices are back"; done
  limits "on the new server"
  [ "$(peers)" = "$before" ] || die "the devices are others than before"
  check
}
# The console and the alerts go with NetBird.
console_on() { # console_on SERVER RELAY
  at "$1" on systemctl enable --now peergate-serve >>"$log" 2>&1 || die "the console on the $1"
  at "$1" tunnel "$2"
  (cd web && node e2e/watch-site.mjs http://localhost:8480 ayse izmir Up <<<"$password") >>"$log" 2>&1 || die "the console on the $1 does not show the site"
}

step "the primary loses its power"
dc exec -T notebook netbird status -d | grep -A6 '^ gateway' | grep 'Connection type' | tee -a "$log"
watch "$work/watch1" & watcher=$!
sleep 3
began=$SECONDS
dc kill server >>"$log" 2>&1
sleep 5 # a person needs longer to notice and to decide
host=standby
take_over relay2 1.2.0.20
kill $watcher
tell "the notebook was without the inverter for $(gap "$work/watch1")s"
console_on standby relay2
api POST "$url/api/groups" '{"name":"made on the standby"}' >>"$log" || die "no change is possible on the standby"

step "the old primary comes back and stays passive"
dc start server >>"$log" 2>&1 || die "the start of the old primary"
wait_for 60 server "Docker on the old primary" at server on docker info
stepped_back() { at server on journalctl -u peergate-start --no-pager | grep 'passive from now on'; }
wait_for 90 server "the old primary to step back" stepped_back
! at server netbird_runs || die "NetBird runs on both servers"
at server on systemctl disable --now peergate-serve >>"$log" 2>&1
service peergate-backup
at server service peergate-pull
[ "$(at server on sh -c 'ls /var/backups/peergate | tail -1')" = "$(on sh -c 'ls /var/backups/peergate/ | grep age$ | tail -1')" ] || die "the old primary does not copy the backups"
on systemctl restart peergate-serve # it looks at the other server at its start, then every minute
wait_for 60 server "the standby to look ready again" page

step "back to the primary, on purpose"
watch "$work/watch2" & watcher=$!
sleep 3
began=$SECONDS
from relay2 peergate stop --dir /opt/peergate >>"$log" 2>&1 || die "stop"
from relay2 peergate backup --dir /opt/peergate --out /var/backups/peergate --recipient "$(grep -o 'age1[a-z0-9]*' "$work/keygen.txt")" >>"$log" 2>&1 || die "the last backup"
from relay1 systemctl start peergate-pull >>"$log" 2>&1 || die "the copy of the last backup"
host=server
take_over relay1 1.2.0.10 notebook
kill $watcher
tell "the notebook was without the inverter for $(gap "$work/watch2")s"
api GET "$url/api/groups" | jq -e 'any(.name == "made on the standby")' >>"$log" || die "the change made on the standby is lost"
at standby on systemctl disable --now peergate-serve >>"$log" 2>&1
console_on server relay1
service peergate-backup
at standby service peergate-pull
on systemctl restart peergate-serve
wait_for 60 server "the page Backups to be green" page
! at standby netbird_runs || die "NetBird runs on both servers"
! grep -rqF -e "$API_TOKEN" -e "$DNS_TOKEN" -e "$DNS_TOKEN2" -e "$password" -e "$MAIL_PASSWORD" "$log" "$work/mail" || die "a secret is in the log or in a mail"
echo "$name: passed in ${SECONDS}s"
