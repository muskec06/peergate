# 02 — TLS and host checks

**Goal:** Both servers can hold a valid certificate for the same name at any time, and peergate can tell whether a host is fit for the deployment.

**To do**
- Certificates without inbound dependency: the standby must have a valid certificate while DNS still points to the primary, so HTTP-01 and TLS-ALPN-01 are not enough. Support two modes in `peergate init`: ACME DNS-01 through Traefik (provider and token from the secrets file) and certificate files provided by the user.
- If the choice of a default DNS provider matters, ask the user (external service).
- `peergate check host`: read-only checks with a clear pass/warn/fail line each: OS and architecture, CPU and RAM (minimum 1 CPU, 2 GB), free disk, Docker and Compose versions, ports 80/443 TCP and 3478 UDP free, time synchronization, secrets file mode, certificate validity and expiry, domain resolution, IPv6 support in the kernel (the dashboard's nginx listens on `[::]:80` and does not start without it; a public IPv6 address is not needed).
- docs/deploy/hardening.md: short checklist (SSH keys only, firewall ports, automatic security updates, Docker log limits, backups off the host). `check host` covers what can be checked without changing the host.
- Tests with fakes for the system facts; a self-signed certificate for the file mode.

**Done when:** both TLS modes render and are tested; `check host` runs in the cloud session and in CI and changes nothing.

**Out of scope:** changing the host, real DNS zones or certificates, alerting on expiry (Phase 6).
