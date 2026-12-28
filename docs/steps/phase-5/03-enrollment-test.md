# 03 — Enrollment from end to end

**Goal:** Proof that plan, key and gateway fit together.

**To do**
- scripts/enroll-test.sh in the lab: apply the example plan, make keys, set up both gateways with the script, enroll a client with a role.
- Check from the client: what the plan allows works (also through a virtual address), everything else does not, and the console shows the site as up.
- A gateway that is replaced by a new box: the site works again, the old box is out.
- docs/deploy/enroll.md: how to add a site, a gateway and a person's device, also for Windows, macOS and phones.

**Done when:** the test is green in CI and the guide was followed once in the lab.

**Out of scope:** real devices.
