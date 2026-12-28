# 03 — Clean-machine install test

**Goal:** CI proves that the rendered deployment works on a fresh machine, through TLS and the reverse proxy.

**To do**
- CI job `install` on a clean runner: build the binary, `peergate check host`, `peergate init` for the primary with a self-signed test CA in file mode and a test-only domain resolved inside the job, then `docker compose up`.
- Check: the dashboard answers over HTTPS; the API works through the proxy with `internal/netbird`; two client containers that trust the test CA enroll and ping each other (gRPC, relay and STUN go through the published ports).
- Restart test: `docker compose down` without removing volumes, `up` again; the account and the peers are still there and reconnect.
- Render the standby from the same secrets file and check that management does not start.
- First admin and token: reuse the bootstrap approach of scripts/lab.sh. `NB_SETUP_PAT_ENABLED` must not stay on in a real deployment; decide how it is turned off and record it.
- Keep the job under ~10 minutes; one script that also runs in the cloud session. The session kernel has no IPv6, so the dashboard's nginx does not start there: skip only that check when the kernel lacks IPv6.

**Done when:** the script passes locally and in Actions.

**Out of scope:** real hosts and domains, Let's Encrypt, failover, client NAT simulation.
