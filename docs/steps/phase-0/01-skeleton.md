# 01 — Skeleton

**Goal:** An empty but working Go module, CLI, setup script and CI.

**To do**
- `go.mod` (module `github.com/muskec06/peergate`), `cmd/peergate` with `version` and `help`; other subcommands (`init`, `backup`, `restore`, `failover`, `plan`, `serve`) print "not implemented yet" and exit non-zero.
- `internal/version`, `internal/cli` with tests.
- `scripts/setup.sh` (idempotent, at most 10 lines of output, detail in /tmp/setup.log), `scripts/progress.py`.
- `.github/workflows/ci.yml`: build, vet, gofmt check, tests on push.
- LICENSE, THIRD_PARTY.md, README, docs structure.

**Done when:** `bash scripts/setup.sh`, `go vet ./...`, `gofmt -l .` (empty), `go test ./...` are clean; pushed; Actions green.

**Out of scope:** NetBird, containers, web.
