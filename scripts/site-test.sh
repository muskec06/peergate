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
tofu_image=ghcr.io/opentofu/opentofu:1.13.13
[ -d internal/web/dist/assets ] || die "build the console first: cd web && npm run build"

step "a server, a site and a home"
# Not "internal", because Docker drops foreign addresses there; lan.sh takes away the way out.
i=2 # the networks of the lab are 10.222.1 and 10.222.2
for n in site home; do
  i=$((i + 1))
  docker network inspect "peergate-server-lan-$n" >/dev/null 2>&1 || docker network create --subnet 10.226.$i.0/24 "peergate-server-lan-$n" >>"$log"
done
# GitHub is played too; the file is the real one.
cache=data/cache/netbird_${NETBIRD_VERSION}_linux_$(uname -m | sed 's/x86_64/amd64/; s/aarch64/arm64/').tar.gz
mkdir -p data/cache "$work/github"
[ -s "$cache" ] || { curl -fsSL -o "$cache.part" "https://github.com/netbirdio/netbird/releases/download/v$NETBIRD_VERSION/${cache##*/}" 2>>"$log" && mv "$cache.part" "$cache"; } || die "download"
cp "$cache" "$work/github/"
docker run --rm --network none --entrypoint cat $tofu_image /usr/local/bin/tofu >"$work/tofu" 2>>"$log" || die "OpenTofu"
dc build gateway >>"$log" 2>&1 || die "build"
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

step "the plan, from the computer of the owner"
cp -r examples/plan "$work/my-plan"
mkdir "$work/old" && mv "$work"/my-plan/sites/*.yaml "$work/old/"
cat >"$work/my-plan/sites/izmir.yaml" <<'EOF'
name: Izmir solar plant
tags: [solar]
lans:
  plant:
    cidr: 192.168.1.0/24
    virtual: 10.200.1.0/24
    devices:
      inverter: 192.168.1.11
  office:
    cidr: 192.168.50.0/24
EOF
cat "${SSL_CERT_FILE:-/etc/ssl/certs/ca-certificates.crt}" "$work/trust.pem" >"$work/owner.pem"
# As the owner types it, with the token in the environment.
as_owner() {
  dc exec -T -w /work -e NB_PAT="$API_TOKEN" -e NB_MANAGEMENT_URL=$url -e SSL_CERT_FILE=/work/owner.pem -e PATH=/work/bin:/usr/bin:/bin \
    -e HTTPS_PROXY="${HTTPS_PROXY:-}" -e NO_PROXY=$domain computer "$@"
}
owner() { # what the command writes is in $work/said and in the log
  local code=0
  as_owner "$@" >"$work/said" 2>&1 || code=$?
  cat "$work/said" >>"$log"
  return $code
}
mkdir "$work/bin" && cp "$work/peergate" "$work/bin/" && mv "$work/tofu" "$work/bin/" && chmod 755 "$work/bin/tofu"
! owner peergate plan check my-plan || die "a rule for a site that is gone was accepted"
grep -q 'organization.yaml:.*there is no site "konya"' "$work/said" || die "plan check: $(cat "$work/said")"
sed -i 's|to: \[site:konya/.*|to: [site:izmir/plant/inverter]|' "$work/my-plan/organization.yaml"
owner peergate plan check my-plan || die "plan check: $(cat "$work/said")"
owner peergate plan diff my-plan || true
grep -q 'the overlay is 100.92.0.0/16 in the plan and' "$work/said" || die "the other overlay is not noticed"
account=$(api GET $url/api/accounts | jq -c '.[0]') # what a person does in the dashboard
api PUT "$url/api/accounts/$(jq -r .id <<<"$account")" "$(jq -c '{settings: (.settings | .network_range = "100.92.0.0/16")}' <<<"$account")" >>"$log" || die "the network range"
owner peergate plan apply --state my-plan-state my-plan || true # it ends with 2: there is something to do
! grep -q 'the overlay is' "$work/said" || die "the overlay is still another"
code=$(sed -n 's/.*--confirm \([0-9a-f]*\).*/\1/p' "$work/said")
[ -n "$code" ] || die "the first look: $(tail -3 "$work/said")"
owner peergate plan apply --state my-plan-state --confirm "$code" my-plan || die "apply: $(tail -3 "$work/said")"
owner peergate plan diff my-plan || die "something is left after the apply"
grep -q 'policy "Default"' "$work/said" || die "no warning about the policy Default"

step "the gateway"
gateway() { dc exec -T gateway "$@"; }
gateway sh -c 'cp /work/root.crt /usr/local/share/ca-certificates/ && cp /work/ca.pem /usr/local/share/ca-certificates/test.crt && update-ca-certificates' >>"$log" 2>&1 || die "trust on the gateway"
owner peergate gateway script my-plan izmir || die "the script of the gateway"
cp "$work/said" "$work/gateway-izmir.sh"
gateway cp /work/gateway-izmir.sh /root/
gateway sh /root/gateway-izmir.sh check >>"$log" 2>&1 || die "check on the gateway"
key() { as_owner peergate key "$1" "$2" 2>>"$log" || die "key $1 $2"; } # a secret: not into the log
key gateway izmir | gateway sh /root/gateway-izmir.sh install >"$work/install.txt" 2>&1 || die "install on the gateway: $(tail -2 "$work/install.txt")"
cat "$work/install.txt" >>"$log"
grep -q 'downloading NetBird' "$work/install.txt" || die "NetBird was not downloaded"
gateway sh /root/gateway-izmir.sh status | tee -a "$log"

step "a notebook at home and a phone"
dc up -d notebook phone >>"$log" 2>&1 || die "the clients"
join() { # join MACHINE ROLE
  wait_for 20 "$1" "the service on the $1" dc exec -T "$1" sh -c 'netbird status 2>&1 | grep NeedsLogin'
  key role "$2" | dc exec -T "$1" sh -c "umask 077; cat >/run/key; netbird up --management-url $url --setup-key-file /run/key; code=\$?; rm /run/key; exit \$code" >>"$log" 2>&1 || die "$1 cannot join"
}
join notebook engineers
join phone admins
fetch() { dc exec -T "$1" wget -qO- -T 3 "http://$2/" 2>>"$log"; }
answers() { [ "$(fetch "$@")" = "$3" ]; }
wait_for 60 notebook "the notebook to reach the inverter" answers notebook 10.200.1.11 "the inverter"
wait_for 20 notebook "the notebook to reach the camera" answers notebook 192.168.50.20 "the camera"
answers phone 10.200.1.11:81 "the inverter" || wait_for 30 phone "the phone to reach the other port, too" answers phone 10.200.1.11:81 "the inverter"

step "only what the plan allows"
address() { dc exec -T "$1" ip -4 -o addr show wt0 2>>"$log" | awk '{sub("/.*", "", $4); print $4}'; }
phone=$(address phone) site=$(address gateway) notebook=$(address notebook)
for a in "$phone" "$site" "$notebook"; do [[ $a == 100.92.* ]] || die "an address is not from the overlay of the plan: $a"; done
reaches() { dc exec -T "$1" ping -c 1 -W 3 "$2" >>"$log" 2>&1; }
closed() { ! "$@"; }
wait_for 30 notebook "the notebook to reach the phone, which the policy Default allows" reaches notebook "$phone"
default() { # default true|false: a person does it in the dashboard
  local p
  p=$(api GET $url/api/policies | jq -c '.[] | select(.name == "Default")')
  api PUT "$url/api/policies/$(jq -r .id <<<"$p")" "$(jq -c --argjson on "$1" '.enabled = $on | .rules |= map(.sources |= map(.id) | .destinations |= map(.id))' <<<"$p")" >>"$log" || die "the policy Default"
}
default false
wait_for 30 notebook "the phone to be closed for the notebook" closed reaches notebook "$phone"
owner peergate plan diff my-plan || die "the plan is changed: $(tail -3 "$work/said")"
! grep -q 'policy "Default"' "$work/said" || die "still a warning about the policy Default"
limits() {
  wait_for 60 notebook "the notebook to reach the inverter ($1)" answers notebook 10.200.1.11 "the inverter"
  wait_for 60 phone "the phone to reach the inverter ($1)" answers phone 10.200.1.11:81 "the inverter"
  answers notebook 192.168.50.20 "the camera" || die "the notebook does not reach the camera ($1)"
  reaches phone "$site" || die "the administrator does not reach the gateway ($1)"
  # Each of these may take its 3 seconds.
  local tries=()
  fetch notebook 10.200.1.11:81 >>"$log" & tries+=($!)
  fetch notebook 192.168.50.20:81 >>"$log" & tries+=($!)
  reaches notebook "$site" & tries+=($!)
  reaches notebook "$phone" & tries+=($!)
  reaches gateway "$notebook" & tries+=($!)
  reaches inverter "$notebook" & tries+=($!)
  local i
  for i in "${!tries[@]}"; do ! wait "${tries[i]}" || die "something is open that the plan does not allow ($1): number $((i + 1)) of the list in the script"; done
}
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
