# Phase 5 — Enrollment and gateways (finished 2026-12-28)

| Step | Status | Commit |
| --- | --- | --- |
| [01-setup-keys](../steps/phase-5/01-setup-keys.md) | done | d87cb7e |
| [02-gateway-script](../steps/phase-5/02-gateway-script.md) | done | c7c328e |
| [03-enrollment-test](../steps/phase-5/03-enrollment-test.md) | done | c7c328e |
| [04-gate](../steps/phase-5/04-gate.md) | done | 65dacaa |

## Handover notes

### phase-5/04-gate — done (65dacaa)
- What exists: step files in docs/steps/phase-6, phase report, Phase 5 table and notes in docs/history/phase-5.md; review of the key handling: the script now cleans up after Ctrl-C too.
- Next step will use: `readiness.Report.Problems`, `Device.Missing`, `inventory.Source.Problem`; relay metrics on port 9090 of the NetBird server.
- Run: `scripts/enroll-test.sh`
- Decision: none.

### phase-5/03-enrollment-test — done (c7c328e)
- What exists: scripts/enroll-test.sh, deploy/enroll-test (bare Debian 12 and Alpine 3.22), profile `enroll` in deploy/lab, docs/deploy/enroll.md.
- Next step will use: nothing new.
- Run: `scripts/enroll-test.sh` (after plan-test.sh and serve-test.sh)
- Decision: none.
- Open/problem: the lab has no kernel WireGuard; NetBird documents no steps for iPhone; a replaced gateway has to be deleted by hand.

### phase-5/02-gateway-script — done (c7c328e)
- What exists: internal/enroll/gateway.sh.tmpl (check, install, status, remove), `enroll.GatewayScript`, `peergate gateway script <dir> <site>`, `deploy.NetBirdVersion`.
- Next step will use: the script reads the key from stdin; `NETBIRD_TARBALL` replaces the download.
- Run: `scripts/enroll-test.sh`
- Decision: D-036.
- Open/problem: `remove` has never run, neither here nor in CI; test it before the pilot. The checksums in gateway.go belong to NetBird 0.86.0 and change with versions.env.

### phase-5/01-setup-keys — done (d87cb7e)
- What exists: internal/enroll/keys.go (`NewKey`, `Keys`, `Revoke`), `peergate key gateway|role|list|revoke`.
- Next step will use: `peergate key gateway <site>` writes only the key to stdout.
- Run: `go test ./internal/enroll`
- Decision: D-035.
- Open/problem: used and revoked keys are refused in the lab; an expired one is not tested, because NetBird makes no key for less than a day.
