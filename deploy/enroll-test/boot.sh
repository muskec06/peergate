#!/bin/sh
# Gives the interface in the network of the site the addresses in LAN_ADDRESSES,
# as the network settings of a real machine would, and starts the system. Docker
# itself does not give two networks the same range.
set -e
interface=$(ip -o -4 addr | awk '$4 ~ /^10\.222\./ {print $2}')
for address in $LAN_ADDRESSES; do ip addr add "$address" dev "$interface"; done
exec /sbin/init
