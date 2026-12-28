# 02 — Gateway bootstrap

**Goal:** A bare Linux box becomes the gateway of its site with one script.

**To do**
- `peergate gateway script <site>` writes a readable shell script for the site, from the plan; the setup key is asked for and not part of the file.
- It checks first and changes nothing if a check fails: architecture, kernel WireGuard (warns if missing), `/dev/net/tun`, time, reachability of the domain, address of the LAN on an interface, nothing else that uses the ranges.
- It installs the official NetBird client in the version of the deployment, turns on forwarding, and for a virtual LAN sets up the translation of D-028 in a second network namespace, so that it survives a reboot.
- Running it again repairs or changes nothing; `--remove` takes back exactly what it made.
- Embedded boxes: no assumptions about systemd without a fallback that is said out loud. A gateway in a container needs `restart: unless-stopped`, because the official image ends if the server answers with an error at the start.

**Done when:** shellcheck is clean; in the lab, in a fresh Debian and a fresh Alpine container, the script makes a working gateway, also for a virtual LAN, and again after a restart.

**Out of scope:** Windows and macOS gateways, remote updates.
