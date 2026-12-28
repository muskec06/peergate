#!/usr/bin/env bash
# Runs peergate serve against the lab: login, devices, and a gateway that goes
# away and comes back. Needs the lab
# (scripts/lab.sh up) and the sites of scripts/plan-test.sh. The database stays in
# data/serve-test. Command output: /tmp/serve-test.log.
set -euo pipefail
cd "$(dirname "$0")/.."

log=/tmp/serve-test.log
lab=data/lab/lab.env
work=$PWD/data/serve-test
site=konya
console=http://127.0.0.1:18480
die() {
  echo "serve-test: FAILED: $*" >&2
  echo "serve-test: details in $log" >&2
  exit 1
}
dc() { docker compose --env-file "$lab" --profile clients -f deploy/lab/docker-compose.yml "$@"; }
. scripts/lib.sh

echo "== $(date -u)" >"$log"
grep -qs '^LAB_SETUP_KEY=' "$lab" || die "the lab is not up"
. "$lab"
API_TOKEN=$LAB_API_TOKEN
nb=$LAB_API_URL/api


mkdir -p "$work"
db=$work/$(date +%s).db
go build -o "$work/peergate" ./cmd/peergate
password=$(openssl rand -hex 16)
"$work/peergate" user --db "$db" add ayse operator <<<"$password" >>"$log" 2>&1 || die "user add"

# The console needs no more than a service user with the role auditor.
user=$(api GET "$nb/users?service_user=true" | jq -r '[.[] | select(.name == "peergate-read")][0].id // empty')
[ -n "$user" ] || user=$(api POST "$nb/users" '{"name":"peergate-read","role":"auditor","is_service_user":true,"auto_groups":[]}' | jq -r .id)
(
  umask 077
  api POST "$nb/users/$user/tokens" "{\"name\":\"serve-test $(date +%s)\",\"expires_in\":1}" | jq -r .plain_token >"$work/token"
)

# client-b becomes the gateway of a site.
b=$(api GET "$nb/peers" | jq -r '[.[] | select(.name | startswith("lab-client-b"))][0].id')
group=$(api GET "$nb/groups" | jq -c --arg n "pg/gateway/$site" '[.[] | select(.name == $n)][0] // empty')
[ -n "$group" ] || die "the site $site is not there; run scripts/plan-test.sh"
api PUT "$nb/groups/$(jq -r .id <<<"$group")" "$(jq -c --arg b "$b" '{name, peers: [$b]}' <<<"$group")" >>"$log"

"$work/peergate" serve --db "$db" --listen "${console#http://}" --netbird-url "$LAB_API_URL" --netbird-token "$work/token" --interval 1s >>"$log" 2>&1 &
server=$!
cleanup() {
  kill "$server" 2>>"$log" || true
  dc start client-b >>"$log" 2>&1 || true
}
trap cleanup EXIT

for _ in $(seq 50); do curl -sf --noproxy '*' "$console/healthz" >>"$log" 2>&1 && break || sleep 0.1; done
# The cookie is marked Secure, so curl would not send it back over HTTP.
session=$(curl -sS --noproxy '*' -D - -o /dev/null -H 'Content-Type: application/json' -d @- "$console/api/v1/login" \
  <<<"{\"name\":\"ayse\",\"password\":\"$password\"}" | sed -n 's/^Set-Cookie: \(__Host-peergate=[^;]*\).*/\1/p')
[ -n "$session" ] || die "login"
ask() { curl -sSf --noproxy '*' -H @- "$console/api/v1/$1" <<<"Cookie: $session" | tee -a "$log"; }
connected() { ask "devices?q=lab-client-b" | jq -e --argjson c "$1" '.items[0].connected == $c'; }

wait_for 10 netbird-server "client-b to be shown as connected" connected true
ask status | jq -e '.source.problem == "" and .devices.connected >= 2' >>"$log" || die "status"
dc stop client-b >>"$log" 2>&1
wait_for 30 netbird-server "client-b to be shown as offline" connected false
dc start client-b >>"$log" 2>&1
wait_for 60 netbird-server "client-b to be shown as connected again" connected true
id=$(ask "devices?q=lab-client-b" | jq -r '.items[0].id')
ask "devices/$id" | jq -e '[.history[].connected] == [true, false, true]' >>"$log" || die "history"
ask audit | jq -e 'any(.entries[]; .action == "user.add") and any(.entries[]; .action == "login")' >>"$log" || die "audit log"

kill "$server"
wait "$server" || die "peergate did not end cleanly"
! grep -qF -e "$password" -e "$(cat "$work/token")" "$log" || die "a secret is in the log"
wait_for 60 client-a "client-a to reach client-b again" client_connected client-a
echo "serve-test: passed in ${SECONDS}s"
