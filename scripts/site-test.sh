#!/usr/bin/env bash
# The third step of the pilot without real machines: docs/guide.md, parts 4 to 6. A plan
# is applied from the computer of the owner, a gateway is set up at a site and a notebook
# at a home, each behind its own router, and only what the plan allows is reached. The
# LAN of the site has the same range as the one at the home. Then the internet line of
# the site fails, the gateway restarts, and all is taken back (scripts/server-lib.sh).
# Command output: /tmp/site-test.log.
set -euo pipefail
cd "$(dirname "$0")/.."
name=site-test
MAIL_PASSWORD=$(openssl rand -hex 16)
export MAIL_PASSWORD
. scripts/server-lib.sh
[ -d internal/web/dist/assets ] || die "build the console first: cd web && npm run build"

step "a server, a site and a home"
prepare_site
machines server computer mail router-site router-home gateway inverter camera printer
admin_ssh server

step "the primary, as in step 01"
peergate init --role primary --domain $domain --acme-email owner@pilot.test --relays relay1.pilot.test,relay2.pilot.test --out /opt/peergate || die "init"
adapt
token "$DNS_TOKEN"
on env NB_SETUP_PAT_ENABLED=true peergate start --dir /opt/peergate >>"$log" 2>&1 || die "start"
wait_for 90 server "the certificate" certified $domain
trust
password=$(openssl rand -hex 16)
on peergate setup --url $url --email owner@pilot.test --name Owner --token <<<"$password" >"$work/token" 2>>"$log" || die "setup"
API_TOKEN=$(cat "$work/token")
# shellcheck disable=SC2034 # used by lib.sh
CURL_OPTS=(--cacert "$work/root.crt" --resolve "$domain:443:1.2.0.10")
services
console
login

first_site

step "a notebook at home and a phone"
dc up -d notebook phone >>"$log" 2>&1 || die "the clients"
join notebook engineers
join phone admins
wait_for 60 notebook "the notebook to reach the inverter" answers notebook 10.200.1.11 "the inverter"
wait_for 20 notebook "the notebook to reach the camera" answers notebook 192.168.50.20 "the camera"
answers phone 10.200.1.11:81 "the inverter" || wait_for 30 phone "the phone to reach the other port, too" answers phone 10.200.1.11:81 "the inverter"

step "only what the plan allows"
address() { dc exec -T "$1" ip -4 -o addr show wt0 2>>"$log" | awk '{sub("/.*", "", $4); print $4}'; }
phone=$(address phone) site=$(address gateway) notebook=$(address notebook)
for a in "$phone" "$site" "$notebook"; do [[ $a == 100.92.* ]] || die "an address is not from the overlay of the plan: $a"; done
wait_for 30 notebook "the notebook to reach the phone, which the policy Default allows" reaches notebook "$phone"
default false
wait_for 30 notebook "the phone to be closed for the notebook" closed reaches notebook "$phone"
owner peergate plan diff my-plan || die "the plan is changed: $(tail -3 "$work/said")"
! grep -q 'policy "Default"' "$work/said" || die "still a warning about the policy Default"
limits "without the policy Default"
# The home has a machine with the address of the inverter, too: the notebook still reaches both.
[ "$(fetch notebook 192.168.1.11)" = "the printer at home" ] || die "the notebook lost the LAN at home"
# As docs/plan.md warns: without a virtual range the notebook finds the machine at home, not the camera.
dc exec -T printer ip addr add 192.168.50.20/24 dev eth0
dc exec -T notebook ip addr add 192.168.50.23/24 dev eth0
[ "$(fetch notebook 192.168.50.20)" = "the printer at home" ] || die "the warning about the same LAN at home is not true"
dc exec -T notebook ip addr del 192.168.50.23/24 dev eth0

step "the internet line of the site fails"
site_problem() { ask health | jq -e 'any(.open[]; .code == "site_down")'; }
site_is() { ask sites | jq -e --arg s "$1" '[.. | objects | select(.id? == "izmir") | .state] == [$s]'; }
wait_for 60 server "the console to show the site as running" site_is up
# The value of the deployment is 100 seconds; 5 here, to save the test time.
proxy() { on sh -c 'nsenter -t "$(docker inspect -f "{{.State.Pid}}" "$(docker ps -qf name=traefik)")" -n sysctl "$@"' -- "$@"; }
[ "$(proxy -n net.ipv4.tcp_retries2)" = 8 ] || die "Traefik keeps dead connections for 16 minutes"
proxy -w net.ipv4.tcp_retries2=4 >>"$log"
docker network disconnect -f peergate-server-test "$(dc ps -q router-site)" >>"$log" 2>&1 || die "the line of the site"
began=$SECONDS
default true && default false # NetBird tells all devices, so that it has something to send to the gateway
wait_for 60 mail "the alert" mailed "Sahaya erişilemiyor"
tell "the mail about the site came $((SECONDS - began))s after its line failed"
site_problem >>"$log" && site_is down >>"$log" || die "the console does not show the site as down"
! answers notebook 10.200.1.11 "the inverter" || die "the site is still reached, so the line was not cut"
docker network connect --ip 1.2.0.40 peergate-server-test "$(dc ps -q router-site)" >>"$log" 2>&1 || die "the line of the site is not back"
began=$SECONDS
limits "after the outage"
tell "the inverter was reached $((SECONDS - began))s after the line was back"
wait_for 60 server "the end of the problem" closed site_problem
# At most one message a minute.
wait_for 90 mail "the message that it is over" mailed "geçidi bağlı değil ("

step "the gateway loses its power"
dc kill gateway >>"$log" 2>&1 && dc start gateway >>"$log" 2>&1 || die "the start of the gateway"
began=$SECONDS
limits "after the restart"
tell "the inverter was reached $((SECONDS - began))s after the gateway started again"
gateway sh /root/gateway-izmir.sh status | tee -a "$log" | grep -q '^10.200.1.0/24 leads to 192.168.1.0/24' || die "status"

step "what the console shows"
(cd web && node e2e/watch-site.mjs http://localhost:8480 ayse izmir Up <<<"$password") >>"$log" 2>&1 || die "the site is not shown as running"

step "the way back"
gateway sh /root/gateway-izmir.sh remove >>"$log" 2>&1 || die "remove"
api GET $url/api/peers | jq -e 'all(.[]; .hostname != "gateway")' >>"$log" || die "the gateway is still in NetBird"
default true
wait_for 30 notebook "the devices to reach each other again" reaches notebook "$phone"
! answers notebook 10.200.1.11 "the inverter" || die "the site is still reached"
! grep -rqF -e "$API_TOKEN" -e "$DNS_TOKEN" -e "$password" -e "$MAIL_PASSWORD" "$log" "$work/mail" "$work/my-plan-state" || die "a secret is in the log, in a mail or in the state"
echo "$name: passed in ${SECONDS}s"
