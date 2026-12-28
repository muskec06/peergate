# 01 — Plan schema

**Goal:** One declarative file set describes the wanted network: sites, their LANs, gateways, devices, roles and who may reach what.

**To do**
- Package `internal/plan`: load a directory of YAML files (one organization file, one file per site), merge them, reject unknown keys and duplicates with file and line in the message.
- Contents: overlay address range; roles (become NetBird groups); sites with their LANs, gateway(s) and named devices without a client (PLC, inverter); access rules from roles to roles, sites, site LANs or single devices, with protocol and ports.
- Everything the plan does not name in NetBird stays untouched: the plan owns what it created and nothing else. Decide how ownership is marked (name prefix or description) and record it.
- `peergate plan check <dir>`: prints problems, or a summary; connects to nothing.
- An example plan with two sites in `examples/plan/`, checked by a test.

**Done when:** the example loads, and tests show a clear message for each kind of mistake.

**Out of scope:** address conflicts (02), Terraform (03), NetBird (04), secrets of any kind in plan files.
