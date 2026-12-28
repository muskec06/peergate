#!/usr/bin/env bash
# Upgrades a deployment with data and connected clients from the NetBird version
# before to the one in versions.env, and goes back with the backup. The servers
# are containers with Docker inside, so everything is done as on a real server.
# Command output: /tmp/upgrade-test.log. It removes nothing: at the end it stops
# its containers and says how to remove them.
set -euo pipefail
cd "$(dirname "$0")/.."

# The version before and the digests of its images. Change them together with
# versions.env.
old_version=0.85.2
old_server=sha256:b23f76820c34ca604f2c940096dacae626b0a5237d02ede671eac1789a6ab736
old_relay=sha256:c10728680e58e79ca57bfb3d9f30dd1995221c5d18c23e787813b7f9959eba29

log=/tmp/upgrade-test.log
domain=netbird.test
url=https://$domain
. internal/deploy/versions.env
mkdir -p data/upgrade-test
work=$(mktemp -d "$PWD/data/upgrade-test/XXXXXX")
project=peergate-upgrade-$(basename "$work" | tr '[:upper:]' '[:lower:]')

# One of its own for each run: what is left of earlier runs must not use up the
# addresses that Docker gives out, or take those of a real deployment.
export TEST_SUBNET=10.225.$((RANDOM % 256)).0/24

dc() {
  TEST_WORK=$work TEST_DOMAIN=$domain OLD_VERSION=$old_version NEW_VERSION=$NETBIRD_VERSION SETUP_KEY=${SETUP_KEY:-} \
    docker compose -p "$project" -f deploy/upgrade-test/machines.yml --profile clients "$@"
}
step() { echo "upgrade-test: $*"; echo "== $*" >>"$log"; }
die() {
  echo "upgrade-test: FAILED: $*" >&2
  { dc logs --no-color --tail 15 client-a client-b; on "$active" docker logs --tail 30 peergate-netbird-server-1; } >>"$log" 2>&1 || true
  echo "upgrade-test: details in $log" >&2
  exit 1
}
. scripts/lib.sh
finish() {
  dc stop -t 2 >>"$log" 2>&1 || true
  echo "upgrade-test: stopped; to remove its containers: docker rm -fv \$(docker ps -aq --filter label=com.docker.compose.project=$project)"
}

active=server
on() { dc exec -T "$@"; } # on SERVER COMMAND...
# lead SERVER: the domain leads there from now on, as after a change of the DNS record.
lead() {
  active=$1
  local ip
  ip=$(docker inspect --format '{{range .NetworkSettings.Networks}}{{.IPAddress}}{{end}}' "$(dc ps -q "$1")")
  printf '127.0.0.1 localhost\n%s %s\n' "$ip" "$domain" >"$work/hosts"
  CURL_OPTS=(--cacert "$work/ca.pem" --resolve "$domain:443:$ip")
}
peer_ids() { api GET "$url/api/peers" | jq -c 'map([.id, .ip]) | sort'; }
managed() {
  for c in client-a client-b; do
    dc exec -T "$c" netbird status --json | jq -e '.management.connected and .signal.connected' || return 1
  done
}
wait_clients() {
  wait_for 90 client-a "both clients to be connected to management" managed
  for c in client-a client-b; do wait_for 60 "$c" "$c to reach the other client" client_connected "$c"; done
}
runs() { on "$active" docker ps --format '{{.Image}}' | grep -q "netbird-server:$1"; }

: >"$log"
for tool in docker curl jq openssl go; do
  command -v "$tool" >/dev/null || die "$tool is required"
done

step "build peergate, and one with NetBird $old_version"
make_ca
make_certificate "$work" "$domain"
sed "s/^NETBIRD_VERSION=.*/NETBIRD_VERSION=$old_version/" internal/deploy/versions.env >"$work/versions.env"
{
  cat internal/deploy/images.txt
  echo "netbirdio/netbird-server:$old_version@$old_server"
  echo "netbirdio/relay:$old_version@$old_relay"
} >"$work/images.txt"
jq -n --arg d "$PWD/internal/deploy" --arg w "$work" \
  '{Replace: {($d + "/versions.env"): ($w + "/versions.env"), ($d + "/images.txt"): ($w + "/images.txt")}}' >"$work/overlay.json"
export CGO_ENABLED=0
go build -overlay "$work/overlay.json" -o "$work/peergate-old" ./cmd/peergate &
go build -o "$work/peergate" ./cmd/peergate
wait $! || die "the old peergate"

step "start two servers"
trap finish EXIT
: >"$work/hosts"
dc up -d server spare >>"$log" 2>&1 || die "the servers did not start"
lead server
for s in server spare; do wait_for 60 "$s" "Docker on the $s" on "$s" docker info; done
# Saves downloads where the images here still have their digests.
if docker info --format '{{.DriverStatus}}' | grep -q containerd; then
  common=("traefik:$TRAEFIK_VERSION" "postgres:$POSTGRES_VERSION" "netbirdio/dashboard:$DASHBOARD_VERSION" "netbirdio/netbird-server:$old_version")
  for i in "${common[@]}" "netbirdio/netbird-server:$NETBIRD_VERSION"; do
    docker image inspect "$i" >/dev/null 2>&1 || docker pull -q "$i" >>"$log" 2>&1 || die "pull $i"
  done
  docker save "${common[@]}" "netbirdio/netbird-server:$NETBIRD_VERSION" -o "$work/images.tar"
  for s in server spare; do on "$s" docker load -qi /work/images.tar >>"$log" 2>&1 & done
  wait
fi

step "install NetBird $old_version and connect two clients, $old_version and $NETBIRD_VERSION"
on server /work/peergate-old init --role primary --domain "$domain" --tls files --out /opt/peergate >>"$log" || die "init"
on server sh -c 'cp /work/fullchain.pem /work/privkey.pem /opt/peergate/certs/' || die "certificate"
on server env NB_SETUP_PAT_ENABLED=true /work/peergate-old start --dir /opt/peergate >>"$log" 2>&1 || die "start"
wait_for 90 server "the API" api GET "$url/api/instance"
bootstrap "$url"
on server /work/peergate-old start --dir /opt/peergate >>"$log" 2>&1 || die "the second start"
wait_for 90 server "the API after setup" api GET "$url/api/groups"
runs "$old_version" || die "the server does not run $old_version"
dc up -d client-a client-b >>"$log" 2>&1 || die "the clients did not start"
wait_clients
peers=$(peer_ids)
[ "$(jq length <<<"$peers")" = 2 ] || die "peers: $peers"

step "upgrade"
on server /work/peergate-old backup keygen --out /work/backup.key >"$work/keygen.txt" || die "keygen"
recipient=$(grep -o 'age1[a-z0-9]*' "$work/keygen.txt")
upgrade() { on server /work/peergate upgrade --dir /opt/peergate "$@" 2>&1 | tee -a "$log"; }
! upgrade --confirm >/dev/null || die "an upgrade without a backup"
on server /work/peergate-old backup --dir /opt/peergate --out /work/before --recipient "$recipient" >>"$log" 2>&1 || die "backup"
upgrade | grep -q "netbird-server *$old_version -> $NETBIRD_VERSION" || die "the upgrade is not shown"
runs "$old_version" || die "showing the upgrade changed the server"
upgrade --confirm >/dev/null || die "the upgrade"
began=$SECONDS
on server /work/peergate start --dir /opt/peergate >>"$log" 2>&1 || die "start after the upgrade"
wait_for 90 server "the API after the upgrade" api GET "$url/api/groups"
echo "upgrade-test:   API answers after $((SECONDS - began))s"
runs "$NETBIRD_VERSION" || die "the server does not run $NETBIRD_VERSION"
wait_clients
echo "upgrade-test:   clients back after $((SECONDS - began))s"
[ "$(peer_ids)" = "$peers" ] || die "the peers changed"
upgrade | grep -q 'up to date' || die "a second upgrade would change something"

step "go back to $old_version on an empty server"
on server /work/peergate backup --dir /opt/peergate --out /work/after --recipient "$recipient" >>"$log" 2>&1 || die "backup after the upgrade"
restore() { on spare sh -c '/work/peergate-old restore --key /work/backup.key --out /opt/peergate --file "$(ls /work/'"$1"'/*.age)"' 2>&1 | tee -a "$log"; }
{ restore after || true; } | grep -q "is from NetBird $NETBIRD_VERSION" || die "an old peergate took the data of a newer NetBird"
began=$SECONDS
on server /work/peergate stop --dir /opt/peergate >>"$log" 2>&1 || die "stop"
restore before >/dev/null || die "restore"
lead spare
on spare /work/peergate-old start --dir /opt/peergate >>"$log" 2>&1 || die "start after the restore"
wait_for 90 spare "the API after the restore" api GET "$url/api/groups"
echo "upgrade-test:   API answers after $((SECONDS - began))s"
runs "$old_version" || die "the restored server does not run $old_version"
wait_clients
echo "upgrade-test:   clients back after $((SECONDS - began))s"
[ "$(peer_ids)" = "$peers" ] || die "the peers changed"

echo "upgrade-test: passed in ${SECONDS}s"
