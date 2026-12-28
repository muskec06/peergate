# Phase 5 — Enrollment and gateways (finished 2026-12-28)

| Step | Status | Commit |
| --- | --- | --- |
| [01-setup-keys](../steps/phase-5/01-setup-keys.md) | done | d87cb7e |
| [02-gateway-script](../steps/phase-5/02-gateway-script.md) | done | c7c328e |
| [03-enrollment-test](../steps/phase-5/03-enrollment-test.md) | done | c7c328e |
| [04-gate](../steps/phase-5/04-gate.md) | done | 65dacaa |

## Handover notes

### phase-5/01-setup-keys — done (d87cb7e)
- What exists: internal/enroll/keys.go (`NewKey`, `Keys`, `Revoke`), `peergate key gateway|role|list|revoke`.
- Next step will use: `peergate key gateway <site>` writes only the key to stdout.
- Run: `go test ./internal/enroll`
- Decision: D-035.
- Open/problem: used and revoked keys are refused in the lab; an expired one is not tested, because NetBird makes no key for less than a day.
