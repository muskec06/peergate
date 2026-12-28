#!/usr/bin/env bash
# Runs peergate serve against the lab: login, devices, and a gateway that goes
# away and comes back, seen by the API and in a browser. Needs the lab
# (scripts/lab.sh up), the sites of scripts/plan-test.sh and a built console; the
# browser is Chrome, or the one in CHROMIUM. The database stays in
# data/serve-test. Command output: /tmp/serve-test.log.
set -euo pipefail
cd "$(dirname "$0")/.."

log=/tmp/serve-test.log
lab=data/lab/lab.env
work=$PWD/data/serve-test
site=konya
[ -n "${CHROMIUM:-}" ] || [ ! -x /opt/pw-browsers/chromium ] || export CHROMIUM=/opt/pw-browsers/chromium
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

[ -d internal/web/dist/assets ] && [ -d web/node_modules ] || die "build the console first: cd web && npm ci && npm run build"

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

run() {
  "$work/peergate" serve --db "$db" --listen "${console#http://}" --netbird-url "$LAB_API_URL" --netbird-token "$work/token" --interval 1s --problem-delay 3s >>"$log" 2>&1 &
  server=$!
  for _ in $(seq 50); do curl -sf --noproxy '*' "$console/healthz" >>"$log" 2>&1 && break || sleep 0.1; done
}
run
cleanup() {
  kill "$server" ${browser:-} 2>>"$log" || true
  dc start client-b >>"$log" 2>&1 || true
}
trap cleanup EXIT

# The cookie is marked Secure, so curl would not send it back over HTTP.
session=$(curl -sS --noproxy '*' -D - -o /dev/null -H 'Content-Type: application/json' -d @- "$console/api/v1/login" \
  <<<"{\"name\":\"ayse\",\"password\":\"$password\"}" | sed -n 's/^Set-Cookie: \(__Host-peergate=[^;]*\).*/\1/p')
[ -n "$session" ] || die "login"
ask() { curl -sSf --noproxy '*' -H @- "$console/api/v1/$1" <<<"Cookie: $session" | tee -a "$log"; }
connected() { ask "devices?q=lab-client-b" | jq -e --argjson c "$1" '.items[0].connected == $c'; }

wait_for 10 netbird-server "client-b to be shown as connected" connected true
ask status | jq -e '.source.problem == "" and .devices.connected >= 2' >>"$log" || die "status"
seen=$work/seen
: >"$seen"
sees() { [ "$(tail -n 1 "$seen")" = "$1" ]; }
(cd web && exec node e2e/watch-site.mjs "http://localhost:${console##*:}" ayse "$site" Up Unreachable Up <<<"$password") >"$seen" 2>>"$log" &
browser=$!
wait_for 30 netbird-server "the browser to show the site as up" sees Up
dc stop client-b >>"$log" 2>&1
wait_for 30 netbird-server "client-b to be shown as offline" connected false
wait_for 30 netbird-server "the browser to show the site as unreachable" sees Unreachable
# site_down becomes a problem, which survives a restart of peergate.
problem() { ask health | jq -ce --arg s "$site" --arg list "$1" '[.[$list][] | select(.code == "site_down" and .object == $s) | [.id, .since]] | select(length == 1)'; }
wait_for 20 netbird-server "the site to be a problem" problem open
before=$(problem open)
kill "$server"
wait "$server" || die "peergate did not end cleanly"
run
sleep 4
[ "$(problem open)" = "$before" ] || die "the restart has opened the problem anew"
dc start client-b >>"$log" 2>&1
wait_for 60 netbird-server "client-b to be shown as connected again" connected true
id=$(ask "devices?q=lab-client-b" | jq -r '.items[0].id')
ask "devices/$id" | jq -e '[.history[].connected] == [true, false, true]' >>"$log" || die "history"
ask audit | jq -e 'any(.entries[]; .action == "user.add") and any(.entries[]; .action == "login")' >>"$log" || die "audit log"
wait_for 20 netbird-server "the problem to be closed" problem closed
[ "$(problem closed)" = "$before" ] || die "another problem was closed"
wait "$browser" || die "the browser"
browser=

kill "$server"
wait "$server" || die "peergate did not end cleanly"
! grep -qF -e "$password" -e "$(cat "$work/token")" "$log" || die "a secret is in the log"
wait_for 60 client-a "client-a to reach client-b again" client_connected client-a
echo "serve-test: passed in ${SECONDS}s"
