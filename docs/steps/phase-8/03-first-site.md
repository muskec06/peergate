# 03 — First site and gateway

**Goal:** One person reaches one real device at a site.

**The owner approves in this session:** the network plan as `plan apply` shows it, and the
installation on the gateway. Also, before the site, a run of `remove` of the gateway script
in a test container: it deletes what `install` has made and has never run.
**The owner provides:** the list of sites with their LANs, roles and access, a Linux machine
at the first site with somebody on the spot, a site where an hour without it does no harm.

**To do**
- `remove` in a test container; only then the site.
- Write the plan from the list; `plan check` finds overlaps; apply it.
- The gateway (docs/deploy/enroll.md); write down kernel, WireGuard in kernel or userspace, and how `status` looks.
- One notebook with Windows or macOS, one phone; an iPhone, for which NetBird documents no steps.
- Disable the policy "Default" (D-047). Try what must be reached and what must not.
- Reboot the gateway; pull its network cable for 10 minutes; see the site in the console and in the alerts.

**Done when:** a device behind the gateway is reached from notebook and phone, also after a reboot, and everything else is closed.

**The way back:** `sh gateway-<site>.sh remove` on the gateway, delete its peer in the dashboard, enable the policy "Default" again if devices depend on it.

**Out of scope:** further sites.
