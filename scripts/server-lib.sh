# shellcheck shell=bash
# Shared by scripts/server-test.sh, standby-test.sh and site-test.sh: bare servers in a small
# internet of their own (deploy/server-test). The name servers, Cloudflare and Let's
# Encrypt are played there under their real names, so a deployment is the one that
# "peergate init" makes; only the test CA is added to Traefik. The caller sets: name.
# Nothing is removed: at the end the containers are stopped, with the command to remove them.
log=/tmp/$name.log
domain=netbird.pilot.test
url=https://$domain
. internal/deploy/versions.env
export NETBIRD_VERSION
mkdir -p "data/$name"
work=$(mktemp -d "$PWD/data/$name/XXXXXX")
project=peergate-$name-$(basename "$work" | tr '[:upper:]' '[:lower:]')
DNS_TOKEN=$(openssl rand -hex 20)
DNS_TOKEN2=$(openssl rand -hex 20) # of the standby
export TEST_WORK=$work DNS_TOKEN DNS_TOKEN2 TEST_BUILD_NETWORK=${HTTPS_PROXY:+host}
[ -n "${CHROMIUM:-}" ] || [ ! -x /opt/pw-browsers/chromium ] || export CHROMIUM=/opt/pw-browsers/chromium
host=server # which one "on", "peergate" and all others below mean

dc() { docker compose -p "$project" -f deploy/server-test/machines.yml --profile devices --profile standby --profile site "$@"; }
step() { echo "$name: ${SECONDS}s $*"; echo "== $*" >>"$log"; }
tell() { echo "$name:   $*" | tee -a "$log"; }
die() {
  echo "$name: FAILED: $*" >&2
  {
    dc logs --no-color --tail 25 internet pebble mail
    for host in $(dc ps --services --status running | grep -x -e server -e standby); do
      on sh -c 'cd /opt/peergate && docker compose logs --no-color --tail 25; journalctl --no-pager -n 40 -u "peergate-*"'
    done
  } >>"$log" 2>&1 || true
  echo "$name: details in $log" >&2
  exit 1
}
. scripts/lib.sh
finish() {
  dc stop -t 2 >>"$log" 2>&1 || true
  echo "$name: stopped; to remove its containers: docker rm -fv \$(docker ps -aq --filter label=com.docker.compose.project=$project)"
}
on() { dc exec -T "$host" "$@"; }
peergate() { on peergate "$@" >"$work/said" 2>&1 && cat "$work/said" >>"$log" || { cat "$work/said" >>"$log"; return 1; }; }
says() { # says TEXT ARGS...: whatever the exit code is
  peergate "${@:2}" || true
  grep -q -e "$1" "$work/said"
}

: >"$log"
for tool in docker curl jq openssl go; do command -v "$tool" >/dev/null || die "$tool is required"; done
[ -d web/node_modules/playwright-core ] || die "install the packages of the console first: cd web && npm ci"

# machines SERVICE...: start these beside the internet; the servers get the images and peergate.
machines() {
  local i jobs=()
  mkdir -p "$work/internet" "$work/mail"
  make_ca
  make_certificate "$work/internet" api.cloudflare.com acme-v02.api.letsencrypt.org pebble smtp.pilot.test github.com release-assets.githubusercontent.com
  chmod 644 "$work/internet/privkey.pem" # a test key, read by other users in the containers
  cp "$work/ca.pem" "$work/pebble-ca.pem"
  printf 'nameserver 1.1.1.1\nnameserver 1.0.0.1\n' | tee "$work"/resolv-{server,standby,gateway,a,b}.conf >/dev/null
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
  dc up -d internet pebble "$@" >>"$log" 2>&1 || die "the machines did not start"
  local images=("traefik:$TRAEFIK_VERSION" "postgres:$POSTGRES_VERSION" "netbirdio/dashboard:$DASHBOARD_VERSION" "netbirdio/netbird-server:$NETBIRD_VERSION" "netbirdio/relay:$NETBIRD_VERSION")
  for i in "${images[@]}"; do docker image inspect "$i" >/dev/null 2>&1 || docker pull -q "$i" >>"$log" 2>&1 || die "pull $i"; done
  if [ ! -e /proc/net/if_inet6 ]; then
    # Without IPv6 in the kernel the web server of the dashboard does not start.
    docker run --rm --network none --entrypoint cat "netbirdio/dashboard:$DASHBOARD_VERSION" /etc/nginx/http.d/default.conf | grep -v '\[::\]' >"$work/nginx.conf"
  fi
  for host in "$@"; do
    case $host in server | standby) ;; *) continue ;; esac
    wait_for 60 "$host" "Docker on the $host" on docker info
    on install /work/peergate /usr/local/bin/peergate
    docker save "${images[@]}" | on docker load -q >>"$log" 2>&1 &
    jobs+=($!)
  done
  for i in "${jobs[@]}"; do wait "$i" || die "the images"; done
  host=server
}

# Traefik has to trust the CA of the test; everything else stays as "init" made it.
adapt() {
  on sed -i -e 's|^      CF_DNS_API_TOKEN: .*|&\n      SSL_CERT_FILE: /test-ca.pem|' -e 's|^      - acme_data:/acme$|&\n      - /work/ca.pem:/test-ca.pem:ro|' /opt/peergate/docker-compose.yml
  [ ! -e "$work/nginx.conf" ] ||
    on sed -i 's|^    env_file: \[dashboard.env\]$|&\n    volumes: ["/work/nginx.conf:/etc/nginx/http.d/default.conf:ro"]|' /opt/peergate/docker-compose.yml
}
token() { on sed -i "s/^CF_DNS_API_TOKEN=.*/CF_DNS_API_TOKEN=$1/" /opt/peergate/.env; }
check() { # check [PATTERN]: which "fail" is expected
  local failed
  peergate check host --dir /opt/peergate || true
  failed=$(grep '^fail' "$work/said" | grep -vE "${1:-^$}" || true)
  [ -e /proc/net/if_inet6 ] || failed=$(grep -v '^fail  ipv6' <<<"$failed" || true)
  [ -z "$failed" ] || die "check host on the $host: $failed"
}
served() { on sh -c "echo | openssl s_client -connect $1:443 -servername $1 2>/dev/null | openssl x509 -noout -issuer -serial"; }
certified() { served "$1" | grep Pebble; }
# From here on this server trusts this Let's Encrypt, as it does the real one.
trust() {
  on curl -sSf --cacert /work/ca.pem https://pebble:15000/roots/0 >"$work/root.crt" 2>>"$log" || die "the root of Pebble"
  cat "$work/root.crt" "$work/ca.pem" >"$work/trust.pem"
  on sh -c 'cp /work/root.crt /usr/local/share/ca-certificates/ && cp /work/ca.pem /usr/local/share/ca-certificates/test.crt && update-ca-certificates' >>"$log" 2>&1 || die "trust"
}
# As in docs/deploy/systemd.md, only looking more often than once a minute, to save the test a minute.
services() {
  on sh -c 'install -d -m 700 /etc/peergate /var/lib/peergate /var/backups/peergate && install -m 600 /work/systemd/options.example /etc/peergate/options &&
    install -m 644 /work/systemd/peergate-* /etc/systemd/system/ && mkdir -p /etc/systemd/system/peergate-start.timer.d &&
    printf "[Timer]\nOnUnitActiveSec=10s\nAccuracySec=1s\n" >/etc/systemd/system/peergate-start.timer.d/test.conf && systemctl daemon-reload' >>"$log" 2>&1 || die "the services"
}
option() { on sh -c "sed -i 's|^$1=.*|$1=$2|' /etc/peergate/options"; }

# The console on the server as in docs/console.md, with alerts by mail (docs/alerts.md).
# Needs password and API_TOKEN; the script sets MAIL_PASSWORD and starts mail and computer.
console() {
  host=server
  auditor=$(api POST $url/api/users '{"name":"peergate","role":"auditor","auto_groups":[],"is_service_user":true}' | jq -r .id)
  api POST "$url/api/users/$auditor/tokens" '{"name":"console","expires_in":30}' | jq -r .plain_token | on sh -c 'umask 077; cat >/etc/peergate/netbird-token'
  on peergate user add ayse operator <<<"$password" >>"$log" 2>&1 || die "the user of the console"
  on sh -c 'umask 077; cat >/etc/peergate/alerts.yaml' <<'EOF'
name: Pilot
language: tr
email:
  server: smtp.pilot.test:587
  user: alerts@pilot.test
  password_file: /etc/peergate/smtp-password
  from: peergate <alerts@pilot.test>
  to: [ops@pilot.test]
EOF
  on sh -c 'umask 077; cat >/etc/peergate/smtp-password' <<<wrong
  says 'does not accept the login' alert test /etc/peergate/alerts.yaml || die "a wrong mail password: $(cat "$work/said")"
  on sh -c 'umask 077; cat >/etc/peergate/smtp-password' <<<"$MAIL_PASSWORD"
  peergate alert test /etc/peergate/alerts.yaml || die "the test alert"
  # Something is a problem after 5 seconds instead of 2 minutes, to save the test time.
  option PEERGATE_SERVE "--dir /opt/peergate --netbird-url $url --netbird-token /etc/peergate/netbird-token --alerts /etc/peergate/alerts.yaml --problem-delay 5s --interval 5s"
  on systemctl enable --now peergate-serve >>"$log" 2>&1 || die "the console"
  tunnel
}
tunnel() { # localhost:8480 of this host leads to the console, as docs/console.md says
  dc exec -T -d computer "${ssh[@]}" -N -L 8480:127.0.0.1:8480 root@relay1.pilot.test
  wait_for 20 server "the console" curl -sf --noproxy '*' http://localhost:8480/healthz
}
login() { # sets the session for "ask"
  session=$(curl -sS --noproxy '*' -D - -o /dev/null -H 'Content-Type: application/json' -d @- http://localhost:8480/api/v1/login \
  <<<"{\"name\":\"ayse\",\"password\":\"$password\"}" | sed -n 's/^Set-Cookie: \(__Host-peergate=[^;]*\).*/\1/p')
}
ask() { curl -sSf --noproxy '*' -H @- "http://localhost:8480/api/v1/$1" <<<"Cookie: $session" | tee -a "$log"; }
# mailed TEXT: a message with it has come. The last lines of a message are the same in all.
mailed() { grep -lF -e "$1" "$work"/mail/*.txt; }

# The computer of the owner reaches the servers by SSH with a key.
ssh=(ssh -o BatchMode=yes -o IdentityFile=/root/admin -o UserKnownHostsFile=/root/known_hosts)
computer() { dc exec -T computer "$@"; }
admin_ssh() { # admin_ssh SERVER...
  computer sh -c 'ssh-keygen -q -t ed25519 -N "" -C owner -f /root/admin && cat /root/admin.pub' >"$work/admin.pub"
  for host in "$@"; do
    # As in docs/deploy/hardening.md. A provider puts the key of the owner there.
    on sh -c 'ssh-keygen -A && install -d -m 700 /root/.ssh && install -m 600 /work/admin.pub /root/.ssh/authorized_keys &&
      printf "PasswordAuthentication no\nPermitRootLogin prohibit-password\n" >/etc/ssh/sshd_config.d/peergate.conf && systemctl restart ssh' >>"$log" 2>&1 || die "sshd on the $host"
    computer "${ssh[@]}" -o StrictHostKeyChecking=accept-new "root@$(case $host in server) echo relay1 ;; *) echo relay2 ;; esac).pilot.test" true 2>>"$log" || die "SSH to the $host"
  done
  host=server
}
