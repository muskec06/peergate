#!/bin/sh
# clients.sh FROM TO: starts that many NetBird clients in this container. Each has
# its own configuration, socket and port.
i=$1
while [ "$i" -le "$2" ]; do
  mkdir -p "/c/$i"
  HOME=/c/$i netbird up -F --config "/c/$i/config.json" --daemon-addr "unix:///c/$i/sock" --management-url http://netbird-server \
    --setup-key-file /work/key --hostname "load-$i" --wireguard-port $((20000 + i)) --disable-dns --disable-ipv6 --log-file console >"/c/$i/log" 2>&1 &
  i=$((i + 1))
done
wait
