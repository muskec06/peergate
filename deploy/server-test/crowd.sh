#!/bin/sh
# crowd.sh NAME FROM TO, the setup key on standard input: starts that many NetBird
# clients in this container, for scripts/rollout-test.sh. They have no interface of
# their own, so many fit into one container.
set -e
key=/run/key-$1-$2
(umask 077 && cat >"$key")
i=$2
while [ "$i" -le "$3" ]; do
  c=/c/$1-$i
  mkdir -p "$c"
  HOME=$c NB_USE_NETSTACK_MODE=true NB_NETSTACK_SKIP_PROXY=true NB_LOG_LEVEL=warn \
    nohup netbird up -F --config "$c/config.json" --daemon-addr "unix://$c/sock" --management-url https://netbird.pilot.test \
    --setup-key-file "$key" --hostname "$1-$i" --wireguard-port 0 --disable-dns --disable-ipv6 --log-file console >"$c/log" 2>&1 </dev/null &
  i=$((i + 1))
done
