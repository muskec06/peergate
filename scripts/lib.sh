# shellcheck shell=bash
# Functions shared by the scripts in this directory. The caller
# defines: log (file), die MESSAGE, dc ARGS... (docker compose for the services).
API_TOKEN=
CURL_OPTS=()

# api METHOD URL [JSON]: call NetBird, with CURL_OPTS and API_TOKEN if set. The token goes through stdin (curl -K -)
# so that it never appears in the process list.
api() {
  local args=("${CURL_OPTS[@]}" -sSf --noproxy '*' --max-time 15 -X "$1" -H 'Content-Type: application/json')
  [ $# -lt 3 ] || args+=(--data "$3")
  curl "${args[@]}" -K - "$2" 2>>"$log" <<<"${API_TOKEN:+header = \"Authorization: Token $API_TOKEN\"}"
}

# wait_for SECONDS SERVICE MESSAGE COMMAND... (stops early if SERVICE has exited)
wait_for() {
  local deadline=$((SECONDS + $1)) service=$2 what=$3
  shift 3
  until "$@" >/dev/null 2>>"$log"; do
    [ -n "$(dc ps -q --status running "$service" 2>>"$log")" ] || die "$service exited while waiting for $what"
    [ "$SECONDS" -lt "$deadline" ] || die "timed out waiting for $what"
    sleep 2
  done
}

# NetBird connects peers lazily: they stay idle until there is traffic, so send some first.
# The peer is the other client of the test; scripts/enroll-test.sh adds more to the lab.
client_connected() {
  local peer='[.peers.details[] | select(.fqdn | startswith("gateway-") or startswith("notebook-") | not)][0]' ip
  ip=$(dc exec -T "$1" netbird status --json 2>>"$log" | jq -r "$peer.netbirdIp // empty")
  [ -n "$ip" ] || return 1
  dc exec -T "$1" ping -c 1 -W 2 "$ip" >>"$log" 2>&1 || return 1
  [ "$(dc exec -T "$1" netbird status --json 2>>"$log" | jq -r "$peer.status")" = Connected ]
}

# put_away EXIT-CODE NAME: the end of a test that has made containers of its own, in
# "project". The images in a server of a test take more than 1 GB, so what passed goes,
# with its volumes. After a failure, or with KEEP=1, all stays to be looked at.
put_away() {
  if [ "$1" = 0 ] && [ -z "${KEEP:-}" ]; then
    dc down --volumes --timeout 2 >>"$log" 2>&1 || true
  else
    dc stop -t 2 >>"$log" 2>&1 || true
    echo "$2: stopped, not removed; to remove its containers: docker rm -fv \$(docker ps -aq --filter label=com.docker.compose.project=$project)"
  fi
}

# bootstrap BASE_URL: first admin, API token and setup key, without a browser.
# Sets API_TOKEN and SETUP_KEY. The server needs NB_SETUP_PAT_ENABLED=true.
bootstrap() {
  local body reply
  body=$(jq -n --arg p "$(openssl rand -hex 24)" \
    '{email: "admin@lab.example", name: "Lab Admin", password: $p, create_pat: true, pat_expire_in: 30}')
  reply=$(api POST "$1/api/setup" "$body") || die "first admin setup failed"
  API_TOKEN=$(jq -r '.personal_access_token // empty' <<<"$reply")
  [ -n "$API_TOKEN" ] || die "setup returned no API token"
  new_setup_key "$1"
}

# new_setup_key BASE_URL: needs API_TOKEN, sets SETUP_KEY.
new_setup_key() {
  local body reply
  body='{"name":"lab","type":"reusable","expires_in":2592000,"auto_groups":[],"usage_limit":0,"ephemeral":false}'
  reply=$(api POST "$1/api/setup-keys" "$body") || die "setup key creation failed"
  SETUP_KEY=$(jq -r '.key // empty' <<<"$reply")
  [ -n "$SETUP_KEY" ] || die "setup key response has no key"
}

# A CA that exists for one test run only, in $work.
make_ca() {
  openssl req -x509 -newkey ec -pkeyopt ec_paramgen_curve:P-256 -nodes -days 90 -subj "/CN=peergate test CA" -addext keyUsage=critical,keyCertSign,cRLSign \
    -keyout "$work/ca.key" -out "$work/ca.pem" >>"$log" 2>&1 || die "could not create the test CA"
}

# make_certificate DIR NAME...: certificate and key for these DNS names.
make_certificate() {
  local dir=$1 names
  shift
  names=$(printf 'DNS:%s,' "$@")
  {
    openssl req -newkey ec -pkeyopt ec_paramgen_curve:P-256 -nodes -subj "/CN=$1" \
      -keyout "$dir/privkey.pem" -out "$work/server.csr" &&
      openssl x509 -req -in "$work/server.csr" -CA "$work/ca.pem" -CAkey "$work/ca.key" -days 90 \
        -extfile <(echo "subjectAltName=${names%,}") -out "$dir/fullchain.pem"
  } >>"$log" 2>&1 || die "could not create a test certificate"
  chmod 600 "$dir/privkey.pem"
}

# OpenTofu from its image, with the current directory, as $work/tofu. Needs
# TOFU_IMAGE, TOFU_CA, TOFU_WORK, NB_PAT and NB_MANAGEMENT_URL in the environment.
write_tofu() {
  cat >"$work/tofu" <<'EOF'
#!/bin/sh
exec docker run --rm --network host --user "$(id -u):$(id -g)" -e HOME=/tmp -e NB_PAT -e NB_MANAGEMENT_URL -e HTTPS_PROXY -e NO_PROXY \
  -e TF_IN_AUTOMATION -e TF_INPUT -e SSL_CERT_FILE=/ca.pem -v "$TOFU_CA:/ca.pem:ro" -v "$TOFU_WORK:$TOFU_WORK" -w "$PWD" "$TOFU_IMAGE" "$@"
EOF
  chmod +x "$work/tofu"
}
