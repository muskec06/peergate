"""The mobile network of a site, for scripts/carrier-test.sh. Runs beside its router (see
"carrier" in lan.sh), gets every packet of the LAN through the device carrier0 and hands
it back later: with the delay, the speed and the losses of a carrier. The kernel can do
this alone with netem, but not every machine has that.

Usage: carrier.py LAN-PREFIX DOWN-MBIT UP-MBIT DELAY-MS LOSS-PERCENT    (delay: one way)
"""
import fcntl
import heapq
import os
import random
import select
import struct
import sys
import time

lan = bytes(int(p) for p in sys.argv[1].split("."))
down, up, delay, loss = map(float, sys.argv[2:6])
speed = {"up": up * 1e6 / 8, "down": down * 1e6 / 8}
BUFFER = 0.3  # seconds that may wait; carriers buffer much instead of dropping

tun = os.open("/dev/net/tun", os.O_RDWR | os.O_NONBLOCK)
fcntl.ioctl(tun, 0x400454CA, struct.pack("16sH", b"carrier0", 0x1001))  # TUNSETIFF: TUN, no header
print("ready", flush=True)

free = {"up": 0.0, "down": 0.0}  # when the line has sent what waits
waiting, count = [], 0
while True:
    now = time.monotonic()
    while waiting and waiting[0][0] <= now:
        packet = heapq.heappop(waiting)[2]
        try:
            os.write(tun, packet)
        except OSError:
            pass
    ready, _, _ = select.select([tun], [], [], max(0, waiting[0][0] - now) if waiting else 1)
    if not ready:
        continue
    for _ in range(64):
        try:
            packet = os.read(tun, 65536)
        except BlockingIOError:
            break
        if packet[0] >> 4 != 4 or random.random() * 100 < loss:
            continue
        way = "up" if packet[12:12 + len(lan)] == lan else "down"
        now = time.monotonic()
        begin = max(now, free[way])
        if begin - now > BUFFER:
            continue
        free[way] = begin + len(packet) / speed[way]
        count += 1
        heapq.heappush(waiting, (free[way] + delay / 1000, count, packet))
