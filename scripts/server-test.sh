#!/usr/bin/env bash
# The first steps of the pilot without a real server: docs/guide.md, parts 1 to 3 and
# the first login, on a bare Debian with systemd and Docker from its packages, in a
# small internet of its own (scripts/server-lib.sh). Command output: /tmp/server-test.log.
set -euo pipefail
cd "$(dirname "$0")/.."
name=server-test
. scripts/server-lib.sh

step "a bare server and its internet"
machines server

step "write the deployment"
peergate init --role primary --domain $domain --acme-email owner@pilot.test --relays relay1.pilot.test,relay2.pilot.test --out /opt/peergate || die "init"
adapt
says 'CF_DNS_API_TOKEN is empty' check host --dir /opt/peergate || die "a missing token is not noticed"

step "a wrong token, then the right one"
token "wrong$DNS_TOKEN"
check
peergate start --dir /opt/peergate || die "start"
traefik_says() { on sh -c 'cd /opt/peergate && docker compose logs traefik' | grep -i "$1"; }
wait_for 60 server "Traefik to complain about the token" traefik_says 'ERR.*invalid access token'
says '^fail  certificate .*no certificate from Let.s Encrypt yet' check host --dir /opt/peergate || die "a missing certificate is not noticed"
token "$DNS_TOKEN"
asked=$SECONDS
# With the switch that lets "setup" make an API token for this test.
on env NB_SETUP_PAT_ENABLED=true peergate start --dir /opt/peergate >>"$log" 2>&1 || die "start with the right token"
wait_for 90 server "the certificate" certified $domain
wait_for 90 server "the certificate of the relay" certified relay1.pilot.test
tell "certificates after $((SECONDS - asked))s"
trust
check
grep -q '^pass  certificate' "$work/said" || die "check host does not accept the certificate"

step "the first administrator, services and a backup"
password=$(openssl rand -hex 16)
on peergate setup --url $url --email owner@pilot.test --name Owner --token <<<"$password" >"$work/token" 2>>"$log" || die "setup"
services
"$work/peergate" backup keygen --out "$work/backup.key" >"$work/keygen.txt" # on the owner's computer
option PEERGATE_BACKUP "--recipient $(grep -o 'age1[a-z0-9]*' "$work/keygen.txt")"
on systemctl enable --now peergate-start.timer peergate-backup.timer >>"$log" 2>&1 || die "the timers"
on systemctl start peergate-backup >>"$log" 2>&1 || die "the backup"
on sh -c 'cp /var/backups/peergate/*.age /work/ && chmod 644 /work/*.age'
"$work/peergate" restore --file "$(ls "$work"/*.age)" --key "$work/backup.key" --verify >>"$log" 2>&1 || die "the backup is not good"

step "two devices of the owner"
API_TOKEN=$(cat "$work/token")
# shellcheck disable=SC2034 # used by lib.sh
CURL_OPTS=(--cacert "$work/root.crt" --resolve "$domain:443:1.2.0.10")
new_setup_key $url
export SETUP_KEY
dc up -d device-a device-b >>"$log" 2>&1 || die "the devices"
for d in device-a device-b; do wait_for 60 "$d" "$d to reach the other device" client_connected "$d"; done
dc exec -T device-a netbird status -d >"$work/status.txt" 2>&1
cat "$work/status.txt" >>"$log"

step "a reboot; the certificate is due for renewal"
serial=$(served $domain)
began=$SECONDS
dc restart -t 20 server >>"$log" 2>&1 || die "reboot"
wait_for 60 server "Docker after the reboot" on docker info
wait_for 120 server "NetBird after the reboot" api GET "$url/api/groups"
tell "NetBird back $((SECONDS - began))s after the reboot"
renewed() { [ "$(served $domain)" != "$serial" ] && certified $domain; }
wait_for 60 server "a new certificate" renewed
check
for d in device-a device-b; do wait_for 60 "$d" "$d to reach the other device after the reboot" client_connected "$d"; done

step "the dashboard in a browser"
(cd web && node e2e/dashboard.mjs $url 1.2.0.10 owner@pilot.test "$work" <<<"$password") >>"$log" 2>&1 || die "the dashboard"
! on sh -c 'cd /opt/peergate && docker compose logs' | grep -qF -e "$DNS_TOKEN" -e "$password" || die "a secret is in a log"
echo "$name: passed in ${SECONDS}s"
