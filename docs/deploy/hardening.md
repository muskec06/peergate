# Certificates and host hardening

`peergate check host --dir <dir>` checks the points marked (checked). It changes
nothing. Run it before the first start and after every change.

## Certificate

Default, `--tls acme`: Traefik gets a Let's Encrypt certificate through a DNS-01
challenge at Cloudflare. No inbound connection is needed, so the standby holds
its own valid certificate while the domain still points to the primary.

1. In Cloudflare create an API token for this zone only, with the permissions
   Zone / Zone / Read and Zone / DNS / Edit.
2. Put it into `.env` as `CF_DNS_API_TOKEN`; better a token of its own for each server. Compose refuses to
   start while it is empty. (checked)
3. The DNS record of the domain must be "DNS only". Cloudflare's proxy does not
   pass UDP 3478.

Alternative, `--tls files`: put `fullchain.pem` and `privkey.pem` (mode 0600)
into `certs/` on both servers. After every renewal replace the files and run
`docker compose restart traefik`. Name, expiry, key and chain are checked.
With a private CA, its root must be installed on every device.

## Host checklist

- [ ] 1 CPU, 2 GB RAM, 20 GB free disk; linux on amd64 or arm64 (checked)
- [ ] Docker with Compose 2 or later (checked)
- [ ] Kernel with IPv6 support; a public IPv6 address is not needed (checked)
- [ ] Clock synchronized over NTP (checked)
- [ ] `.env` has mode 0600 (checked), and a copy is kept off the server
- [ ] SSH: keys only (`PasswordAuthentication no`, `PermitRootLogin prohibit-password`).
      Not `forced-commands-only`: a failover and the tunnel to the console need the
      login. The key for the backup copies is limited by its own line.
- [ ] Provider firewall open only for 80/tcp, 443/tcp, 3478/udp and SSH.
      Use the provider's firewall: ports published by Docker bypass ufw.
- [ ] Automatic security updates (Debian, Ubuntu: `unattended-upgrades`)
- [ ] Only administrators in the `docker` group; it equals root
- [ ] Backups are copied to the standby and are recent (`peergate check backups`)

Container logs are limited to 5 files of 50 MB per service by the rendered
Compose file.
