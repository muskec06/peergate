# shellcheck shell=bash
# A primary and a standby on this machine, each on an address of its own. Shared
# by scripts/failover-test.sh and scripts/outage-test.sh, which set: name (of the
# test; also names its log and containers), clients_file (Compose file) and
# subnet (first two bytes of the servers' networks, different for each test).
log=/tmp/$name-test.log
work=$PWD/data/$name-test
domain=netbird.test
relay1=relay1.netbird.test
relay2=relay2.netbird.test
url=https://$domain
. internal/deploy/versions.env

deployment() { docker compose -p "peergate-$name-${1%/server}" --project-directory "$work/$1" "${@:2}"; }
primary() { deployment primary "$@"; }
standby() { deployment standby "$@"; }
clients() {
  NETBIRD_VERSION=$NETBIRD_VERSION TEST_DOMAIN=$domain TEST_WORK=$work SETUP_KEY=${SETUP_KEY:-} \
    docker compose -p "peergate-$name-clients" -f "$clients_file" "$@"
}
active=primary # the server that runs NetBird
# For wait_for and client_connected in lib.sh.
dc() { if [[ " $* " == *" client-"* ]]; then clients "$@"; else deployment "$active" "$@"; fi; }

step() { echo "$name-test: $*"; echo "== $*" >>"$log"; }
die() {
  echo "$name-test: FAILED: $*" >&2
  { clients logs --no-color --tail 15; primary logs --no-color --tail 15; standby logs --no-color --tail 15; } >>"$log" 2>&1 || true
  echo "$name-test: details in $log" >&2
  exit 1
}
. scripts/lib.sh

cleanup() {
  {
    [ ! -f "$work/hosts" ] || clients down -v
    docker rm -f "peergate-$name-ssh"
    for s in primary standby r{1..5}/server; do # the last ones: fault-test.sh
      [ ! -f "$work/$s/docker-compose.yml" ] || deployment "$s" --profile active down -v
    done
    docker network rm "peergate-$name-net1" "peergate-$name-net2"
    # What a failed fault-test.sh has left: temporary databases of runs in its directory.
    [ "$name" != fault ] || docker ps -a --filter label=peergate.verify --format '{{.ID}} {{.Label "peergate.verify"}}' |
      awk -v dir="$work/" 'index($2, dir) == 1 {print $1}' | xargs -r docker rm -fv
    [ "$name" != fault ] || for i in {1..5}; do docker network rm "peergate-fault-r${i}_edge" "peergate-fault-r${i}_db"; done
  } >>"$log" 2>&1 || true
  # The containers that play the servers write as root.
  rm -rf "$work"
}

# localize SERVER ADDRESS SUBNET: a rendered deployment expects a machine of its
# own. Bind it to one address and give it its own network, nothing else.
localize() {
  local dir=$work/$1
  sed -i -E "s/- \"(80:80|443:443|3478:3478\/udp)\"/- \"$2:\1\"/; s/127\.0\.0\.1:19090/$2:19090/; s/172\.30\.0\./$3./" "$dir/docker-compose.yml"
  sed -i "s/172\.30\.0\./$3./" "$dir/config.yaml"
  [ "$(grep -c "\"$2:" "$dir/docker-compose.yml")" = 4 ] || die "could not bind $1 to one address"
}

# write_hosts ADDRESS: where $domain leads; the relays never move. Written in
# place, because the file is mounted into the containers.
write_hosts() {
  printf '127.0.0.1 localhost\n%s %s\n%s %s\n%s %s\n' "$1" "$domain" "$ip1" "$relay1" "$ip2" "$relay2" >"$work/hosts"
  CURL_OPTS=(--cacert "$work/ca.pem" --resolve "$domain:443:$1")
}

peer_ids() { api GET "$url/api/peers" | jq -c 'map([.id, .ip]) | sort'; }

# Asks the clients: after a restore the server still believes what the backup says.
managed() {
  for c in client-a client-b; do
    clients exec -T "$c" netbird status --json | jq -e '.management.connected and .signal.connected' || return 1
  done
}

# prepare: render both servers and choose their addresses.
prepare() {
  : >"$log"
  for tool in docker curl jq openssl go; do
    command -v "$tool" >/dev/null || die "$tool is required"
  done
  docker info >>"$log" 2>&1 || die "the Docker daemon is not reachable"
  cleanup # leftovers of an interrupted run
  trap cleanup EXIT
  mkdir -p "$work"
  # The gateway of a Docker network is an address of this machine. With a range
  # of our own, because Docker may choose the one that localize replaces.
  for i in 1 2; do docker network create --subnet "$subnet.1$i.0/24" "peergate-$name-net$i" >>"$log" || die "could not create a network"; done
  gateway() { docker network inspect "$1" --format '{{(index .IPAM.Config 0).Gateway}}'; }
  ip1=$(gateway "peergate-$name-net1")
  ip2=$(gateway "peergate-$name-net2")

  step "render both servers"
  CGO_ENABLED=0 go build -o "$work/peergate" ./cmd/peergate
  make_ca
  for s in primary standby; do
    args=(--role "$s" --domain "$domain" --relays "$relay1,$relay2" --tls files --out "$work/$s")
    [ "$s" = primary ] || args+=(--secrets "$work/primary/.env")
    "$work/peergate" init "${args[@]}" >>"$log" || die "init of the $s"
    make_certificate "$work/$s/certs" "$domain" "$([ "$s" = primary ] && echo "$relay1" || echo "$relay2")"
  done
  localize primary "$ip1" "$subnet.1"
  localize standby "$ip2" "$subnet.2"
  write_hosts "$ip1"
}

# start_servers: both run, the first admin and a setup key exist.
start_servers() {
  step "start both servers"
  standby up -d >>"$log" 2>&1 &
  standby_up=$!
  NB_SETUP_PAT_ENABLED=true primary up -d >>"$log" 2>&1 || die "the primary did not start"
  wait "$standby_up" || die "the standby did not start"
  running=$(standby ps -a --services | sort | xargs)
  [ "$running" = "postgres relay traefik" ] || die "the standby runs: $running"
  wait_for 90 netbird-server "the API over HTTPS" api GET "$url/api/instance"
  bootstrap "$url"
  primary up -d >>"$log" 2>&1 || die "the primary did not restart"
  wait_for 90 netbird-server "the API after setup" api GET "$url/api/groups"
}
