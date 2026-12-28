# Phase 6

## Handover notes

### phase-6/01-health-checks — done (b375399)
- What exists: internal/health (`Checker`, `Finding`, `Problem`, severities), internal/store/health.go (`SaveFindings`, `Problems`), `/api/v1/health`, src/pages/Health.tsx, `peergate serve --problem-delay`.
- Next step will use: table `problems` (since, open, gone, closed) as the base for alerts.
- Run: `go test ./internal/health ./internal/store ; scripts/serve-test.sh`
- Decision: D-037; the relay is a step of its own (01b), because it changes the deployment.
