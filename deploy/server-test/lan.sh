#!/bin/sh
# Start of a machine in a LAN, for scripts/site-test.sh: takes the addresses in LAN and
# the router in VIA, as the network settings of a real machine would, and then becomes
# what its argument says.
set -e
inside=eth0
if [ "$1" = carrier ]; then
  # In a running router: all packets between the LAN and the internet take the way over
  # carrier0 (carrier.py). They come here twice, so the first time is not noted.
  outside=$(ip -o -4 addr | awk '$4 ~ /^1\./ {print $2}')
  inside=$(ip -o link | awk -F'[ @:]+' -v o="$outside" '$2 ~ /^eth/ && $2 != o {print $2}')
  # "carrier on" or "carrier off"; a rule is only there once.
  way() {
    iptables -t raw -"$1" PREROUTING -i "$inside" -j NOTRACK
    iptables -t raw -"$1" PREROUTING -i carrier0 -d 192.168.0.0/16 -j NOTRACK
    iptables -"$1" FORWARD -i carrier0 -j ACCEPT
    iptables -"$1" FORWARD -i "$inside" -j ACCEPT
    ip rule "$2" iif "$inside" to 1.0.0.0/8 lookup 77
    ip rule "$2" iif "$outside" to 192.168.0.0/16 lookup 77
  }
  ! ip rule | grep -q 'lookup 77' || way D del
  [ "$2" = off ] || way I add
  exit
fi
if [ "$1" = router ]; then
  # The other interface has an address of the internet of the test.
  outside=$(ip -o -4 addr | awk '$4 ~ /^1\./ {print $2}')
  inside=$(ip -o link | awk -F'[ @:]+' -v o="$outside" '$2 ~ /^eth/ && $2 != o {print $2}')
fi
for address in $LAN; do ip addr add "$address" dev "$inside"; done
# Nothing here may reach the real internet.
ip route del default 2>/dev/null || true
[ -z "$VIA" ] || ip route add default via "$VIA"
case $1 in
  router)
    # As routers at homes and sites do it: nothing comes in that was not asked for.
    echo 1 >/proc/sys/net/ipv4/ip_forward
    iptables -t nat -A POSTROUTING -o "$outside" -j MASQUERADE
    iptables -A FORWARD -i "$outside" -m conntrack ! --ctstate ESTABLISHED,RELATED -j DROP
    exec sleep infinity
    ;;
  machine) exec /sbin/init ;;
  client) exec netbird service run --log-file console ;;
  device)
    # Answers on two ports; the plan allows only the first.
    for port in 80 81; do
      while true; do printf 'HTTP/1.0 200 OK\r\n\r\n%s\n' "$NAME" | nc -l -p $port; done &
    done
    wait
    ;;
esac
