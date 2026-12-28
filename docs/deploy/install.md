# Installing a server

Certificates and the host checklist: [hardening.md](hardening.md). Installing on
a real server happens only in the pilot phase.

1. Render the deployment on the server:
   `peergate init --role primary --domain <name> --acme-email <address> --out /opt/peergate`
2. Set `CF_DNS_API_TOKEN` in `/opt/peergate/.env`, or with `--tls files` put the
   certificate into `/opt/peergate/certs`.
3. `peergate check host --dir /opt/peergate` must show no `fail`.
4. Allow 443/tcp in the provider firewall only from your own address for now.
   Until the first admin exists, anyone who reaches the server can create it.
5. In `/opt/peergate`, first start:
   `NB_SETUP_PAT_ENABLED=true docker compose up -d`
6. Create the first admin with `POST /api/setup` and `"create_pat": true`; the
   answer holds the API token for peergate. `bootstrap` in scripts/lib.sh shows
   the request. A command for this step does not exist yet.
7. `docker compose up -d` once more, without the variable: this turns token
   creation at setup off again (D-019).
8. Open the firewall for the ports in hardening.md.

Standby: the same with `--role standby --secrets <copy of the primary's .env>`.
Its NetBird server does not start by itself; activating it is part of the
failover (Phase 2). Never start it while the primary runs.

`scripts/install-test.sh` does all of this on the local machine with a test CA,
two clients and a restart, and removes everything afterwards.
