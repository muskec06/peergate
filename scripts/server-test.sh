#!/usr/bin/env bash
# The first steps of the pilot without a real server: docs/guide.md, parts 1 to 3 and
# the first login, on a bare Debian with systemd and Docker from its packages. The
# name servers, Cloudflare and Let's Encrypt are played by deploy/server-test under
# their real names, so the deployment is the one that "peergate init" makes; only the
# test CA is added to Traefik. Command output: /tmp/server-test.log.
# It removes nothing: at the end it stops its containers and says how to remove them.
set -euo pipefail
cd "$(dirname "$0")/.."

log=/tmp/server-test.log
domain=netbird.pilot.test
url=https://$domain
. internal/deploy/versions.env
export NETBIRD_VERSION
mkdir -p data/server-test
work=$(mktemp -d "$PWD/data/server-test/XXXXXX")
project=peergate-server-$(basename "$work" | tr '[:upper:]' '[:lower:]')
DNS_TOKEN=$(openssl rand -hex 20)
export TEST_WORK=$work DNS_TOKEN TEST_BUILD_NETWORK=${HTTPS_PROXY:+host}
[ -n "${CHROMIUM:-}" ] || [ ! -x /opt/pw-browsers/chromium ] || export CHROMIUM=/opt/pw-browsers/chromium

dc() { docker compose -p "$project" -f deploy/server-test/machines.yml --profile devices "$@"; }
step() { echo "server-test: ${SECONDS}s $*"; echo "== $*" >>"$log"; }
die() {
  echo "server-test: FAILED: $*" >&2
  { dc logs --no-color --tail 25 internet pebble; on sh -c 'cd /opt/peergate && docker compose logs --no-color --tail 25'; } >>"$log" 2>&1 || true
  echo "server-test: details in $log" >&2
  exit 1
}
. scripts/lib.sh
finish() {
  dc stop -t 2 >>"$log" 2>&1 || true
  echo "server-test: stopped; to remove its containers: docker rm -fv \$(docker ps -aq --filter label=com.docker.compose.project=$project)"
}
on() { dc exec -T server "$@"; }
peergate() { on peergate "$@" >"$work/said" 2>&1 && cat "$work/said" >>"$log" || { cat "$work/said" >>"$log"; return 1; }; }
says() { # says TEXT ARGS...: whatever the exit code is
  peergate "${@:2}" || true
  grep -q -e "$1" "$work/said"
}

: >"$log"
for tool in docker curl jq openssl go; do command -v "$tool" >/dev/null || die "$tool is required"; done
[ -d web/node_modules/playwright-core ] || die "install the packages of the console first: cd web && npm ci"

step "a bare server and its internet"
mkdir -p "$work/internet"
make_ca
make_certificate "$work/internet" api.cloudflare.com acme-v02.api.letsencrypt.org pebble
chmod 644 "$work/internet/privkey.pem" # a test key, read by other users in the containers
cp "$work/ca.pem" "$work/pebble-ca.pem"
printf 'nameserver 1.1.1.1\nnameserver 1.0.0.1\n' | tee "$work"/resolv-{server,a,b}.conf >/dev/null
# Certificates for 20 days: Traefik has to renew those at its next start.
jq -n '{pebble: {listenAddress: "0.0.0.0:14000", managementListenAddress: "0.0.0.0:15000",
  certificate: "/work/internet/fullchain.pem", privateKey: "/work/internet/privkey.pem", httpPort: 5002, tlsPort: 5001,
  retryAfter: {authz: 1, order: 1}, profiles: {default: {description: "short", validityPeriod: 1728000}}}}' >"$work/pebble.json"
CGO_ENABLED=0 go build -o "$work/peergate" ./cmd/peergate
cp -r deploy/systemd "$work/"
docker network inspect peergate-server-test >/dev/null 2>&1 ||
  docker network create --internal --subnet 1.0.0.0/8 --ip-range 1.3.0.0/24 --gateway 1.4.0.1 peergate-server-test >>"$log"
dc build server >>"$log" 2>&1 || die "build"
trap finish EXIT
dc up -d internet pebble server >>"$log" 2>&1 || die "the machines did not start"
wait_for 60 server "Docker on the server" on docker info
images=("traefik:$TRAEFIK_VERSION" "postgres:$POSTGRES_VERSION" "netbirdio/dashboard:$DASHBOARD_VERSION" "netbirdio/netbird-server:$NETBIRD_VERSION" "netbirdio/relay:$NETBIRD_VERSION")
for i in "${images[@]}"; do docker image inspect "$i" >/dev/null 2>&1 || docker pull -q "$i" >>"$log" 2>&1 || die "pull $i"; done
docker save "${images[@]}" | on docker load -q >>"$log" 2>&1 || die "the images"
on install /work/peergate /usr/local/bin/peergate

step "write the deployment"
peergate init --role primary --domain $domain --acme-email owner@pilot.test --relays relay1.pilot.test,relay2.pilot.test --out /opt/peergate || die "init"
# Traefik has to trust the CA of the test; everything else stays as it is.
on sed -i -e 's|^      CF_DNS_API_TOKEN: .*|&\n      SSL_CERT_FILE: /test-ca.pem|' -e 's|^      - acme_data:/acme$|&\n      - /work/ca.pem:/test-ca.pem:ro|' /opt/peergate/docker-compose.yml
if [ ! -e /proc/net/if_inet6 ]; then
  # Without IPv6 in the kernel the web server of the dashboard does not start.
  docker run --rm --network none --entrypoint cat "netbirdio/dashboard:$DASHBOARD_VERSION" /etc/nginx/http.d/default.conf | grep -v '\[::\]' >"$work/nginx.conf"
  on sed -i 's|^    env_file: \[dashboard.env\]$|&\n    volumes: ["/work/nginx.conf:/etc/nginx/http.d/default.conf:ro"]|' /opt/peergate/docker-compose.yml
fi
check() { # check PATTERN: which "fail" is expected
  local failed
  peergate check host --dir /opt/peergate || true
  failed=$(grep '^fail' "$work/said" | grep -vE "${1:-^$}" || true)
  [ -e /proc/net/if_inet6 ] || failed=$(grep -v '^fail  ipv6' <<<"$failed" || true)
  [ -z "$failed" ] || die "check host: $failed"
}
says 'CF_DNS_API_TOKEN is empty' check host --dir /opt/peergate || die "a missing token is not noticed"

step "a wrong token, then the right one"
token() { on sed -i "s/^CF_DNS_API_TOKEN=.*/CF_DNS_API_TOKEN=$1/" /opt/peergate/.env; }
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
served() { on sh -c "echo | openssl s_client -connect $1:443 -servername $1 2>/dev/null | openssl x509 -noout -issuer -serial"; }
certified() { served "$1" | grep Pebble; }
wait_for 90 server "the certificate" certified $domain
wait_for 90 server "the certificate of the relay" certified relay1.pilot.test
echo "server-test:   certificates after $((SECONDS - asked))s"
# From here on everybody trusts this Let's Encrypt, as they do the real one.
on curl -sSf --cacert /work/ca.pem https://pebble:15000/roots/0 >"$work/root.crt" 2>>"$log" || die "the root of Pebble"
cat "$work/root.crt" "$work/ca.pem" >"$work/trust.pem"
on sh -c 'cp /work/root.crt /usr/local/share/ca-certificates/ && update-ca-certificates' >>"$log" 2>&1 || die "trust"
check
grep -q '^pass  certificate' "$work/said" || die "check host does not accept the certificate"

step "the first administrator, services and a backup"
password=$(openssl rand -hex 16)
on peergate setup --url $url --email owner@pilot.test --name Owner --token <<<"$password" >"$work/token" 2>>"$log" || die "setup"
on sh -c 'install -d -m 700 /etc/peergate /var/lib/peergate /var/backups/peergate && install -m 644 /work/systemd/peergate-* /etc/systemd/system/ && systemctl daemon-reload'
"$work/peergate" backup keygen --out "$work/backup.key" >"$work/keygen.txt" # on the owner's computer
on sh -c "umask 077; echo 'PEERGATE_BACKUP=--recipient $(grep -o 'age1[a-z0-9]*' "$work/keygen.txt")' >/etc/peergate/options"
# As installed, only looking more often than once a minute, to save the test a minute.
on sh -c 'mkdir -p /etc/systemd/system/peergate-start.timer.d && printf "[Timer]\nOnUnitActiveSec=10s\nAccuracySec=1s\n" >/etc/systemd/system/peergate-start.timer.d/test.conf && systemctl daemon-reload'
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
echo "server-test:   NetBird back $((SECONDS - began))s after the reboot"
renewed() { [ "$(served $domain)" != "$serial" ] && certified $domain; }
wait_for 60 server "a new certificate" renewed
check
for d in device-a device-b; do wait_for 60 "$d" "$d to reach the other device after the reboot" client_connected "$d"; done

step "the dashboard in a browser"
(cd web && node e2e/dashboard.mjs $url 1.2.0.10 owner@pilot.test "$work" <<<"$password") >>"$log" 2>&1 || die "the dashboard"
! on sh -c 'cd /opt/peergate && docker compose logs' | grep -qF -e "$DNS_TOKEN" -e "$password" || die "a secret is in a log"
echo "server-test: passed in ${SECONDS}s"
