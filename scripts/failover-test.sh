#!/usr/bin/env bash
# Runs a primary and a standby on this machine, each on an address of its own,
# and tests what has to survive the loss of the primary: the relayed
# connections and the backups. Uses its own Compose projects, containers and
# networks and removes them again. Command output: /tmp/failover-test.log.
set -euo pipefail
cd "$(dirname "$0")/.."

log=/tmp/failover-test.log
work=$PWD/data/failover-test
domain=netbird.test
relay1=relay1.netbird.test
relay2=relay2.netbird.test
url=https://$domain
# Alpine with OpenSSH, which plays the SSH service of the primary and the SSH
# client of the standby.
ssh_image=linuxserver/openssh-server@sha256:8dd932153acfe9701ede47c0ace689f1230494f891a12171be7ac88de77b5e4d
# Runs peergate where the names of the test lead to the test servers.
docker_image=docker:29-cli
. internal/deploy/versions.env

deployment() { docker compose -p "peergate-failover-$1" --project-directory "$work/$1" "${@:2}"; }
primary() { deployment primary "$@"; }
standby() { deployment standby "$@"; }
clients() {
  NETBIRD_VERSION=$NETBIRD_VERSION TEST_DOMAIN=$domain TEST_WORK=$work SETUP_KEY=${SETUP_KEY:-} \
    docker compose -f deploy/failover-test/clients.yml "$@"
}
active=primary # the server that runs NetBird
# For wait_for and client_connected in lib.sh.
dc() { if [[ " $* " == *" client-"* ]]; then clients "$@"; else deployment "$active" "$@"; fi; }

step() { echo "failover-test: $*"; echo "== $*" >>"$log"; }
die() {
  echo "failover-test: FAILED: $*" >&2
  { clients logs --no-color --tail 15; primary logs --no-color --tail 15; standby logs --no-color --tail 15; } >>"$log" 2>&1 || true
  echo "failover-test: details in $log" >&2
  exit 1
}
. scripts/lib.sh

cleanup() {
  {
    [ ! -f "$work/hosts" ] || clients down -v
    docker rm -f peergate-failover-ssh
    for s in primary standby; do
      [ ! -f "$work/$s/docker-compose.yml" ] || deployment "$s" --profile active down -v
    done
    docker network rm peergate-failover-net1 peergate-failover-net2
  } >>"$log" 2>&1 || true
  # The containers that play the servers write as root.
  rm -rf "$work"
}

# localize SERVER ADDRESS SUBNET: a rendered deployment expects a machine of its
# own. Bind it to one address and give it its own network, nothing else.
localize() {
  local dir=$work/$1
  sed -i -E "s/- \"(80:80|443:443|3478:3478\/udp)\"/- \"$2:\1\"/; s/172\.30\.0\./$3./" "$dir/docker-compose.yml"
  sed -i "s/172\.30\.0\./$3./" "$dir/config.yaml"
  [ "$(grep -c "\"$2:" "$dir/docker-compose.yml")" = 3 ] || die "could not bind $1 to one address"
}

# write_hosts ADDRESS: where $domain leads; the relays never move. Written in
# place, because the file is mounted into the containers.
write_hosts() {
  printf '127.0.0.1 localhost\n%s %s\n%s %s\n%s %s\n' "$1" "$domain" "$ip1" "$relay1" "$ip2" "$relay2" >"$work/hosts"
  CURL_OPTS=(--cacert "$work/ca.pem" --resolve "$domain:443:$1")
}

# on SERVER COMMAND ARGS...: peergate on that server.
on() {
  local s=$1 command=$2
  shift 2
  docker run --rm -i --network host -v /var/run/docker.sock:/var/run/docker.sock -v "$work:$work" \
    -v "$work/hosts:/etc/hosts:ro" -v "$work/ca.pem:/ca.pem:ro" -e SSL_CERT_FILE=/ca.pem --entrypoint sh "$docker_image" \
    -c '"$@"; r=$?; chown -R '"$(id -u):$(id -g) '$work/$s'"' "$0"; exit $r' "$work/$s-backups" \
    "$work/peergate" "$command" --project "peergate-failover-$s" --dir "$work/$s" "$@" 2>&1 | tee -a "$log"
}
netbird_runs() { [ -n "$(deployment "$1" ps -q --status running netbird-server)" ]; }

# take_over SERVER ADDRESS: bring it into service and move the clients to it.
take_over() {
  local began=$SECONDS
  on "$1" failover --backups "$work/$1-backups" --key /dev/stdin --confirm "$domain" <"$work/backup.key" >"$work/out" ||
    die "failover to the $1: $(tail -1 "$work/out")"
  grep -q 'This server is active: 2 peers' "$work/out" && ! grep -q WARNING "$work/out" || die "failover to the $1: $(cat "$work/out")"
  grep -q "$domain -> $2" "$work/out" || die "the DNS change is not shown"
  echo "failover-test:   API answers after $((SECONDS - began))s"
  active=$1
  write_hosts "$2" # the human changes the DNS record
  wait_for 120 netbird-server "both clients to be connected to management" managed
  echo "failover-test:   clients back after $((SECONDS - began))s"
  wait_for 60 client-a "the clients to reach each other" both_reach
  [ "$(peer_ids)" = "$peers" ] || die "the peers changed"
}

peer_ids() { api GET "$url/api/peers" | jq -c 'map([.id, .ip]) | sort'; }
both_reach() { client_connected client-a && client_connected client-b; }
# Asks the clients: after a restore the server still believes what the backup says.
managed() {
  for c in client-a client-b; do
    clients exec -T "$c" netbird status --json | jq -e '.management.connected and .signal.connected' || return 1
  done
}
# A client lists both STUN servers, but only the relays it uses: one or two.
servers_reachable() {
  clients exec -T client-a netbird status --json | jq -e '.relays | .total >= 3 and .available == .total'
}
relayed() {
  for c in client-a client-b; do
    [ "$(clients exec -T "$c" netbird status --json 2>>"$log" | jq -r '.peers.details[0].connectionType')" = Relayed ] || return 1
  done
}

: >"$log"
for tool in docker curl jq openssl go; do
  command -v "$tool" >/dev/null || die "$tool is required"
done
docker info >>"$log" 2>&1 || die "the Docker daemon is not reachable"
cleanup # leftovers of an interrupted run
trap cleanup EXIT
mkdir -p "$work"
# The gateway of a Docker network is an address of this machine.
for i in 1 2; do docker network create "peergate-failover-net$i" >>"$log" || die "could not create a network"; done
gateway() { docker network inspect "$1" --format '{{(index .IPAM.Config 0).Gateway}}'; }
ip1=$(gateway peergate-failover-net1)
ip2=$(gateway peergate-failover-net2)

step "render both servers"
CGO_ENABLED=0 go build -o "$work/peergate" ./cmd/peergate
make_ca
for s in primary standby; do
  args=(--role "$s" --domain "$domain" --relays "$relay1,$relay2" --tls files --out "$work/$s")
  [ "$s" = primary ] || args+=(--secrets "$work/primary/.env")
  "$work/peergate" init "${args[@]}" >>"$log" || die "init of the $s"
  make_certificate "$work/$s/certs" "$domain" "$([ "$s" = primary ] && echo "$relay1" || echo "$relay2")"
done
localize primary "$ip1" 172.30.1
localize standby "$ip2" 172.30.2
write_hosts "$ip1"

step "start both and enroll two clients that use a relay only"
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
clients up -d >>"$log" 2>&1 || die "the clients did not start"
wait_for 120 client-a "the clients to reach each other" both_reach
wait_for 120 netbird-server "both clients to be connected to management" managed
relayed || die "a connection is not relayed"
wait_for 30 client-a "both STUN servers and the relays in use to be reachable" servers_reachable
peers=$(peer_ids)

# Whichever relay the clients chose, one of these two takes it away.
for lost in primary standby; do
  step "lose the relay of the $lost"
  deployment "$lost" stop relay >>"$log" 2>&1 || die "could not stop the relay"
  began=$SECONDS
  wait_for 120 client-a "the clients to reach each other without the relay of the $lost" both_reach
  relayed || die "a connection is not relayed"
  echo "failover-test:   connected again after $((SECONDS - began))s"
  deployment "$lost" start relay >>"$log" 2>&1 || die "could not start the relay"
  sleep 3 # let it listen again before the other one goes
done

step "copy the backups to the standby over SSH"
"$work/peergate" backup keygen --out "$work/backup.key" >"$work/keygen.txt" || die "keygen failed"
recipient=$(grep -o 'age1[a-z0-9]*' "$work/keygen.txt")
"$work/peergate" backup --project peergate-failover-primary --dir "$work/primary" --out "$work/primary-backups" \
  --recipient "$recipient" >>"$log" 2>&1 || die "backup failed"

# Two containers play the two hosts; each sees only its own directories.
mkdir "$work/ssh-primary" "$work/ssh-standby" "$work/standby-backups"
run_ssh() { docker run --rm --entrypoint sh --network peergate-failover-net1 -v "$work/peergate:/usr/local/bin/peergate:ro" "$@"; }
run_ssh -v "$work:/work" "$ssh_image" -c 'cd /work && ssh-keygen -q -t ed25519 -N "" -C "" -f ssh-standby/key && ssh-keygen -q -t ed25519 -N "" -C "" -f ssh-primary/hostkey' \
  >>"$log" 2>&1 || die "ssh-keygen"
# As described in docs/deploy/backup.md.
echo "command=\"/usr/local/bin/peergate backup serve --out /var/backups/peergate --domain $domain\",restrict $(cat "$work/ssh-standby/key.pub")" \
  >"$work/ssh-primary/authorized_keys"
echo "peergate-failover-ssh $(cat "$work/ssh-primary/hostkey.pub")" >"$work/ssh-standby/known_hosts"
run_ssh -d --name peergate-failover-ssh -v "$work/ssh-primary:/etc/peergate-ssh:ro" -v "$work/primary-backups:/var/backups/peergate:ro" \
  "$ssh_image" -c 'sed -i "s/^root:!/root:*/" /etc/shadow && cp -r /etc/peergate-ssh /ssh && chown -R root:root /ssh && chmod 600 /ssh/* && exec /usr/sbin/sshd.pam -D -e -f /dev/null -h /ssh/hostkey \
    -o AuthorizedKeysFile=/ssh/authorized_keys -o PermitRootLogin=forced-commands-only -o PasswordAuthentication=no' >>"$log" || die "sshd"
on_standby() {
  run_ssh -v "$work/ssh-standby:/ssh:ro" -v "$work/standby:/opt/peergate" -v "$work/standby-backups:/var/backups/peergate" "$ssh_image" \
    -c "$1; r=\$?; chown -R $(id -u):$(id -g) /opt/peergate /var/backups/peergate; exit \$r"
}
mkdir -p "$work/standby-backups"
pull='peergate backup pull --dir /opt/peergate --out /var/backups/peergate --from root@peergate-failover-ssh --ssh-key /ssh/key --known-hosts'
on_standby "sleep 1; $pull /ssh/known_hosts" >>"$log" 2>&1 || { docker logs peergate-failover-ssh >>"$log" 2>&1; die "pull"; }
diff -r -x .lock "$work/primary-backups" "$work/standby-backups" >>"$log" || die "the copy differs"
"$work/peergate" check backups --dir "$work/standby" --out "$work/standby-backups" >>"$log" || die "check backups"
if on_standby "$pull /dev/null" >>"$log" 2>&1; then die "an unknown host key was accepted"; fi
got=$(on_standby 'echo list | ssh -i /ssh/key -o BatchMode=yes -o UserKnownHostsFile=/ssh/known_hosts root@peergate-failover-ssh cat /etc/passwd' 2>>"$log" || true)
grep -q '^{"files"' <<<"$got" && ! grep -q root: <<<"$got" || die "the SSH key can do more than copy backups: $got"


step "refuse to take over while the primary answers"
if on standby failover --backups "$work/standby-backups" --key "$work/backup.key" --confirm "$domain" >"$work/out"; then die "it took over"; fi
grep -q 'the other server is active' "$work/out" || die "unexpected answer: $(cat "$work/out")"

step "lose the primary and take over"
primary kill >>"$log" 2>&1 || die "could not kill the primary"
on standby failover --backups "$work/standby-backups" >"$work/out" || die "the plan: $(cat "$work/out")"
grep -q 'Nothing was changed' "$work/out" && ! netbird_runs standby || die "the plan changed something"
take_over standby "$ip2"

step "the old primary comes back and stays passive"
# After a boot Docker starts what has a restart policy.
for id in $(primary ps -aq); do
  [ "$(docker inspect "$id" --format '{{.HostConfig.RestartPolicy.Name}}')" = no ] || docker start "$id" >>"$log"
done
netbird_runs primary && die "Docker starts NetBird on the old primary"
[ -n "$(primary ps -q --status running relay)" ] || die "the relay of the old primary did not start"
if on primary start --if-down >"$work/out"; then die "the old primary started"; fi
grep -q 'the other server is active' "$work/out" || die "unexpected answer: $(cat "$work/out")"
on primary start --if-down >"$work/out" || die "the old primary did not become passive: $(cat "$work/out")"
netbird_runs primary && die "NetBird runs on the old primary"

step "go back to the primary without losing a change"
api POST "$url/api/groups" '{"name":"made on the standby"}' >>"$log" || die "could not change something on the standby"
on standby stop >"$work/out" || die "stop of the standby"
netbird_runs standby && die "NetBird still runs on the standby"
sleep 1 # backups are named by the second
on standby backup --out "$work/standby-backups" --recipient "$recipient" >"$work/out" || die "last backup of the standby"
cp "$(ls "$work"/standby-backups/*.tar.age | tail -1)" "$work/primary-backups/" # pulled over SSH in real life
take_over primary "$ip1"
api GET "$url/api/groups" | jq -e 'any(.name == "made on the standby")' >/dev/null || die "the change made on the standby is lost"

echo "failover-test: passed in ${SECONDS}s"
