#!/usr/bin/env bash
# Session setup for an ephemeral container. Idempotent; details in /tmp/setup.log.
set -u
log=/tmp/setup.log
: > "$log"
cd "$(dirname "$0")/.."
fail=0
if command -v go >/dev/null 2>&1; then
  echo "go: $(go version | awk '{print $3}')"
  go mod download >>"$log" 2>&1 || { echo "go mod download failed (see $log)"; fail=1; }
  go build ./... >>"$log" 2>&1 && echo "build: ok" || { echo "build failed (see $log)"; fail=1; }
else
  echo "go: MISSING (required)"; fail=1
fi
if command -v docker >/dev/null 2>&1 && docker info >>"$log" 2>&1; then
  echo "docker: ok (lab tests can run locally)"
else
  echo "docker: not usable here (lab tests run in GitHub Actions only)"
fi
exit "$fail"
