# A server as a provider hands it over, with Docker from its official packages, for
# scripts/server-test.sh and standby-test.sh.
FROM debian:12-slim
RUN apt-get update && apt-get install -y --no-install-recommends systemd-sysv iproute2 iptables ca-certificates curl procps openssh-server openssh-client \
 && rm -f /etc/ssh/ssh_host_* && systemctl mask systemd-sysctl.service systemd-modules-load.service console-getty.service getty.target
ADD --checksum=sha256:c33a2fcf3d6bab55bf49567d0455dd463b8a0058eea71f45590261c03e0f1a14 https://download.docker.com/linux/debian/dists/bookworm/pool/stable/amd64/containerd.io_2.4.3-1~debian.12~bookworm_amd64.deb /deb/
ADD --checksum=sha256:a6e5b68281f6410909cb248cfd11d934a4824f2aa69763b32c580c7a6c12f16a https://download.docker.com/linux/debian/dists/bookworm/pool/stable/amd64/docker-ce-cli_29.10.2-1~debian.12~bookworm_amd64.deb /deb/
ADD --checksum=sha256:925975d8da0200d614bef652c25d72a4734077be4e24a28acceccc9c8c8776d8 https://download.docker.com/linux/debian/dists/bookworm/pool/stable/amd64/docker-ce_29.10.2-1~debian.12~bookworm_amd64.deb /deb/
ADD --checksum=sha256:cfb1c14e163b075f772f47c612ce703e8fc7d5db0bd827e1920ce35646f9b1a4 https://download.docker.com/linux/debian/dists/bookworm/pool/stable/amd64/docker-compose-plugin_5.8.1-1~debian.12~bookworm_amd64.deb /deb/
RUN apt-get install -y --no-install-recommends /deb/*.deb
STOPSIGNAL SIGRTMIN+3
CMD ["/sbin/init"]
