#!/usr/bin/env bash
# Two sites with the same LAN, reached at the same time under virtual ranges
# (D-028). Needs the lab (scripts/lab.sh up) and removes what it adds.
# Command output: /tmp/same-lan-test.log.
#
#   client-a -> gw -> netns -> gw -> device 192.168.10.11, once per site
#
# NetBird on the gateway routes and filters the virtual range. Only behind that
# filter, in a network namespace of its own, the addresses are translated:
# NetBird drops packets that were translated before they reach it.
set -euo pipefail
cd "$(dirname "$0")/.."

log=/tmp/same-lan-test.log
lab=data/lab/lab.env
prefix=peergate-same-lan
lan=192.168.10.0/24
die() {
  echo "same-lan-test: FAILED: $*" >&2
  echo "same-lan-test: details in $log" >&2
  exit 1
}
dc() { docker compose --env-file "$lab" --profile clients -f deploy/lab/docker-compose.yml "$@"; }
. scripts/lib.sh

: >"$log"
grep -qs '^LAB_SETUP_KEY=' "$lab" || die "the lab is not up"
. "$lab"
API_TOKEN=$LAB_API_TOKEN
nb=$LAB_API_URL/api
image=netbirdio/netbird:$LAB_NETBIRD_VERSION

created=() # API paths, newest first
create() { # create PATH JSON: sets id
  local reply
  reply=$(api POST "$nb/$1" "$2") || die "could not create $1"
  id=$(jq -r .id <<<"$reply")
  created=("$1/$id" "${created[@]}")
}
containers() {
  docker rm -f "$prefix"-{gw,ns,dev}{1,2} >>"$log" 2>&1 || true
  docker network rm "$prefix"-{1,2} >>"$log" 2>&1 || true
}
cleanup() {
  containers
  for path in "${created[@]}"; do api DELETE "$nb/$path" >>"$log" || true; done
  for p in $(api GET "$nb/peers" | jq -r --arg p "$prefix" '.[] | select(.hostname | startswith($p)) | .id'); do
    api DELETE "$nb/peers/$p" >>"$log" || true
  done
}
containers # leftovers of an interrupted run
trap cleanup EXIT

in_container() { docker exec "$1" sh -ec "$2" >>"$log" 2>&1 || die "$1: $2"; }
peer_id() { api GET "$nb/peers" | jq -er --arg h "$1" '.[] | select(.hostname == $h and .connected) | .id'; }

network=$(docker inspect -f '{{range $k, $_ := .NetworkSettings.Networks}}{{$k}}{{end}}' "$(dc ps -q netbird-server)")
for i in 1 2; do
  gw=$prefix-gw$i ns=$prefix-ns$i dev=$prefix-dev$i virtual=10.200.$i.0/24
  {
    docker network create "$prefix-$i"
    docker run -d --name "$gw" --hostname "$gw" --network "$network" --cap-add NET_ADMIN --device /dev/net/tun \
      --sysctl net.ipv4.ip_forward=1 -e NB_MANAGEMENT_URL=http://netbird-server:80 -e NB_SETUP_KEY="$LAB_SETUP_KEY" \
      -e NB_WG_KERNEL_DISABLED=true "$image"
    docker network connect "$prefix-$i" "$gw"
    docker run -d --name "$ns" --network none --cap-add NET_ADMIN --sysctl net.ipv4.ip_forward=1 --entrypoint sleep "$image" 1d
    # The device answers on two ports; only the first is allowed below. Docker
    # does not give two networks the same range, so it is added by hand.
    docker run -d --name "$dev" --network "$prefix-$i" --cap-add NET_ADMIN --entrypoint sh "$image" -c "
      ip addr add 192.168.10.11/24 dev eth0
      for port in 80 81; do
        while true; do printf 'HTTP/1.0 200 OK\r\n\r\ndevice of site $i\n' | nc -l -p \$port; done &
      done; wait"
    # Connect the gateway with its second namespace. Needs the rights of the host.
    docker run --rm --privileged --pid host --network host --entrypoint sh "$image" -ec "
      ip link add pgr$i type veth peer name pgn$i
      ip link set pgr$i netns $(docker inspect -f '{{.State.Pid}}' "$gw")
      ip link set pgn$i netns $(docker inspect -f '{{.State.Pid}}' "$ns")"
  } >>"$log" 2>&1 || die "could not start site $i"
  address=$(docker inspect -f "{{(index .NetworkSettings.Networks \"$prefix-$i\").IPAddress}}" "$gw")
  in_container "$gw" "
    lan=\$(ip -o -4 addr | awk '\$4 ~ \"^$address/\" {print \$2}')
    ip addr add 192.168.10.1/24 dev \$lan
    ip addr add 169.254.77.1/30 dev pgr$i
    ip link set pgr$i up
    ip route add $virtual via 169.254.77.2
    iptables -t nat -A POSTROUTING -s 169.254.77.2 ! -o pgr$i -j MASQUERADE"
  in_container "$ns" "
    ip addr add 169.254.77.2/30 dev pgn$i
    ip link set pgn$i up
    ip route add default via 169.254.77.1
    iptables -t nat -A PREROUTING -d $virtual -j NETMAP --to $lan
    iptables -t nat -A POSTROUTING -o pgn$i -j MASQUERADE"
done

all=$(api GET "$nb/groups" | jq -r '.[] | select(.name == "All") | .id')
create groups "{\"name\": \"$prefix\"}"
group=$id
create policies "{\"name\": \"$prefix\", \"enabled\": true, \"rules\": [{\"name\": \"$prefix\", \"enabled\": true, \"action\": \"accept\",
  \"bidirectional\": false, \"protocol\": \"tcp\", \"ports\": [\"80\"], \"sources\": [\"$all\"], \"destinations\": [\"$group\"]}]}"
for i in 1 2; do
  wait_for 60 netbird-server "gateway $i" peer_id "$prefix-gw$i"
  gateway=$(peer_id "$prefix-gw$i")
  create networks "{\"name\": \"$prefix-$i\"}"
  net=$id
  create "networks/$net/resources" "{\"name\": \"$prefix-$i\", \"address\": \"10.200.$i.0/24\", \"enabled\": true, \"groups\": [\"$group\"]}"
  create "networks/$net/routers" "{\"peer\": \"$gateway\", \"metric\": 100, \"masquerade\": true, \"enabled\": true}"
done

fetch() { dc exec -T client-a wget -qO- -T 3 "http://10.200.$1.11:$2/"; }
is_site() { [ "$(fetch "$1" 80)" = "device of site $1" ]; }
for i in 1 2; do wait_for 60 client-a "the device of site $i" is_site "$i"; done
is_site 1 || die "site 1 is gone after site 2 was reached"
for i in 1 2; do
  docker exec "$prefix-gw$i" wget -qO- -T 3 http://192.168.10.11:81/ >>"$log" 2>&1 || die "port 81 of site $i does not even answer in the LAN"
  ! fetch "$i" 81 >>"$log" 2>&1 || die "port 81 of site $i is open, although no policy allows it"
done
echo "same-lan-test: passed in ${SECONDS}s"
