# peergate — Claude Code rules

peergate is an operations layer and console on top of an unmodified,
self-hosted NetBird deployment: install, cold-standby backup/failover,
network/IP planning, device enrollment, fleet health. Target: one
organization, up to ~1000 devices, primary + standby VPS. Goal: a professional
product. Details: docs/PROJECT.md (never read end to end, see below).

## Safety (most important rules)
- Development and tests talk ONLY to the local lab (containers started by
  `scripts/lab.sh` or CI). Never to a real server, DNS zone or device.
- Real hosts, domains, tokens and keys live only under `data/` and `.env`,
  which are never committed.
- Actions on real infrastructure (VPS install, DNS change, failover, device
  enrollment) happen only in the pilot phase, in a step where the user gives
  explicit approval in that session.
- Never copy source code from NetBird's AGPL server directories
  (`management/`, `signal/`, `relay/`, `combined/`). Use only the public REST
  API, the official Terraform provider and unmodified official images (D-004).
- Every state-changing call to NetBird goes through one client package
  (`internal/netbird`) and is written to peergate's audit log.
- A failover is never triggered automatically; peergate alerts, a human runs it (D-006).

## Core rules
- NetBird is the source of truth for peers, groups, policies and routes.
  peergate stores only what NetBird does not: sites, IP plan, backup/failover
  state, health history, audit log.
- The network plan is one declarative file set; applying it is diff first,
  then explicit confirm.
- Timestamps are UTC and timezone-aware; the console shows Europe/Istanbul by default.
- All user-facing console text goes through i18n (Turkish and English); no hard-coded strings.
- Single organization (D-005). Do not add tenant/org columns or switching.

## Tools
- Go (version in go.mod), single binary `peergate`, standard library first;
  SQLite for peergate's own state.
- Web console: React + TypeScript + Vite in `web/`, built and embedded into the binary (from Phase 4).
- Lab and deploy: Docker Compose; NetBird server with PostgreSQL.
- CI: GitHub Actions (`.github/workflows/ci.yml`).

## Commands
- bash scripts/setup.sh        (container is ephemeral: run at the START of every session)
- go build ./... ; go vet ./... ; gofmt -l . ; go test ./... 
- scripts/lab.sh up|down|status|logs [service]  (local lab; log in /tmp/lab.log, API URL and token in data/lab/lab.env)
- go vet -tags lab ./... ; go test -tags lab ./...  (tests need the lab; only in the step that says so and at phase gates)
- go vet -tags install ./... ; scripts/install-test.sh  (clean install of a rendered deployment, about 1 minute; log in /tmp/install-test.log)
- scripts/failover-test.sh  (primary and standby on one machine, about 1 minute; log in /tmp/failover-test.log)
- scripts/fault-test.sh [command numbers]  (kills a failover and a restore at every docker command, about 6 minutes; log in /tmp/fault-test.log)
- scripts/upgrade-test.sh  (from the NetBird version before to the current one and back, about 1 minute; log in /tmp/upgrade-test.log)
- scripts/server-test.sh  (the first server of the pilot with a played Cloudflare and Let's Encrypt, about 1.5 minutes; needs npm ci in web/; log in /tmp/server-test.log)
- scripts/standby-test.sh  (the standby of the pilot beside the primary: SSH, copies, timers, console, mail, power cut, about 2.5 minutes; needs the built console; log in /tmp/standby-test.log; not at the same time as server-test.sh)
- scripts/site-test.sh  (the first site of the pilot: plan, gateway and notebook behind routers, limits, the line of the site fails, about 3 minutes; needs the built console; log in /tmp/site-test.log; not at the same time as server-test.sh and standby-test.sh)
- scripts/drill-test.sh [300s]  (the failover drill of the pilot with DNS, a site, a notebook and a phone, about 5 minutes, with 300s and the times of real clients about 20; needs the built console; log in /tmp/drill-test.log; not at the same time as the three tests before)
- scripts/carrier-test.sh [long]  (a site behind a played mobile carrier, directly and over each relay, about 5 minutes, with long and good numbers about 9; needs the built console; log in /tmp/carrier-test.log; not at the same time as the four tests before)
- scripts/rollout-test.sh  (groups of 5, 20 and 100 devices, a lost device, a restore, a group taken back, about 6 minutes, 4 GB of memory; needs the built console; log in /tmp/rollout-test.log; not at the same time as the five tests before)
- The tests from upgrade-test.sh to rollout-test.sh and load-test.sh remove their containers when they pass; after a failure or with KEEP=1 they leave them stopped (1.3 GB for each server)
- scripts/plan-test.sh ; scripts/same-lan-test.sh ; scripts/serve-test.sh  (need the lab; about 10 seconds each; logs in /tmp/<name>-test.log)
- cd web && npm run check && npm test && npm run build  (console; the build goes into internal/web/dist, which is not committed)
- scripts/enroll-test.sh  (keys, gateways and notebooks from end to end, and gateways taken back, 1 minute; needs the lab after plan-test.sh and serve-test.sh)
- scripts/load-test.sh [devices [clients]]  (NetBird and peergate with 100 to 1000 devices, 1 to 2 minutes, not in CI; log in /tmp/load-test.log)
- scripts/outage-test.sh stop|silent|always [minutes]  (measures an outage, not in CI)
- scripts/weekly-check.py  (new versions and vulnerabilities of all images, 1 to 2 minutes, 5 GB of disk; weekly in .github/workflows/weekly.yml; known findings in scripts/weekly-known.txt)
- python3 scripts/progress.py  (progress summary; raw data for reports)

## Session routine

### Reading order (only these)
1. docs/STATUS.md — next step and the latest handover notes
2. docs/DECISIONS.md — permanent decisions
3. docs/steps/<phase>/<NN>-*.md — the step definition
4. Code files named in the handover note and the files you will touch
Do not read docs/PROJECT.md end to end; grep the section you need. Do not scan the whole repo.

### One step
- Each session does ONE step. Do not touch the step file's "Out of scope".
- If a step is too big for one session, split the step file into NNa/NNb, add
  both to STATUS, and do only NNa.
- When unsure, take the most reasonable option, write it in the handover note
  and continue. A choice with lasting effect also goes into DECISIONS.md.
- Stop and ask only for product, cost or external-service decisions
  (accounts, paid services, licenses) and for anything touching real infrastructure.

### Token discipline
- Read files in a targeted way (grep, line ranges); do not re-read a file.
- Quiet test and lint flags; write long logs to a file under /tmp and look only
  at the tail or the errors. Do not use runbrief in this repo.
- Do not read large files (lock files, dumps, build output, container logs);
  use a short command that counts or summarizes.
- NetBird facts (API fields, config keys, versions) change: check the official
  docs for the exact item instead of trusting memory, and record the checked
  version in the handover note.
- Final message to the user: Turkish, at most 10 lines: what was done, test
  status, commit hash, next step. Name only what changed, not file contents.

### main is always green
- Push to main only when build, vet, gofmt and tests are clean (web steps:
  tsc + vitest too). No pull requests.
- After a step: test + lint -> commit -> `git push origin main`, then confirm
  the GitHub Actions run for that commit is green.

### Unfinished step
If context is running out or a problem cannot be solved, before stopping:
- Tests green: commit + push main; mark the step "partial" in STATUS.
- Tests red: commit + push to branch `wip/<step-name>`; on main update only
  STATUS ("partial, code on wip/<step-name>").
- In both cases write the "Remaining" list in the handover note.

### Handover note (after every step, in STATUS.md, at most 8 lines)
```
### <step-name> — done|partial (<commit-hash>)
- What exists: <file/module> (<key function/type>), ...
- Next step will use: <interface/signature>
- Run: <one command>
- Decision: <if any; if permanent also in DECISIONS.md>
- Open/problem: <if any>
- Remaining: <only for a partial step>
```

### STATUS.md upkeep (limit growth)
- STATUS.md keeps only the current phase table, the LAST 3 handover notes and
  "Tried and rejected" (max 5 lines: approach that did not work + why).
- Older handover notes move to docs/history/<phase>.md; the phase table too when the phase ends.
- The gate step of a phase writes the step files of the next phase from
  docs/PROJECT.md and puts their table into STATUS.md.

### DECISIONS.md
- One line per decision: `D-NNN | date | step | decision | reason (short)`.
- A changed decision is not deleted; append "-> replaced by D-MMM".
- Past 60 lines, move replaced decisions to docs/history/decisions-archive.md.

### Reporting
- At every phase end (mandatory), after every 4 completed steps, or when the user asks for a report.
- docs/reports/YYYY-MM-DD-<phase>-<interim|phase-end>.md, at most 40 lines,
  in the format of docs/reports/TEMPLATE.md. Raw data: `python3 scripts/progress.py`.
- A report is not a separate session; it goes into the same push as the step that triggered it.

### Language
- Everything in the repository is English: code, comments, commits, docs,
  STATUS, decisions, reports. Console UI text is Turkish and English via i18n.
- Messages to the user are Turkish.

## Current phase
Phase 8 — Pilot (real infrastructure).
