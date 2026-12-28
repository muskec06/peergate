#!/usr/bin/env bash
# Local container lab: NetBird server + PostgreSQL + two clients.
# Usage: scripts/lab.sh up|down|status|logs [service]
# Command output goes to /tmp/lab.log; generated secrets to data/lab/lab.env.
set -euo pipefail
cd "$(dirname "$0")/.."

log=/tmp/lab.log
env_file=data/lab/lab.env
# Defines NETBIRD_VERSION and POSTGRES_VERSION, the same as in a real deployment.
. internal/deploy/versions.env
port="${LAB_API_PORT:-18080}"
clients=(client-a client-b)

dc() { docker compose --env-file "$env_file" --profile clients -f deploy/lab/docker-compose.yml "$@"; }

die() {
  echo "lab: $*" >&2
  echo "lab: details in $log; container logs: scripts/lab.sh logs" >&2
  exit 1
}

. scripts/lib.sh

load_env() {
  set -a
  # shellcheck disable=SC1090
  . "$env_file"
  set +a
}

create_env() {
  mkdir -p "$(dirname "$env_file")"
  (
    umask 077
    cat >"$env_file" <<EOF
LAB_NETBIRD_VERSION=$NETBIRD_VERSION
LAB_POSTGRES_VERSION=$POSTGRES_VERSION
LAB_API_PORT=$port
LAB_API_URL=http://127.0.0.1:$port
LAB_AUTH_SECRET=$(openssl rand -hex 32)
LAB_STORE_ENCRYPTION_KEY=$(openssl rand -base64 32)
EOF
  )
}

up() {
  : >"$log"
  for tool in docker curl jq openssl; do
    command -v "$tool" >/dev/null || die "$tool is required"
  done
  docker info >>"$log" 2>&1 || die "the Docker daemon is not reachable"
  # Without a complete lab.env, leftovers of an earlier run cannot be reused.
  if ! grep -qs '^LAB_SETUP_KEY=' "$env_file"; then
    create_env
    dc down -v --remove-orphans >>"$log" 2>&1 || die "could not remove the previous lab"
  fi
  load_env
  dc up -d postgres netbird-server >>"$log" 2>&1 || die "server containers did not start"
  wait_for 90 netbird-server "the NetBird API" api GET "$LAB_API_URL/api/instance"
  if [ -z "${LAB_API_TOKEN:-}" ]; then
    bootstrap "$LAB_API_URL"
    # Written together: a lab.env with a token is a fully bootstrapped lab.
    printf 'LAB_API_TOKEN=%s\nLAB_SETUP_KEY=%s\n' "$API_TOKEN" "$SETUP_KEY" >>"$env_file"
    load_env
  fi
  dc up -d "${clients[@]}" >>"$log" 2>&1 || die "client containers did not start"
  for c in "${clients[@]}"; do
    wait_for 120 "$c" "$c to connect to the other peer" client_connected "$c"
  done
  echo "lab: up (NetBird $LAB_NETBIRD_VERSION, API $LAB_API_URL, token in $env_file)"
}

down() {
  # Compose needs the variables even when only removing things.
  [ -f "$env_file" ] || create_env
  dc --profile enroll down -v --remove-orphans >>"$log" 2>&1 || die "could not remove the lab"
  rm -f "$env_file"
  echo "lab: down (containers and data removed)"
}

status() {
  [ -f "$env_file" ] || { echo "lab: not running"; return 1; }
  load_env
  local rc=0
  dc ps --format 'table {{.Service}}\t{{.Status}}'
  for c in "${clients[@]}"; do
    if client_connected "$c"; then
      echo "$c: connected, other peer answers ping"
    else
      echo "$c: NOT connected"
      rc=1
    fi
  done
  return "$rc"
}

case "${1:-}" in
  up) up ;;
  down) down ;;
  status) status ;;
  logs)
    [ -f "$env_file" ] || { echo "lab: not running"; exit 1; }
    dc logs --no-color --tail "${LAB_LOG_LINES:-50}" "${@:2}" ;;
  *) echo "usage: scripts/lab.sh up|down|status|logs [service]" >&2; exit 2 ;;
esac
