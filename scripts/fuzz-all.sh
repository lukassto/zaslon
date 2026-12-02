#!/usr/bin/env bash
# Runs every Go fuzz target of every package for FUZZTIME (default 30s) each.
# CI runs the same loop in .github/workflows/fuzz.yml. A crash makes the script
# fail, and Go saves the crashing input under testdata/fuzz of that package.
#
#   FUZZTIME=2m scripts/fuzz-all.sh
set -euo pipefail
cd "$(dirname "$0")/.."

fuzztime="${FUZZTIME:-30s}"

for pkg in $(go list ./...); do
  for target in $(go test "$pkg" -list '^Fuzz' | grep '^Fuzz' || true); do
    echo "== $pkg $target"
    go test "$pkg" -run '^$' -fuzz "^${target}\$" -fuzztime "$fuzztime"
  done
done
