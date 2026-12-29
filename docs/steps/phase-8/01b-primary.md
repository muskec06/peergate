# 01b — Primary server

**Goal:** NetBird runs on a real server under its real name.

**The owner approves in this session:** changes on this server, three DNS records, and one
certificate from Let's Encrypt.
**The owner provides:** the first six lines of the table in docs/pilot.md (servers, names,
tokens, address, SSH keys, places for the backup key). Names and addresses stay under `data/`.

**To do**
- Decide who types: the owner with docs/guide.md, or this session over SSH. No secret goes into the chat.
- DNS records, all "DNS only", TTL 1 minute; `check host` and the checklist in docs/deploy/hardening.md, firewall of the provider included.
- Parts 1 to 3 of docs/guide.md, with `--relays` from the start: both relay names, the second one unused until step 02.
- scripts/server-test.sh (01a) did all this with a played Cloudflare and Let's Encrypt. New here: their real rules (rights of the token, limits), the firewall of the provider, SSH, a kernel of its own, devices over the internet.
- First backup, the key in two places off the server, `backup verify` on the owner's computer.
- Correct the documents wherever reality differs.

**Done when:** the dashboard opens with a valid certificate, two of the owner's devices reach each other, a backup is verified, and the server comes back by itself after a reboot.

**The way back:** `peergate stop`, delete the DNS records, revoke the Cloudflare token, delete the server at the provider. Nothing else depends on it yet.

**Out of scope:** the standby, sites, other people's devices.
