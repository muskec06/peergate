# shellcheck shell=bash
# Shared by scripts/server-test.sh, standby-test.sh, site-test.sh, drill-test.sh,
# carrier-test.sh and rollout-test.sh: bare servers in a small internet of their own
# (deploy/server-test). The name servers, Cloudflare and Let's Encrypt are
# played there under their real names, so a deployment is the one that "peergate init"
# makes; only the test CA is added to Traefik. The caller sets: name.
# At the end the containers are removed; after a failure or with KEEP=1 they are only stopped.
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

dc() { docker compose -p "$project" -f deploy/server-test/machines.yml --profile devices --profile standby --profile site --profile carrier --profile crowd "$@"; }
step() { echo "$name: ${SECONDS}s $*"; echo "== $*" >>"$log"; }
tell() { echo "$name:   $*" | tee -a "$log"; }
die() {
  echo "$name: FAILED: $*" >&2
  {
    dc logs --no-color --tail 25 internet pebble mail
    for host in $(dc ps --services --status running | grep -x -e server -e standby); do
      on sh -c 'cd /opt/peergate && docker compose logs --no-color --tail 25; journalctl --no-pager -u "peergate-*" | grep "peergate\[" | tail -n 30'
    done
  } >>"$log" 2>&1 || true
  echo "$name: details in $log" >&2
  exit 1
}
. scripts/lib.sh
finish() { put_away $? "$name"; }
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
  printf 'nameserver 1.1.1.1\nnameserver 1.0.0.1\n' | tee "$work"/resolv-{server,standby,gateway,a,b,crowd}.conf >/dev/null
  [ -z "${CARELESS:-}" ] || echo "nameserver 1.1.1.2" >"$work/resolv-b.conf" # see internet.py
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
tunnel() { # tunnel [NAME]: localhost:8480 of this host leads to the console there, as docs/console.md says
  computer pkill -f 8480:127.0.0.1:8480 || true
  dc exec -T -d computer "${ssh[@]}" -N -L 8480:127.0.0.1:8480 "root@${1:-relay1}.pilot.test"
  wait_for 20 "$host" "the console" curl -sf --noproxy '*' http://localhost:8480/healthz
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

# Two servers as in docs/deploy/install.md, "With a standby", and docs/deploy/backup.md.
at() { local host=$1; shift; "$@"; } # at SERVER COMMAND...: a function on the other server
netbird_runs() { on sh -c 'cd /opt/peergate && docker compose ps -q --status running netbird-server' | grep .; }
# The standby does not show its certificate for the domain, but has to have one.
ready() { peergate check host --dir /opt/peergate; grep -q '^pass  certificate' "$work/said" && grep -q '^pass  relay cert' "$work/said"; }
service() { on systemctl start "$1" >>"$log" 2>&1 || die "$1 on the $host"; }
copies() { on sh -c 'ls /var/backups/peergate/*.age 2>/dev/null | wc -l'; }
pair() { # sets password, API_TOKEN; the private key of the backups is $work/backup.key
  local domain_args=(--domain "$domain" --acme-email owner@pilot.test --relays "relay1.pilot.test,relay2.pilot.test" --out /opt/peergate)
  local other relay
  step "the primary, as in step 01"
  peergate init --role primary "${domain_args[@]}" || die "init"
  adapt
  token "$DNS_TOKEN"
  on env NB_SETUP_PAT_ENABLED=true peergate start --dir /opt/peergate >>"$log" 2>&1 || die "start"

  step "the standby"
  computer sh -c "${ssh[*]} root@relay1.pilot.test cat /opt/peergate/.env | ${ssh[*]} root@relay2.pilot.test 'umask 077; cat >/root/primary.env'" >>"$log" 2>&1 || die "the secrets"
  host=standby
  peergate init --role standby "${domain_args[@]}" --secrets /root/primary.env || die "init of the standby"
  adapt
  token "$DNS_TOKEN2"
  check
  on sh -c 'cd /opt/peergate && docker compose up -d' >>"$log" 2>&1 || die "the start of the standby"
  host=server
  wait_for 90 server "the certificate" certified $domain
  for host in server standby; do
    trust
    wait_for 90 "$host" "the certificates of the $host" ready
    check
  done
  ! netbird_runs || die "NetBird runs on the standby"

  step "copies of the backups, both ways, and all timers on both"
  host=server
  password=$(openssl rand -hex 16)
  on peergate setup --url $url --email owner@pilot.test --name Owner --token <<<"$password" >"$work/token" 2>>"$log" || die "setup"
  API_TOKEN=$(cat "$work/token")
  # shellcheck disable=SC2034 # used by lib.sh
  CURL_OPTS=(--cacert "$work/root.crt" --resolve "$domain:443:1.2.0.10")
  "$work/peergate" backup keygen --out "$work/backup.key" >"$work/keygen.txt"
  for host in server standby; do
    services
    on ssh-keygen -q -t ed25519 -N "" -C "" -f /etc/peergate/pull-key
    on cat /etc/peergate/pull-key.pub >"$work/$host.pub"
    option PEERGATE_BACKUP "--recipient $(grep -o 'age1[a-z0-9]*' "$work/keygen.txt")"
  done
  for pair in "server standby relay2" "standby server relay1"; do
    read -r host other relay <<<"$pair"
    at "$other" on sh -c "echo 'command=\"/usr/local/bin/peergate backup serve --out /var/backups/peergate --domain $domain\",restrict $(cat "$work/$host.pub")' >>/root/.ssh/authorized_keys"
    on ssh -i /etc/peergate/pull-key -o UserKnownHostsFile=/etc/peergate/known_hosts -o StrictHostKeyChecking=accept-new root@$relay.pilot.test </dev/null >>"$log" 2>&1 || true
    option PEERGATE_PULL "--from root@$relay.pilot.test --ssh-key /etc/peergate/pull-key --known-hosts /etc/peergate/known_hosts"
  done
  for host in server standby; do on systemctl enable --now peergate-start.timer peergate-backup.timer peergate-pull.timer >>"$log" 2>&1 || die "the timers"; done
  for host in standby server; do service peergate-backup; done
  [ "$(at standby copies)" = 0 ] || die "the standby made a backup"
  for host in server standby; do service peergate-pull; done
  [ "$(at standby copies)" = 1 ] || die "the standby has no copy"
  for host in server standby; do peergate check backups --dir /opt/peergate --out /var/backups/peergate || die "check backups on the $host"; done
  host=server
}

# A site and a home behind routers, and what the owner has on the own computer.
tofu_image=ghcr.io/opentofu/opentofu:1.13.13
prepare_site() { # before "machines"
  local i n cache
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
  ln "$cache" "$work/github/"
  cache=data/cache/tofu-${tofu_image##*:}
  [ -s "$cache" ] || { docker run --rm --network none --entrypoint cat $tofu_image /usr/local/bin/tofu >"$cache.part" 2>>"$log" && chmod 755 "$cache.part" && mv "$cache.part" "$cache"; } || die "OpenTofu"
  ln "$cache" "$work/tofu"
  dc build gateway >>"$log" 2>&1 || die "build"
}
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
gateway() { dc exec -T gateway "$@"; }
key() { as_owner peergate key "$1" "$2" 2>>"$log" || die "key $1 $2"; } # a secret: not into the log
overlay() { # overlay RANGE: what a person does in the dashboard
  local account
  account=$(api GET $url/api/accounts | jq -c '.[0]')
  api PUT "$url/api/accounts/$(jq -r .id <<<"$account")" "$(jq -c --arg range "$1" '{settings: (.settings | .network_range = $range)}' <<<"$account")" >>"$log" || die "the network range"
}
first_site() { # the plan, and the gateway of its site
  local code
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
  mkdir "$work/bin" && cp "$work/peergate" "$work/bin/" && mv "$work/tofu" "$work/bin/" && chmod 755 "$work/bin/tofu"
  ! owner peergate plan check my-plan || die "a rule for a site that is gone was accepted"
  grep -q 'organization.yaml:.*there is no site "konya"' "$work/said" || die "plan check: $(cat "$work/said")"
  sed -i 's|to: \[site:konya/.*|to: [site:izmir/plant/inverter]|' "$work/my-plan/organization.yaml"
  owner peergate plan check my-plan || die "plan check: $(cat "$work/said")"
  overlay 100.93.0.0/16 # NetBird has chosen one by chance, which can be that of the plan
  owner peergate plan diff my-plan || true
  grep -q 'the overlay is 100.92.0.0/16 in the plan and 100.93.0.0/16' "$work/said" || die "the other overlay is not noticed: $(tail -3 "$work/said")"
  overlay 100.92.0.0/16
  owner peergate plan apply --state my-plan-state my-plan || true # it ends with 2: there is something to do
  ! grep -q 'the overlay is' "$work/said" || die "the overlay is still another"
  code=$(sed -n 's/.*--confirm \([0-9a-f]*\).*/\1/p' "$work/said")
  [ -n "$code" ] || die "the first look: $(tail -3 "$work/said")"
  owner peergate plan apply --state my-plan-state --confirm "$code" my-plan || die "apply: $(tail -3 "$work/said")"
  owner peergate plan diff my-plan || die "something is left after the apply"
  grep -q 'policy "Default"' "$work/said" || die "no warning about the policy Default"

  step "the gateway"
  gateway sh -c 'cp /work/root.crt /usr/local/share/ca-certificates/ && cp /work/ca.pem /usr/local/share/ca-certificates/test.crt && update-ca-certificates' >>"$log" 2>&1 || die "trust on the gateway"
  owner peergate gateway script my-plan izmir || die "the script of the gateway"
  cp "$work/said" "$work/gateway-izmir.sh"
  gateway cp /work/gateway-izmir.sh /root/
  gateway sh /root/gateway-izmir.sh check >>"$log" 2>&1 || die "check on the gateway"
  key gateway izmir | gateway sh /root/gateway-izmir.sh install >"$work/install.txt" 2>&1 || die "install on the gateway: $(tail -2 "$work/install.txt")"
  cat "$work/install.txt" >>"$log"
  grep -q 'downloading NetBird' "$work/install.txt" || die "NetBird was not downloaded"
  gateway sh /root/gateway-izmir.sh status | tee -a "$log"
}
join() { # join MACHINE ROLE
  wait_for 20 "$1" "the service on the $1" dc exec -T "$1" sh -c 'netbird status 2>&1 | grep NeedsLogin'
  key role "$2" | dc exec -T "$1" sh -c "umask 077; cat >/run/key; netbird up --management-url $url --setup-key-file /run/key; code=\$?; rm /run/key; exit \$code" >>"$log" 2>&1 || die "$1 cannot join"
}
fetch() { dc exec -T "$1" wget -qO- -T 3 "http://$2/" 2>>"$log"; }
answers() { [ "$(fetch "$@")" = "$3" ]; }
reaches() { dc exec -T "$1" ping -c 1 -W 3 "$2" >>"$log" 2>&1; }
closed() { ! "$@"; }
default() { # default true|false: a person does it in the dashboard
  local p
  p=$(api GET $url/api/policies | jq -c '.[] | select(.name == "Default")')
  api PUT "$url/api/policies/$(jq -r .id <<<"$p")" "$(jq -c --argjson on "$1" '.enabled = $on | .rules |= map(.sources |= map(.id) | .destinations |= map(.id))' <<<"$p")" >>"$log" || die "the policy Default"
}
limits() { # limits WHEN: what the plan allows is reached, everything else is closed. Needs phone, site, notebook
  wait_for 60 notebook "the notebook to reach the inverter ($1)" answers notebook 10.200.1.11 "the inverter"
  wait_for 60 phone "the phone to reach the inverter ($1)" answers phone 10.200.1.11:81 "the inverter"
  answers notebook 192.168.50.20 "the camera" || die "the notebook does not reach the camera ($1)"
  reaches phone "$site" || die "the administrator does not reach the gateway ($1)"
  only_allowed || die "something is open that the plan does not allow ($1): number $open of the list in the script"
}
only_allowed() { # else "open" says which one is open
  # Each of these may take its 3 seconds.
  local tries=() i
  fetch notebook 10.200.1.11:81 >>"$log" & tries+=($!)
  fetch notebook 192.168.50.20:81 >>"$log" & tries+=($!)
  reaches notebook "$site" & tries+=($!)
  reaches notebook "$phone" & tries+=($!)
  reaches gateway "$notebook" & tries+=($!)
  reaches inverter "$notebook" & tries+=($!)
  open=''
  for i in "${!tries[@]}"; do ! wait "${tries[i]}" || open=$((i + 1)); done
  [ -z "$open" ]
}
# default_off: NetBird tells the devices about the change one after the other, so
# only here it may take a moment until everything is closed. Needs what limits needs.
default_off() {
  local began
  default false
  began=$SECONDS
  wait_for 20 notebook "everything to be closed without the policy Default" only_allowed
  tell "closed $((SECONDS - began))s after the change, 3 s of it to look"
}
