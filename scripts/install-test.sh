#!/usr/bin/env bash
# Installs a rendered deployment on this machine as on a fresh server and tests
# it through TLS and the published ports; then removes it again.
# Uses ports 80, 443 and 3478 and its own Compose projects, so it cannot touch a
# real deployment (project "peergate"). Command output: /tmp/install-test.log.
set -euo pipefail
cd "$(dirname "$0")/.."

log=/tmp/install-test.log
work=$PWD/data/install-test
domain=netbird.test
url=https://$domain
. internal/deploy/versions.env

# deployment PROJECT DIR ARGS...
deployment() {
  TEST_BIND_IP=${bind_ip:-127.0.0.1} docker compose -p "$1" --project-directory "$2" --env-file "$2/.env" \
    -f "$2/docker-compose.yml" -f deploy/install-test/ports.yml "${@:3}"
}
server() { deployment peergate-install-test "$work/primary" "$@"; }
standby() { deployment peergate-install-standby "$work/standby" "$@"; }
clients() {
  NETBIRD_VERSION=$NETBIRD_VERSION TEST_DOMAIN=$domain TEST_CA=$work/ca.pem SETUP_KEY=${SETUP_KEY:-} \
    docker compose -f deploy/install-test/clients.yml "$@"
}
# For wait_for and client_connected in lib.sh.
dc() { if [[ " $* " == *" client-"* ]]; then clients "$@"; else server "$@"; fi; }

step() { echo "install-test: $*"; echo "== $*" >>"$log"; }
die() {
  echo "install-test: FAILED: $*" >&2
  tail -n 6 "$log" | cut -c1-400 >&2 # before the logs of the containers bury it
  { clients logs --no-color --tail 15; server logs --no-color --tail 15; } >>"$log" 2>&1 || true
  echo "install-test: details in $log" >&2
  exit 1
}
. scripts/lib.sh

cleanup() {
  # Compose needs the rendered files; without them nothing was started.
  [ ! -f "$work/ca.pem" ] || clients --profile machine down -v >>"$log" 2>&1 || true
  [ ! -f "$work/primary/docker-compose.yml" ] || server down -v >>"$log" 2>&1 || true
  [ ! -f "$work/standby/docker-compose.yml" ] || standby down -v >>"$log" 2>&1 || true
  rm -rf "$work"
}

check_host() {
  local report failed
  report=$(SSL_CERT_FILE=$work/ca.pem "$work/peergate" check host --dir "$work/primary" || true)
  echo "$report" >>"$log"
  [ -n "$report" ] || die "check host printed nothing"
  failed=$(grep '^fail' <<<"$report" || true)
  # The cloud session's kernel has no IPv6; only the dashboard needs it.
  [ -e /proc/net/if_inet6 ] || failed=$(grep -v '^fail  ipv6' <<<"$failed" || true)
  # A listener on a loopback address is in the way of a real deployment, but not
  # of this test, see deploy/install-test/ports.yml.
  failed=$(grep -v '^fail  port .* on 127\.' <<<"$failed" || true)
  [ -z "$failed" ] || die "check host: $failed"
  grep -q '^pass  certificate' <<<"$report" || die "check host did not accept the certificate"
}

# The API tests run where the clients are, and take the same way to the server.
api_test() {
  docker run --rm --add-host "$domain:host-gateway" --entrypoint /api.test \
    -v "$work/api.test:/api.test:ro" -v "$work/ca.pem:/ca.pem:ro" -e SSL_CERT_FILE=/ca.pem \
    -e "INSTALL_API_URL=$url" -e INSTALL_API_TOKEN "netbirdio/netbird:$NETBIRD_VERSION" -test.run TestInstalledAPI >>"$log" 2>&1
}

# Clients reach each other over signal and relay before their connection to
# management is back, so both have to be waited for.
managed() { [ "$(api GET "$url/api/peers" | jq '[.[] | select(.connected)] | length')" = 2 ]; }
wait_clients() {
  for c in client-a client-b; do
    wait_for 120 "$c" "$c to reach the other client" client_connected "$c"
  done
  wait_for 120 netbird-server "both clients to be connected to management" managed
}

# IDs and addresses of all peers; enrolling again would change them.
peer_ids() { api GET "$url/api/peers" | jq -c 'map([.id, .ip]) | sort'; }

: >"$log"
for tool in docker curl jq openssl go; do
  command -v "$tool" >/dev/null || die "$tool is required"
done
docker info >>"$log" 2>&1 || die "the Docker daemon is not reachable"
# The address of this host that containers know as host-gateway.
bind_ip=$(docker network inspect bridge --format '{{(index .IPAM.Config 0).Gateway}}')
CURL_OPTS=(--cacert "$work/ca.pem" --resolve "$domain:443:$bind_ip")
cleanup # leftovers of an interrupted run
trap cleanup EXIT
mkdir -p "$work"

step "render the primary and check the host"
CGO_ENABLED=0 go build -o "$work/peergate" ./cmd/peergate
CGO_ENABLED=0 go test -c -tags install -o "$work/api.test" ./internal/lab
"$work/peergate" init --role primary --domain "$domain" --tls files --out "$work/primary" >>"$log" || die "init failed"
make_ca
make_certificate "$work/primary/certs" "$domain"
check_host

step "start it and create the first admin"
NB_SETUP_PAT_ENABLED=true server up -d >>"$log" 2>&1 || die "the server did not start"
wait_for 90 netbird-server "the API over HTTPS" api GET "$url/api/instance"
setup() { # as on the server itself, where the domain leads to
  docker run --rm -i --network host --add-host "$domain:$bind_ip" -v "$work:/work" -e SSL_CERT_FILE=/work/ca.pem \
    --entrypoint /work/peergate postgres:17.12-alpine setup --url "$url" --db /work/setup.db \
    --email admin@lab.example --name "Lab Admin" "$@" 2>>"$log"
}
API_TOKEN=$(openssl rand -hex 24 | setup --token) || die "peergate setup"
! openssl rand -hex 24 | setup || die "a second first administrator was created"
new_setup_key "$url"
server up -d >>"$log" 2>&1 || die "the server did not restart"
[ "$(server exec -T netbird-server printenv NB_SETUP_PAT_ENABLED)" = false ] || die "token creation at setup is still on"
wait_for 90 netbird-server "the API after setup" api GET "$url/api/groups"

if [ -e /proc/net/if_inet6 ]; then
  step "dashboard"
  dashboard() { curl "${CURL_OPTS[@]}" -sSf --noproxy '*' --max-time 10 "$url/" | grep -q '<title>NetBird'; }
  wait_for 60 dashboard "the dashboard" dashboard
else
  step "dashboard: SKIPPED, this kernel has no IPv6"
fi

step "enroll two clients, one of them over the relay only"
clients up -d >>"$log" 2>&1 || die "the clients did not start"
wait_clients
clients exec -T client-b netbird status --json >"$work/status.json"
jq -e '.peers.details[0].connectionType == "Relayed"' "$work/status.json" >/dev/null || die "client-b is not relayed"
# Relay and STUN server, both as the client sees them.
jq -e '.relays.total == 2 and .relays.available == 2' "$work/status.json" >/dev/null || die "relay or STUN is not reachable"
curl -sSf --noproxy '*' "http://${bind_ip:-127.0.0.1}:19090/metrics" 2>>"$log" |
  awk '/^relay_transfer_sent_bytes_total/ {sent += $NF} END {exit !(sent > 0)}' || die "the relay does not count its traffic"
export INSTALL_API_TOKEN=$API_TOKEN
api_test || die "API tests"

step "back up the running server"
"$work/peergate" backup keygen --out "$work/backup.key" >"$work/keygen.txt" || die "keygen failed"
recipient=$(grep -o 'age1[a-z0-9]*' "$work/keygen.txt")
"$work/peergate" backup --project peergate-install-test --dir "$work/primary" --out "$work/backups" \
  --recipient "$recipient" >>"$log" 2>&1 || die "backup failed"
backup=$(ls "$work"/backups/*.tar.age)
INSTALL_BACKUP=$backup INSTALL_BACKUP_KEY=$work/backup.key \
  "$work/api.test" -test.v -test.run TestInstalledBackup >>"$log" 2>&1 || die "the backup is not usable"

step "run the services of deploy/systemd"
LAB_BUILD_NETWORK=${HTTPS_PROXY:+host} clients --profile machine up -d --build machine >>"$log" 2>&1 || die "the machine did not start"
machine() { clients exec -T machine "$@"; }
wait_for 30 machine "systemd" machine systemctl show-environment
{
  machine install -d -m 700 /etc/peergate /var/lib/peergate /var/backups/peergate /opt/peergate
  tar -C "$work/primary" --owner=0 --group=0 -c . | machine tar -C /opt/peergate -x
  tar -C "$work" -c peergate | machine tar -C /usr/local/bin --no-same-owner -x
  tar -C deploy/systemd --owner=0 --group=0 -c . | machine tar -C /etc/systemd/system -x
  machine sh -c 'umask 077; cat >/etc/peergate/options' <<EOF
PEERGATE_SERVE=--dir /opt/peergate --project peergate-install-test --backup-recipient $recipient
PEERGATE_START=--project peergate-install-test
PEERGATE_BACKUP=--project peergate-install-test --recipient $recipient
PEERGATE_PULL=--from nobody@localhost --ssh-key /etc/peergate/none
EOF
  # Here the socket is of another machine, so there is no docker.service.
  machine sh -c 'printf "[Service]\nType=oneshot\nRemainAfterExit=yes\nExecStart=/bin/ln -sf /host/docker.sock /run/docker.sock\n" >/etc/systemd/system/docker.service; systemctl daemon-reload'
} >>"$log" 2>&1 || die "set up the machine"
machine sh -c 'systemd-analyze verify /etc/systemd/system/peergate-* 2>&1' >"$work/units.txt" || true
! grep -i 'peergate' "$work/units.txt" >>"$log" || die "systemd does not like a unit"
password=$(openssl rand -hex 16)
machine peergate user add ayse operator <<<"$password" >>"$log" 2>&1 || die "user add"
machine systemctl start peergate-serve >>"$log" 2>&1 || die "peergate-serve"
console() { machine curl -sSf -H "Cookie: ${session:-}" "$@" 2>>"$log"; }
wait_for 10 netbird-server "the console" console http://127.0.0.1:8480/healthz
session=$(console -D - -o /dev/null -H 'Content-Type: application/json' -d "{\"name\":\"ayse\",\"password\":\"$password\"}" \
  http://127.0.0.1:8480/api/v1/login | sed -n 's/^Set-Cookie: \(__Host-peergate=[^;]*\).*/\1/p')
backups() { console http://127.0.0.1:8480/api/v1/failover | tee -a "$log" | jq -e ".run.finished != null and .run.failed == $1 and .report.backup.count == $2"; }
console -X POST http://127.0.0.1:8480/api/v1/backup >>"$log" || die "the console did not start a backup"
wait_for 20 netbird-server "the console to fail without Docker" backups true 0
machine sh -c 'mkdir /etc/systemd/system/peergate-serve.service.d; cat >/etc/systemd/system/peergate-serve.service.d/docker.conf; systemctl daemon-reload; systemctl restart docker peergate-serve' \
  < <(sed -n '/systemctl edit peergate-serve/,/^and add/s/^    //p' docs/deploy/systemd.md) >>"$log" 2>&1 || die "peergate-serve with Docker"
wait_for 10 netbird-server "the console again" console http://127.0.0.1:8480/healthz
console -X POST http://127.0.0.1:8480/api/v1/backup >>"$log" || die "the console did not start a backup"
wait_for 60 netbird-server "the backup from the console" backups false 1
for unit in backup start pull; do machine systemctl start "peergate-$unit" >>"$log" 2>&1 || { machine journalctl --no-pager -n 20 -u "peergate-$unit" >>"$log" 2>&1; die "peergate-$unit"; }; done
machine systemctl start peergate-{backup,start,pull}.timer >>"$log" 2>&1 || die "the timers"
machine sh -c 'journalctl --no-pager -o cat 2>/dev/null | grep peergate; ls /var/backups/peergate' >>"$log" 2>&1 || true
[ "$(machine sh -c 'ls /var/backups/peergate/*.age' | wc -l)" = 2 ] || die "peergate-backup made no backup"
machine sh -c 'cat "$(ls /var/backups/peergate/*.age | tail -n 1)"' >"$work/unit.tar.age"
INSTALL_BACKUP=$work/unit.tar.age INSTALL_BACKUP_KEY=$work/backup.key \
  "$work/api.test" -test.v -test.run TestInstalledBackup >>"$log" 2>&1 || die "the backup of the service is not usable"
clients stop machine >>"$log" 2>&1

step "remove the containers, keep the volumes, start again"
before=$(peer_ids)
server down >>"$log" 2>&1 || die "down failed"
server up -d >>"$log" 2>&1 || die "the server did not start again"
wait_for 90 netbird-server "the API after the restart" api GET "$url/api/groups"
wait_clients
[ "$(peer_ids)" = "$before" ] || die "the peers changed"
api_test || die "API tests after the restart"

step "destroy everything and restore the backup"
restore() { "$work/peergate" restore --project peergate-install-test --file "$backup" --key "$work/backup.key" "$@" >>"$log" 2>&1; }
restore --verify || die "restore --verify"
[ -z "$(docker ps -aq --filter label=peergate.verify)" ] || die "restore --verify left a container"
if restore --out "$work/primary"; then die "a restore replaced a running deployment"; fi
[ "$(peer_ids)" = "$before" ] || die "the refused restore changed something"
server down -v >>"$log" 2>&1 || die "down failed"
mv "$work/primary" "$work/destroyed"
restore --out "$work/primary" || die "restore"
[ "$(server ps --services --status running)" = "" ] || die "the restore left something running"
server up -d >>"$log" 2>&1 || die "the restored server did not start"
wait_for 90 netbird-server "the API after the restore" api GET "$url/api/groups"
wait_clients
[ "$(peer_ids)" = "$before" ] || die "the peers changed"
api_test || die "API tests after the restore"
restore --out "$work/primary" --replace "$domain" || die "restore --replace"
ls -d "$work"/primary.replaced-* >>"$log" || die "the replaced files are gone"
[ "$(server ps --services --status running)" = "" ] || die "restore --replace left something running"

step "a standby does not start NetBird by itself"
clients down >>"$log" 2>&1
server down >>"$log" 2>&1
"$work/peergate" init --role standby --domain "$domain" --tls files --secrets "$work/primary/.env" \
  --out "$work/standby" >>"$log" || die "init of the standby failed"
cp -p "$work"/primary/certs/*.pem "$work/standby/certs/"
standby up -d >>"$log" 2>&1 || die "the standby did not start"
running=$(standby ps -a --services | sort | xargs)
[ "$running" = "postgres traefik" ] || die "the standby started: $running"

echo "install-test: passed in ${SECONDS}s"
