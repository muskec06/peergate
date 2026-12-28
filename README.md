# peergate

Operations layer and console for a self-hosted [NetBird](https://netbird.io)
network of up to about 1000 devices: install, cold-standby backup and
failover, network/IP planning, device enrollment and fleet health in one place.

peergate does not replace NetBird and does not reimplement its protocol. It
installs and operates an unmodified NetBird deployment and adds what a small
team needs to run it reliably.

| Module | What it does |
| --- | --- |
| Deploy kit | Primary + standby server, PostgreSQL, TLS, hardening |
| Backup and failover | Scheduled backup, restore, failover script and drill |
| Network plan | Sites, networks and IP blocks in one file; overlap checks; Terraform export |
| Enrollment | Setup keys, gateway bootstrap |
| Console | Devices, sites, connection type, health, backup state, plan diff (TR/EN) |
| Monitoring | Outage, backup failure and relay-fallback alerts |

Status: early development. See [docs/STATUS.md](docs/STATUS.md).

## License

Proprietary, all rights reserved. See [LICENSE](LICENSE). Third-party
software: [THIRD_PARTY.md](THIRD_PARTY.md).
