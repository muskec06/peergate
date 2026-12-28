#!/usr/bin/env bash
# Measures NetBird and peergate with many devices: official clients, and the rest
# as rows in the database. Not in CI; one to two minutes for one size.
# Results on the screen, command output in /tmp/load-test.log.
# Usage: scripts/load-test.sh [DEVICES [CLIENTS]]   (1000 500)
#   ACCESS=plan|everyone  who reaches whom: as the plan says, or NetBird's policy Default
#   SERVER_CPUS=0         processors of the server; the clients get the others
# A client takes about 20 MB with a plan, and 30 MB or more if everyone reaches
# everyone. The clients are stopped if less than 2 GB of memory is left.
# It removes nothing: at the end it stops its containers and says how to remove them.
set -euo pipefail
cd "$(dirname "$0")/.."

devices=${1:-1000}
clients=${2:-$((devices < 500 ? devices : 500))}
sites=$((devices / 5))
access=${ACCESS:-plan}
log=/tmp/load-test.log
. internal/deploy/versions.env
mkdir -p data/load-test
work=$(mktemp -d "$PWD/data/load-test/XXXXXX")
project=peergate-load-$(basename "$work" | tr '[:upper:]' '[:lower:]')
# One of its own for each run: what is left of earlier runs must not use up the
# addresses that Docker gives out, or take those of a real deployment.
export TEST_SUBNET=10.224.$((RANDOM % 256)).0/24
export POSTGRES_VERSION NETBIRD_VERSION LOAD_WORK=$work SERVER_CPUS=${SERVER_CPUS:-0}
export CLIENT_CPUS=${CLIENT_CPUS:-1-$(($(nproc) - 1))}
[ -n "${CHROMIUM:-}" ] || [ ! -x /opt/pw-browsers/chromium ] || export CHROMIUM=/opt/pw-browsers/chromium
AUTH_SECRET=$(openssl rand -hex 32)
STORE_KEY=$(openssl rand -base64 32)
export AUTH_SECRET STORE_KEY

dc() { docker compose -p "$project" -f deploy/load-test/docker-compose.yml "$@"; }
step() { echo "load-test: $*"; echo "== $*" >>"$log"; }
die() {
  echo "load-test: FAILED: $*" >&2
  dc logs --no-color --tail 30 netbird-server >>"$log" 2>&1 || true
  echo "load-test: details in $log" >&2
  exit 1
}
. scripts/lib.sh
serve='' guard=''
finish() {
  [ -z "$guard" ] || kill "$guard" 2>>"$log" || true
  [ -z "$serve" ] || kill "$serve" 2>>"$log" || true
  dc stop -t 2 >>"$log" 2>&1 || true
  echo "load-test: stopped; to remove its containers: docker rm -fv \$(docker ps -aq --filter label=com.docker.compose.project=$project)"
}
sql() { dc exec -T postgres psql -qAt -v ON_ERROR_STOP=1 -U netbird netbird "$@" 2>>"$log"; }
now_ms() { date +%s%3N; }
since() { echo "$(($(now_ms) - $1)) ms"; }

# used SERVICE: processor time in ms and memory in MB since its start.
used() {
  curl -sS --unix-socket /var/run/docker.sock "http://docker/containers/$(dc ps -q "$1")/stats?stream=false&one-shot=true" 2>>"$log" |
    jq -r '"\(.cpu_stats.cpu_usage.total_usage / 1e6 | floor) \((.memory_stats.usage - (.memory_stats.stats.total_inactive_file // .memory_stats.stats.inactive_file // 0)) / 1048576 | floor)"'
}
# connected NS: how many clients have connected since then.
connected() { sql -c "SELECT count(*) FROM peer_connections WHERE session_started_at > $1"; }
# all_back NS: waits until all clients are there again.
all_back() {
  local n=0
  for _ in $(seq 240); do
    n=$(connected "$1")
    [ "$n" -lt "$clients" ] || return 0
    kill -0 "$guard" 2>/dev/null || die "the clients need too much memory; try fewer"
    sleep 0.5
  done
  die "only $n of $clients clients are connected"
}

# restart NAME: the server restarts, and all clients come back at once.
restart() {
  local ns ms cpu mem pg_cpu pg_mem before all
  dc stop -t 10 netbird-server >>"$log" 2>&1
  read -r before _ <<<"$(used postgres)"
  ns=$(date +%s%N) ms=$(now_ms)
  dc start netbird-server >>"$log" 2>&1 || die "restart"
  all_back "$ns"
  all=$(since "$ms")
  sleep 15 # what follows: the news about the others
  read -r cpu mem <<<"$(used netbird-server)"
  read -r pg_cpu pg_mem <<<"$(used postgres)"
  echo "netbird  $1: $clients clients back after $all; processor $cpu ms, database $((pg_cpu - before)) ms; memory $mem MB, database $pg_mem MB, clients $(used clients | cut -d' ' -f2) MB"
}
idle() {
  local a b c d mem
  read -r a _ <<<"$(used netbird-server)"
  read -r c _ <<<"$(used postgres)"
  sleep 15
  read -r b mem <<<"$(used netbird-server)"
  read -r d _ <<<"$(used postgres)"
  echo "netbird  at rest: processor $(((b - a) / 150)) %, database $(((d - c) / 150)) %"
}
timed_api() {
  local start size
  start=$(now_ms)
  size=$(api GET "$url/api/$1" | wc -c)
  echo "netbird  GET $1: $(since "$start"), $((size / 1000)) kB"
}

# write_plan SITES: each with a LAN, a second range for it, and two devices.
write_plan() {
  local i id
  mkdir -p "$work/plan/sites"
  cat >"$work/plan/organization.yaml" <<'EOF'
version: 1
name: Load test
overlay: 100.92.0.0/16
virtual_pool: 10.200.0.0/16
roles:
  admins: {description: Administrators}
  engineers: {description: Engineers}
  monitoring: {description: Monitoring}
access:
  admins-everywhere: {description: All, from: [admins], to: ["site:*", "gateway:*"], protocol: all}
  engineers-solar: {description: Web, from: [engineers], to: [tag:solar], protocol: tcp, ports: [80, 443]}
  read-plants: {description: Modbus, from: [monitoring], to: ["site:*"], protocol: tcp, ports: [502]}
EOF
  for ((i = 1; i <= $1; i++)); do
    id=$(printf %03d "$i")
    printf 'name: Plant %s\ntags: [%s]\nlans:\n  plant:\n    cidr: 192.168.10.0/24\n    virtual: 10.200.%d.0/24\n    devices: {inverter-1: 192.168.10.11, inverter-2: 192.168.10.12}\n' \
      "$id" "$( ((i % 2)) && echo solar || echo wind)" "$i" >"$work/plan/sites/plant-$id.yaml"
  done
}
apply_plan() {
  local code
  if [ ! -e "$work/.terraform" ]; then
    "$work/peergate" plan export "$work/plan" "$work/main.tf.json" >>"$log" 2>&1 || die "plan export"
    (cd "$work" && ./tofu init -no-color) >>"$log" 2>&1 || die "tofu init"
  fi
  code=$({ "$work/peergate" plan apply --state "$work" --tofu "$work/tofu" "$work/plan" 2>>"$log" || true; } | sed -n 's/.*--confirm //p')
  [ -n "$code" ] || die "plan apply shows nothing to confirm"
  "$work/peergate" plan apply --state "$work" --tofu "$work/tofu" --confirm "$code" "$work/plan" >>"$log" 2>&1 || die "plan apply"
}

: >"$log"
for tool in docker curl jq openssl go; do command -v "$tool" >/dev/null || die "$tool is required"; done
[ -d internal/web/dist/assets ] && [ -d web/node_modules ] || die "build the console first: cd web && npm ci && npm run build"
go build -o "$work/peergate" ./cmd/peergate
go test -c -tags load -o "$work/load.test" ./internal/api

step "start the server on processor $SERVER_CPUS"
trap finish EXIT
dc up -d >>"$log" 2>&1 || die "the server did not start"
ip=$(docker inspect --format '{{range .NetworkSettings.Networks}}{{.IPAddress}}{{end}}' "$(dc ps -q netbird-server)")
url=http://$ip
wait_for 60 netbird-server "the API" api GET "$url/api/instance"
bootstrap "$url"
(umask 077 && echo "$SETUP_KEY" >"$work/key")
cp deploy/load-test/clients.sh "$work/"
export NB_PAT=$API_TOKEN NB_MANAGEMENT_URL=$url NO_PROXY=${NO_PROXY:+$NO_PROXY,}$ip
export TOFU_IMAGE=ghcr.io/opentofu/opentofu:1.13.13 TOFU_CA=${SSL_CERT_FILE:-/etc/ssl/certs/ca-certificates.crt} TOFU_WORK=$work
write_tofu
# As docs/guide.md does it: only the plan gives access.
if [ "$access" = plan ]; then
  default=$(api GET "$url/api/policies" | jq -c '.[0]')
  api PUT "$url/api/policies/$(jq -r .id <<<"$default")" \
    "$(jq '.enabled = false | .rules |= map(.enabled = false | .sources |= map(.id) | .destinations |= map(.id))' <<<"$default")" >>"$log" || die "the policy Default"
fi

step "$devices devices, $clients of them real, $sites sites, access: $access"
# A machine without memory takes everything down with it.
container=$(dc ps -q clients)
while sleep 0.5; do
  [ "$(awk '/MemAvailable/ {print int($2 / 1024)}' /proc/meminfo)" -lt 2000 ] || continue
  echo "load-test: less than 2 GB of memory left; stopping the clients" >&2
  docker kill "$container" >>"$log" 2>&1
  break
done &
guard=$!
start=$(now_ms)
for ((i = 1; i <= clients; i += 100)); do
  dc exec -d clients sh /work/clients.sh "$i" "$((i + 99 < clients ? i + 99 : clients))"
done
all_back 0
echo "netbird  $clients new clients registered in $(since "$start")"
# The rest: copies of the first client with names, keys and addresses of their own.
sql >>"$log" <<EOF || die "rows"
CREATE TEMP TABLE more AS SELECT p.*, i AS number FROM peers p, generate_series($clients + 1, $devices) i WHERE p.name = 'load-1';
UPDATE more SET id = 'row' || number, name = 'load-' || number, dns_label = 'load-' || number, meta_hostname = 'load-' || number,
  key = encode(sha256(('row' || number)::bytea), 'base64'), ip = '"100.127.' || number / 250 || '.' || number % 250 + 1 || '"', ipv6 = NULL;
ALTER TABLE more DROP COLUMN number;
INSERT INTO peers SELECT * FROM more;
INSERT INTO group_peers (account_id, group_id, peer_id) SELECT m.account_id, g.id, m.id FROM more m JOIN groups g ON g.name = 'All';
EOF
write_plan "$sites"
start=$(now_ms)
apply_plan
echo "peergate plan apply with $sites sites: $(since "$start")"
# One gateway for each site, a tenth engineers, a hundredth each administrators and monitoring.
sql >>"$log" <<EOF || die "members"
INSERT INTO group_peers (account_id, group_id, peer_id)
  SELECT p.account_id, g.id, p.id FROM (SELECT *, substr(name, 6)::int AS i FROM peers) p JOIN groups g ON g.name = CASE
    WHEN i <= $sites THEN 'pg/gateway/plant-' || lpad(i::text, 3, '0')
    WHEN i <= $sites + $devices / 10 THEN 'pg/role/engineers'
    WHEN i <= $sites + $devices / 10 + $devices / 100 THEN 'pg/role/admins'
    WHEN i <= $sites + $devices / 10 + $devices / 50 THEN 'pg/role/monitoring' END;
EOF
restart "restart"
idle
if [ "$access" = everyone ]; then
  echo "load-test: done in ${SECONDS}s"
  exit
fi
for path in peers networks policies groups; do timed_api "$path"; done
LOAD_URL=$url LOAD_TOKEN=$API_TOKEN LOAD_DB=$work/load.db "$work/load.test" -test.run TestLoad | tee -a "$log" | grep '^peergate' || die "peergate"

step "the console with $devices devices"
password=$(openssl rand -hex 16)
"$work/peergate" user --db "$work/load.db" add ayse operator <<<"$password" >>"$log" 2>&1 || die "user add"
(umask 077 && echo "$API_TOKEN" >"$work/token")
"$work/peergate" serve --db "$work/load.db" --listen 127.0.0.1:18490 --netbird-url "$url" --netbird-token "$work/token" >>"$log" 2>&1 &
serve=$!
for _ in $(seq 50); do curl -sf --noproxy '*' http://127.0.0.1:18490/healthz >>"$log" 2>&1 && break || sleep 0.1; done
(cd web && node e2e/load-time.mjs http://localhost:18490 ayse "load-$devices" <<<"$password") 2>>"$log" || die "the browser"
echo "peergate serve: $(awk '/VmRSS/ {print int($2 / 1024)}' "/proc/$serve/status") MB of memory"
echo "load-test: done in ${SECONDS}s"
