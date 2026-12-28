# Third-party software

peergate does not contain or modify third-party server code. It drives other
software through public interfaces only.

| Software | How peergate uses it | Its license |
| --- | --- | --- |
| NetBird (management, signal, relay) | Unmodified official container images, REST API | AGPL-3.0 |
| NetBird client | Unmodified official packages/images | BSD-3-Clause |
| NetBird Terraform provider | Generated configuration consumed by it | see upstream |
| PostgreSQL | Unmodified official image | PostgreSQL License |
| age (filippo.io/age, filippo.io/hpke, golang.org/x) | Go libraries, encryption of backups | BSD-3-Clause |

Rule (D-004): never copy source from NetBird's `management/`, `signal/`,
`relay/` or `combined/` directories into this repository. Go and npm
dependencies are listed in `go.mod` and `web/package.json` once they exist.
