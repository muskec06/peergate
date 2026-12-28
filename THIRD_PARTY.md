# Third-party software

peergate does not contain or modify third-party server code. It drives other
software through public interfaces only.

| Software | How peergate uses it | Its license |
| --- | --- | --- |
| NetBird (management, signal, relay) | Unmodified official container images, REST API | AGPL-3.0 |
| NetBird client | Unmodified official packages/images | BSD-3-Clause |
| NetBird Terraform provider | Generated configuration consumed by it | see upstream |
| OpenTofu | Unmodified program or official image, run by `peergate plan apply` | MPL-2.0 |
| go.yaml.in/yaml/v3 | Go library, reads the network plan | MIT and Apache-2.0 |
| modernc.org/sqlite and what it needs | Go library, database of peergate | BSD-3-Clause; SQLite is in the public domain; go-humanize and go-isatty MIT |
| React | Built into the console | MIT |
| Vite, TypeScript, Vitest, Testing Library, jsdom, playwright-core | Build and test of the console only | MIT, Apache-2.0 |
| PostgreSQL | Unmodified official image | PostgreSQL License |
| age (filippo.io/age, filippo.io/hpke, golang.org/x) | Go libraries, encryption of backups | BSD-3-Clause |

Rule (D-004): never copy source from NetBird's `management/`, `signal/`,
`relay/` or `combined/` directories into this repository. Go and npm
dependencies are listed in `go.mod` and `web/package.json`.
