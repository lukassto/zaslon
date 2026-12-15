#!/usr/bin/env bash
# Fails when a guarded path differs between HEAD and the frozen commit.
#
#   release-frozen-check.sh FROZEN_SHA
#
# The guarded paths are `gate.guarded` in eval/config.yaml of HEAD. A held-out result only
# counts for a release whose guarded paths equal those of the frozen commit. Test files
# (`*_test.go`) and `testdata` directories are left out of the comparison: Go never builds them
# into the binary, so they cannot change what was measured, and a test that only fails on
# another platform can be fixed without voiding the result. The ledger of frozen commits is
# private, so this runs on a maintainer machine, not in CI.
# Exit codes: 0 equal, 1 differs, 2 wrong usage or no guarded paths.
set -euo pipefail

if [ "$#" -ne 1 ]; then
	echo "usage: $0 FROZEN_SHA" >&2
	exit 2
fi
frozen=$1
git rev-parse --verify --quiet "$frozen^{commit}" >/dev/null || {
	echo "not a commit: $frozen" >&2
	exit 2
}

# The list items between `guarded:` and the next key of the gate block.
paths=()
while IFS= read -r line; do paths+=("$line"); done < <(awk '
	/^[^ #]/ { in_gate = ($0 ~ /^gate:/); in_list = 0; next }
	in_gate && /^  guarded:/ { in_list = 1; next }
	in_gate && in_list && /^    - / { sub(/^    - */, ""); print; next }
	in_gate && /^  [^ ]/ { in_list = 0 }
' eval/config.yaml)
if [ "${#paths[@]}" -eq 0 ]; then
	echo "no gate.guarded paths in eval/config.yaml" >&2
	exit 2
fi

changed=$(git diff --name-status "$frozen" HEAD -- "${paths[@]}" \
	':(exclude,glob)**/*_test.go' ':(exclude,glob)**/testdata/**')
if [ -n "$changed" ]; then
	echo "guarded paths differ from the frozen commit $frozen:" >&2
	printf '%s\n' "$changed" >&2
	exit 1
fi
echo "guarded paths equal the frozen commit $frozen (${#paths[@]} paths, test files and testdata left out)"
