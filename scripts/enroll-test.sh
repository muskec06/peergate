#!/usr/bin/env bash
# From the plan to a device that is reached: makes keys, sets up a gateway on
# Debian and one on Alpine with the script of peergate, and enrolls two notebooks.
# Both sites have the same LAN. Needs the lab (scripts/lab.sh up) with the
# example plan (scripts/plan-test.sh). At the end two gateways are taken back. The
# machines stay in the lab until "scripts/lab.sh down"; another run uses them again.
# Command output: /tmp/enroll-test.log.
set -euo pipefail
cd "$(dirname "$0")/.."

log=/tmp/enroll-test.log
lab=data/lab/lab.env
work=$PWD/data/enroll-test
plan=data/plan-test/plan # the example plan as scripts/plan-test.sh has left it in the lab
die() {
  echo "enroll-test: FAILED: $*" >&2
  echo "enroll-test: details in $log" >&2
  exit 1
}
step() { echo "enroll-test: ${SECONDS}s $*" | tee -a "$log"; }
dc() { docker compose --env-file "$lab" --profile clients --profile enroll -f deploy/lab/docker-compose.yml "$@"; }
. scripts/lib.sh

: >"$log"
grep -qs '^LAB_SETUP_KEY=' "$lab" || die "the lab is not up"
[ -d "$plan" ] || die "no plan; run scripts/plan-test.sh"
. "$lab"
API_TOKEN=$LAB_API_TOKEN
nb=$LAB_API_URL/api
export NB_PAT=$LAB_API_TOKEN NB_MANAGEMENT_URL=$LAB_API_URL
machines=(gateway-konya gateway-konya-new gateway-ankara)

umask 077
mkdir -p "$work"
go build -o "$work/peergate" ./cmd/peergate
pg() { "$work/peergate" "$@" 2>>"$log"; }
secrets=()
key() { # key KIND ID: sets k
  k=$(pg key "$1" --db "$work/peergate.db" "$2") || die "key for $1 $2"
  secrets+=("$k")
}

step "build and start the machines"
LAB_BUILD_NETWORK=${HTTPS_PROXY:+host} dc build "${machines[@]}" >>"$log" 2>&1 || die "build"
# serve-test.sh makes client-b a gateway of Konya, but it does not forward.
dc stop client-b >>"$log" 2>&1
trap 'dc start client-b >>"$log" 2>&1' EXIT
dc up -d "${machines[@]}" inverter-konya printer-ankara notebook-engineer notebook-admin >>"$log" 2>&1 || die "start"

# A machine that cannot reach GitHub itself, as behind the proxy here, gets the file.
tarball=
if [ -n "${HTTPS_PROXY:-}" ]; then
  tarball=$work/netbird-$LAB_NETBIRD_VERSION-$(uname -m).tar.gz
  arch=$(uname -m | sed 's/x86_64/amd64/; s/aarch64/arm64/')
  [ -s "$tarball" ] || curl -fsSL -o "$tarball" \
    "https://github.com/netbirdio/netbird/releases/download/v$LAB_NETBIRD_VERSION/netbird_${LAB_NETBIRD_VERSION}_linux_$arch.tar.gz" 2>>"$log" || die "download"
fi

script() { # script SITE MACHINE ACTION [KEY]
  dc exec -T -e NETBIRD_TARBALL="${tarball:+/root/netbird.tar.gz}" "$2" sh "/root/gateway-$1.sh" "$3" <<<"${4:-}"
}
bring() { # bring SITE MACHINE: the script, as a person would copy it there
  NB_MANAGEMENT_URL=http://netbird-server pg gateway script "$plan" "$1" >"$work/gateway-$1.sh" || die "script for $1"
  dc cp "$work/gateway-$1.sh" "$2:/root/" >>"$log" 2>&1
  [ -z "$tarball" ] || dc cp "$tarball" "$2:/root/netbird.tar.gz" >>"$log" 2>&1
}
booted() { dc exec -T "$1" sh -c 'systemctl is-system-running | grep -E "running|degraded" || rc-status -r | grep default'; }
bring konya gateway-konya & bring konya gateway-konya-new & bring ankara-site-2 gateway-ankara & wait
bring ankara-site-2 gateway-konya; bring konya gateway-ankara
docker run --rm -v "$work:/work:ro" koalaman/shellcheck:v0.11.0 /work/gateway-konya.sh >>"$log" 2>&1 || die "shellcheck"
for m in "${machines[@]}"; do wait_for 30 "$m" "$m to start" booted "$m"; done

step "refuse what cannot work"
! script konya gateway-ankara check >>"$log" 2>&1 || die "a machine without the LAN 192.168.20.0/24 passed the check"
fresh=false
if ! dc exec -T gateway-konya test -e /usr/local/bin/netbird; then fresh=true; fi
script konya gateway-konya check >>"$log" 2>&1 || die "check on gateway-konya"
if $fresh; then
  ! dc exec -T -e NETBIRD_TARBALL=/etc/hostname gateway-konya sh /root/gateway-konya.sh install </dev/null >>"$log" 2>&1 || die "a wrong file was installed"
  ! dc exec -T gateway-konya sh -c 'ls -d /usr/local/bin/netbird /etc/peergate-gateway /usr/local/sbin/peergate-gateway' >>"$log" 2>&1 || die "check or a refused file has changed something"
  dc exec -T gateway-konya sh -c 'echo 0 >/proc/sys/net/ipv4/ip_forward' # Docker turns it on; "remove" has to turn it off again
fi

step "set up both gateways"
key gateway konya && konya=$k
key gateway ankara-site-2 && ankara=$k
script konya gateway-konya install "$konya" >>"$log" 2>&1 & a=$!
script ankara-site-2 gateway-ankara install "$ankara" >>"$log" 2>&1 & b=$!
wait $a || die "gateway of Konya on Debian"
wait $b || die "gateway of Ankara on Alpine"

! script ankara-site-2 gateway-konya check >>"$log" 2>&1 || die "one machine became the gateway of two sites"

groups_of() { api GET "$nb/peers" | jq -c --arg h "$1" '[.[] | select(.hostname == $h and .connected) | .groups[].name | select(startswith("pg/"))]'; }
in_only() { [ "$(groups_of "$1")" = "[\"$2\"]" ]; }
only() { # only MACHINE GROUP: for one enrolled by an earlier run, because plan-test.sh changes the groups
  local id group
  id=$(api GET "$nb/peers" | jq -r --arg n "$1" '[.[] | select(.hostname == $n and .connected)][0].id')
  group=$(api GET "$nb/groups" | jq -c --arg n "$2" '[.[] | select(.name == $n)][0]')
  api PUT "$nb/groups/$(jq -r .id <<<"$group")" "$(jq -c --arg p "$id" '{name, peers: [$p]}' <<<"$group")" >>"$log"
}
$fresh || only gateway-konya pg/gateway/konya
wait_for 20 gateway-konya "gateway-konya to be in the group of its site only" in_only gateway-konya pg/gateway/konya
wait_for 20 gateway-ankara "gateway-ankara to be in the group of its site only" in_only gateway-ankara pg/gateway/ankara-site-2

step "enroll the notebooks"
join() { # join NOTEBOOK KEY
  dc exec -T "$1" sh -c 'umask 077; cat >/run/key; netbird up --management-url http://netbird-server --setup-key-file /run/key' <<<"$2" >>"$log" 2>&1
}
joined() { dc exec -T "$1" netbird status 2>&1 | grep -q '^Management: Connected'; }
if ! joined notebook-admin; then
  key role admins && revoked=$k
  id=$(pg key list | awk '/peergate role admins/ && $2 == "valid" {print $1; exit}')
  pg key revoke --db "$work/peergate.db" "$id" || die "revoke"
  ! join notebook-admin "$revoked" || die "a revoked key works"
fi
for person in "engineer engineers" "admin admins"; do
  read -r notebook role <<<"$person"
  if joined "notebook-$notebook"; then
    only "notebook-$notebook" "pg/role/$role"
    continue
  fi
  key role "$role"
  join "notebook-$notebook" "$k" || die "notebook-$notebook cannot join"
done
wait_for 20 notebook-engineer "notebook-engineer to be in the group of its role only" in_only notebook-engineer pg/role/engineers

fetch() { dc exec -T "$1" wget -qO- -T 3 "http://$2/" 2>>"$log"; }
answers() { [ "$(fetch "$@")" = "$3" ]; }
virtual() { awk '$1 == "192.168.10.0/24" {sub(/0\/24$/, "", $2); print $2}' "$work/gateway-$1.sh"; }
printer=$(virtual ankara-site-2)50 inverter=$(virtual konya)11
allowed() { # allowed SECONDS: what the plan allows
  wait_for "$1" client-a "the engineer to reach the inverter" answers notebook-engineer $inverter "inverter in Konya"
  wait_for "$1" client-a "the administrator to reach the inverter" answers notebook-admin $inverter "inverter in Konya"
  wait_for "$1" client-a "the administrator to reach the printer" answers notebook-admin $printer "printer in Ankara"
}
step "reach the devices"
allowed 60
answers notebook-admin $inverter:81 "inverter in Konya" || die "port 81 does not even answer the administrator"
! fetch notebook-engineer $inverter:81 >>"$log" || die "the engineer reaches port 81 of the inverter"
! fetch notebook-engineer $printer >>"$log" || die "the engineer reaches Ankara"

step "restart both gateways"
dc restart gateway-konya gateway-ankara >>"$log" 2>&1
allowed 60
script konya gateway-konya install >>"$log" 2>&1 || die "a second install, without a key"
script konya gateway-konya status | tee -a "$log" | grep -q "${inverter%11}0/24 leads to 192.168.10.0/24" || die "status"
allowed 20

step "replace the gateway of Konya"
dc stop gateway-konya >>"$log" 2>&1
if joined gateway-konya-new; then
  only gateway-konya-new pg/gateway/konya
else
  ! script konya gateway-konya-new install "$konya" >>"$log" 2>&1 || die "a used key works again"
  key gateway konya
  script konya gateway-konya-new install "$k" >>"$log" 2>&1 || die "the new gateway of Konya"
fi
allowed 60
dc start gateway-konya >>"$log" 2>&1

step "the console shows both sites as running"
# "degraded" is right as long as gateways of earlier tests are missing.
# With the reading access that serve-test.sh has made.
token=$PWD/data/serve-test/token console=http://127.0.0.1:18481
[ -s "$token" ] || die "no reading access; run scripts/serve-test.sh"
password=$(openssl rand -hex 16)
name=ayse$(date +%s)
pg user --db "$work/peergate.db" add "$name" viewer <<<"$password" >>"$log" || die "user add"
"$work/peergate" serve --db "$work/peergate.db" --listen "${console#http://}" --netbird-url "$LAB_API_URL" --netbird-token "$token" --interval 1s >>"$log" 2>&1 &
server=$!
trap 'kill "$server"; dc start client-b >>"$log" 2>&1' EXIT
wait_for 10 client-a "the console" curl -sf --noproxy '*' "$console/healthz"
session=$(curl -sS --noproxy '*' -D - -o /dev/null -H 'Content-Type: application/json' -d @- "$console/api/v1/login" \
  <<<"{\"name\":\"$name\",\"password\":\"$password\"}" | sed -n 's/^Set-Cookie: \(__Host-peergate=[^;]*\).*/\1/p')
up() {
  curl -sSf --noproxy '*' -H @- "$console/api/v1/sites" <<<"Cookie: $session" | tee -a "$log" |
    jq -e '[.. | objects | select(.id? == "konya" or .id? == "ankara-site-2") | .state] | length == 2 and all(. == "up" or . == "degraded")'
}
wait_for 30 client-a "both sites to be shown as running" up

step "take gateways back"
enrolled_ids() { api GET "$nb/peers" | jq -c --arg h "$1" '[.[] | select(.hostname == $h) | .id] | sort'; }
traces() { # traces MACHINE: what is left of a gateway
  dc exec -T "$1" sh -c 'ls -d /usr/local/bin/netbird /usr/local/sbin/peergate-gateway /etc/peergate-gateway /run/netns/pg-nat \
      /etc/systemd/system/netbird.service /etc/systemd/system/peergate-gateway.service /etc/init.d/netbird /etc/init.d/peergate-gateway 2>/dev/null
    find /etc/systemd/system/multi-user.target.wants /etc/runlevels/default -name "*netbird*" -o -name "peergate*" 2>/dev/null
    ip -o link show | grep -E "pg-nat|wt0"
    ip route show | grep -E "169.254.77|wt0"
    iptables-save | grep -E "pg-nat|169.254.77|wt0"
    :'
}
take_back() { # take_back SITE MACHINE
  local before after left
  [ -n "$(traces "$2")" ] || die "nothing is seen of the gateway on $2, so its removal proves nothing"
  before=$(enrolled_ids "$2")
  script "$1" "$2" remove >>"$log" 2>&1 || die "remove on $2"
  left=$(traces "$2")
  [ -z "$left" ] || die "left on $2 after remove: $left"
  after=$(enrolled_ids "$2")
  [ "$(jq length <<<"$after")" = $(($(jq length <<<"$before") - 1)) ] || die "$2 is still in NetBird"
  ! script "$1" "$2" remove >>"$log" 2>&1 || die "a second remove on $2 finds something"
}
joined gateway-konya || wait_for 30 gateway-konya "gateway-konya to be back" joined gateway-konya
take_back konya gateway-konya
take_back ankara-site-2 gateway-ankara
[ "$(dc exec -T gateway-konya cat /proc/sys/net/ipv4/ip_forward)" = 0 ] || die "forwarding is not as it was before install"
wait_for 20 client-a "the engineer to reach the inverter over the other gateway" answers notebook-engineer $inverter "inverter in Konya"

for s in "${secrets[@]}"; do
  ! grep -rqaF -- "$s" "$log" "$work/peergate.db"* || die "a key is in the log or in the database"
done
dc start client-b >>"$log" 2>&1
wait_for 60 client-a "client-a to reach client-b again" client_connected client-a
echo "enroll-test: passed in ${SECONDS}s"
