# peergate

Operations layer and console for a self-hosted [NetBird](https://netbird.io)
network of up to about 1000 devices: install, cold-standby backup and
failover, network/IP planning, device enrollment and fleet health in one place.

peergate does not replace NetBird and does not reimplement its protocol. It
installs and operates an unmodified NetBird deployment and adds what a small
team needs to run it reliably.

| Module | What it does |
| --- | --- |
| Deploy kit | Primary + standby server, PostgreSQL, TLS, systemd services |
| Backup and failover | Encrypted backups, copies on the standby, restore, failover by one command |
| Network plan | Sites, networks and IP blocks in one file; overlap checks; diff, then apply |
| Enrollment | Setup keys, gateway bootstrap |
| Console | Devices, sites, connection type, health, backup state, device keys (TR/EN) |
| Monitoring | Outages, backups, standby, certificates, disks: alerts by e-mail and webhook |

Everything above works in the local lab and in CI. It has not run on real servers
yet; that is the pilot. See [docs/STATUS.md](docs/STATUS.md).

![The overview of the console, in Turkish, with invented sites](docs/images/console.png)

## Documents

- [From an empty server to a reached device](docs/guide.md): begin here ([Türkçe](docs/tr/kilavuz.md))
- [Emergencies](docs/emergencies.md) ([Türkçe](docs/tr/acil-durumlar.md))
- [Failover](docs/deploy/failover.md), [backup and restore](docs/deploy/backup.md), [if something is stolen](docs/security.md)
- [Sites, gateways and devices](docs/deploy/enroll.md), [the network plan](docs/plan.md)
- [Sizing](docs/deploy/sizing.md)
- [Upgrades](docs/deploy/upgrade.md)
- [The console](docs/console.md), [alerts](docs/alerts.md), [services](docs/deploy/systemd.md)

## License

Proprietary, all rights reserved. See [LICENSE](LICENSE). Third-party
software: [THIRD_PARTY.md](THIRD_PARTY.md).
