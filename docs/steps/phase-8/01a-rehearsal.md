# 01a — Rehearsal of the first server

**Goal:** everything of the first server that can be tried without one has been tried.

Nothing real is touched: no server, no DNS zone, no certificate from the real Let's Encrypt.

**To do**
- A test that follows parts 1 to 3 of docs/guide.md on a bare Debian with systemd and Docker, with the deployment as `peergate init` makes it.
- Cloudflare, its name servers and Let's Encrypt are played under their real names: a wrong token, the first certificates, a renewal.
- Setup, services, a backup that is verified, two devices, a reboot, with the second relay name still unused.
- The dashboard in a browser, by the names that the documents give.
- Correct the documents; run the test in CI.

**Done when:** the test passes here and in Actions.

**Out of scope:** real infrastructure (01b), the standby.
