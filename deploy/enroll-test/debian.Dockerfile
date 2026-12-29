# A bare Debian with systemd, for scripts/enroll-test.sh and the tests with a site. Not 13: its systemd does
# not start on machines that still have cgroup v1.
FROM debian:12-slim
RUN apt-get update && apt-get install -y --no-install-recommends systemd-sysv iproute2 iptables curl ca-certificates iperf3 iputils-ping \
 && systemctl mask systemd-sysctl.service systemd-modules-load.service console-getty.service getty.target
COPY boot.sh /boot.sh
STOPSIGNAL SIGRTMIN+3
CMD ["/bin/sh", "/boot.sh"]
