#!/usr/bin/env bash
# Kills a failover and a restore at every docker command they run, before it and in
# the middle of it, and does what a person would do then: the same command again.
# Whatever the moment, that has to be enough, and until then nothing may run that
# should not. Real Docker and PostgreSQL on this machine, no clients. Uses its own
# containers and networks and removes them again. Command output: /tmp/fault-test.log,
# and about each problem /tmp/fault-test.details.
# fault-test.sh [NUMBER...]: only at these commands.
set -euo pipefail
cd "$(dirname "$0")/.."

name=fault
# shellcheck disable=SC2034
clients_file=deploy/failover-test/clients.yml
# shellcheck disable=SC2034
subnet=10.237
. scripts/two-servers.sh

details=/tmp/fault-test.details # stays when the rest is removed
: >"$details"
real_docker=$(command -v docker)
# The docker that peergate finds: at command FAULT_AT it kills peergate. What the
# killed one has begun goes on without it, as with a real kill.
write_docker() {
  mkdir -p "$work/bin"
  cat >"$work/bin/docker" <<EOF
#!/bin/sh
n=\$((\$(cat "\$FAULT_COUNT") + 1))
echo \$n >"\$FAULT_COUNT"
if [ "\$n" = "\${FAULT_AT:-0}" ]; then
  echo "\$*" >"\$FAULT_COUNT.command"
  if [ "\$FAULT_HOW" = during ]; then
    exec 3<&0
    # On a busy machine a new container can appear while the next peergate runs.
    ([ "\$1" != run ] || sleep 3; exec $real_docker "\$@" <&3) &
    sleep 0.1
  fi
  if [ "\$FAULT_HOW" = hangup ]; then
    # The SSH connection is gone: the terminal tells the whole process group.
    trap : HUP # without effect if peergate has it ignored
    exec 3<&0
    $real_docker "\$@" <&3 &
    kill -HUP 0
    wait \$!
    exit
  fi
  kill -9 \$PPID
  wait
  exit 1
fi
exec $real_docker "\$@"
EOF
  chmod +x "$work/bin/docker"
}

# on SERVER COMMAND ARGS...: peergate there. It dies at command FAULT_AT, if set.
on() {
  local s=$1 command=$2 dir=--dir
  shift 2
  [ "$command" != restore ] || dir=--out
  echo 0 >"$work/$s.count"
  # The shell between keeps bash from reporting each kill.
  FAULT_COUNT=$work/$s.count PATH=$work/bin:$PATH SSL_CERT_FILE=$work/ca.pem \
    setsid -w bash -c 'trap : HUP; "$@"; exit $?' - "$work/peergate" "$command" --project "peergate-$name-${s%/server}" $dir "$work/$s" "$@" >"$work/$s.out" 2>&1
}
runs() { [ -n "$(deployment "$1" ps -q --status running netbird-server 2>/dev/null)" ]; }
is_active() { jq -e .active "$work/$1/activation.json" >/dev/null 2>&1; }
sql() { docker exec "$1" psql -U netbird -d "$2" -Atc "$3" 2>>"$log"; }
# bad SERVER TEXT: noted, so that one run shows all. "when" says at which moment.
bad() {
  echo "$name-test:   $1, killed $when: $2" | tee -a "$work/bad"
  {
    echo "== $1, killed $when: $2"
    cat "$work/$1.count.command" "$work/$1.out"
    # What the containers say goes with it: the next command replaces them.
    deployment "$1" ps -a
    deployment "$1" logs --no-color --timestamps --tail 40 netbird-server postgres traefik
    uptime
  } 2>&1 | tee -a "$log" >>"$details" || true
}
# moment SERVER: the command that was the last one, in short.
moment() { cut -c1-300 "$work/$1.count.command" | sed 's/.*--progress quiet //; s/ --.*//; s/exec [0-9a-f]*/exec/'; }
# again SERVER COMMAND ARGS...: what a person does. It has to work at once.
again() {
  on "$@" && return
  bad "$1" "not possible again: $(tail -1 "$work/$1.out")"
  sleep 5
  on "$@" || bad "$1" "nor 5 seconds later"
}

fail_failover() { # SERVER ADDRESS AT HOW; returns 1 if there are fewer commands
  local s=$1 when="$4 command $3" id got=''
  local take=(failover --file "$backup" --key "$work/backup.key" --confirm "$domain" --other-server-is-off)
  if FAULT_AT=$3 FAULT_HOW=$4 on "$s" "${take[@]}"; then on "$s" stop; return 1; fi
  when="$when ($(moment "$s"))"
  if ! is_active "$s"; then
    runs "$s" && bad "$s" "NetBird runs, but the server is passive"
    on "$s" start --if-down || bad "$s" "the timer fails"
    runs "$s" && bad "$s" "the timer started NetBird"
    again "$s" "${take[@]}"
  else
    on "$s" start --if-down || bad "$s" "the timer does not go on"
  fi
  for _ in $(seq 60); do
    got=$(curl -sSf --noproxy '*' --cacert "$work/ca.pem" --resolve "$domain:443:$2" -H "Authorization: Token $API_TOKEN" "$url/api/groups" 2>>"$log") && break
    sleep 0.5
  done
  if grep -q "ended by itself" "$work/$s.out"; then
    echo "$name-test:   $s, killed $when: NetBird ended by itself and was started again"
    { echo "== $s, killed $when"; deployment "$s" logs --no-color --timestamps --tail 200 netbird-server; } >>"$details" 2>&1
  fi
  jq -e 'any(.name == "in the backup")' <<<"$got" >/dev/null || bad "$s" "NetBird does not answer with the data of the backup"
  id=$(deployment "$s" ps -q postgres)
  [ -z "$(sql "$id" postgres "select datname from pg_database where datname like '%incoming'")" ] || bad "$s" "unfinished databases stay"
  [ -z "$(find "$work/$s" -maxdepth 1 -name '.peergate-restore-*' ! -empty)" ] || bad "$s" "decrypted files stay"
  on "$s" stop || bad "$s" "stop"
}

fail_restore() { # SERVER - AT HOW
  local s=$1 when="$4 command $3" id got=''
  local restore=(restore --file "$backup" --key "$work/backup.key" --replace "$domain")
  if FAULT_AT=$3 FAULT_HOW=$4 on "$s" "${restore[@]}"; then return 1; fi
  when="$when ($(moment "$s"))"
  if [ -d "$work/$s" ] && ! is_active "$s"; then
    on "$s" start --if-down || bad "$s" "the timer fails"
    runs "$s" && bad "$s" "the timer started NetBird"
    # Not run with a server that would obey: it would take the ports of this machine.
    jq -e .unfinished "$work/$s/activation.json" >/dev/null || bad "$s" "nothing says that the data is not complete"
    if on "$s" start --activate; then bad "$s" "NetBird can be started with half of the data"; on "$s" stop || true; fi
  fi
  again "$s" "${restore[@]}"
  is_active "$s" || bad "$s" "not active at the end"
  deployment "$s" start postgres >>"$log" 2>&1
  id=$(deployment "$s" ps -q postgres)
  for _ in $(seq 60); do got=$(sql "$id" netbird "select count(*) from groups where name = 'in the backup'") && break; sleep 0.25; done
  [ "$got" = 1 ] || bad "$s" "the data is not there"
  [ -z "$(find "$(dirname "$work/$s")" -maxdepth 1 -name '.peergate-restore-*' ! -empty)" ] || bad "$s" "decrypted files stay"
  ! docker ps -a --filter label=peergate.verify --format '{{.Label "peergate.verify"}} ' | grep -q "^ \|$(dirname "$work/$s")/" || bad "$s" "the temporary database stays"
}

# share FUNCTION SERVER ADDRESS FIRST: every STEP-th command from FIRST until the end.
share() {
  local at how count=0 step=$5
  for at in $(seq "$4" "$step" 90); do
    [ ${#only[@]} = 0 ] || [[ " ${only[*]} " = *" $at "* ]] || continue
    for how in before during; do
      "$1" "$2" "$3" "$at" "$how" || { echo "$name-test:   $2: $1 at $count moments, ${SECONDS}s"; return 0; }
      count=$((count + 1))
    done
  done
  [ ${#only[@]} -gt 0 ] || { echo "$name-test: $1 did not end" >&2; return 1; }
}

only=("$@")
prepare
write_docker
start_servers
api POST "$url/api/groups" '{"name":"in the backup"}' >>"$log" || die "a group"
"$work/peergate" backup keygen --out "$work/backup.key" >"$work/keygen.txt" || die "keygen failed"
"$work/peergate" backup --project peergate-$name-primary --dir "$work/primary" --out "$work/backups" \
  --recipient "$(grep -o 'age1[a-z0-9]*' "$work/keygen.txt")" >>"$log" 2>&1 || die "backup failed"
backup=$(ls "$work"/backups/*.tar.age)
for s in primary standby; do on $s stop || die "stop"; done

step "kill failovers and restores, 7 at a time"
jobs=()
share fail_failover primary "$ip1" 1 2 & jobs+=($!)
share fail_failover standby "$ip2" 2 2 & jobs+=($!)
for i in {1..5}; do
  (
    mkdir "$work/r$i"
    # The network of a deployment has fixed addresses. A restore keeps the one there is.
    docker network create --subnet "$subnet.2$i.0/24" --label "com.docker.compose.project=peergate-$name-r$i" \
      --label com.docker.compose.network=edge "peergate-$name-r${i}_edge" >>"$log" || die "a network"
    on "r$i/server" restore --file "$backup" --key "$work/backup.key" || die "the first restore: $(cat "$work/r$i/server.out")"
    share fail_restore "r$i/server" - "$i" 5
  ) & jobs+=($!)
done
hangup() { # SERVER COMMAND ARGS...
  FAULT_AT=8 FAULT_HOW=hangup on "$@" ||
    { when="hangup ($(moment "$1"))"; bad "$1" "a lost SSH connection ends it: $(tail -1 "$work/$1.out")"; }
}
failed=0
for j in "${jobs[@]}"; do wait "$j" || failed=1; done
[ $failed = 0 ] || die "a part did not end"
step "lose the SSH connection in the middle of it"
hangup r1/server restore --file "$backup" --key "$work/backup.key" --replace "$domain" &
hangup primary failover --file "$backup" --key "$work/backup.key" --confirm "$domain" --other-server-is-off
wait $!
step "NetBird ends while it starts"
on primary stop || die "stop"
on primary failover --file "$backup" --key "$work/backup.key" --confirm "$domain" --other-server-is-off & taker=$!
# At once: a second later it may answer already.
id=$(deployment primary ps -aq netbird-server)
for _ in $(seq 1200); do $real_docker kill "$id" >>"$log" 2>&1 && break; sleep 0.05; done
wait $taker || die "the failover fails: $(tail -1 "$work/primary.out")"
grep -q "ended by itself" "$work/primary.out" && runs primary || die "NetBird was not started again: $(cat "$work/primary.out")"
[ ! -e "$work/bad" ] || die "$(wc -l <"$work/bad") problems, see above"
echo "$name-test: passed in ${SECONDS}s"
