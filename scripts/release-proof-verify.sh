#!/usr/bin/env bash
# Checks the committed proof of a passed held-out run before a minor release.
#
#   release-proof-verify.sh PROOF_FILE VERSION
#
# The held-out corpora and their ledger are private, so CI never runs them. The maintainer writes
# the result of the scored run into PROOF_FILE (eval/release-proof.json) and commits it through a
# reviewed pull request. The file holds no case, id or text of a held-out corpus, only pass or
# fail per floor:
#
#   {"schema": 1, "release_line": "0.2", "frozen_commit": "<40 hex>", "result": "passed",
#    "floors": {"F1": "pass", "F2": "pass", "F3": "pass", "F4": "pass", "F5": "pass", "F6": "pass"}}
#
# The proof counts for VERSION when release_line is its major.minor (an old proof cannot cover a
# new line), the frozen commit is an ancestor of HEAD, every floor passed and the guarded paths of
# HEAD equal those of the frozen commit (release-frozen-check.sh). Run it on the release head.
# Exit codes: 0 proof holds, 1 proof missing or does not hold, 2 wrong usage or no jq.
set -euo pipefail

FLOORS="F1 F2 F3 F4 F5 F6"
HERE=$(cd "$(dirname "$0")" && pwd)

if [ "$#" -ne 2 ]; then
	echo "usage: $0 PROOF_FILE VERSION" >&2
	exit 2
fi
proof=$1
version=$2
command -v jq >/dev/null || {
	echo "jq is required" >&2
	exit 2
}
if ! printf '%s' "$version" | grep -Eq '^[0-9]+\.[0-9]+\.[0-9]+$'; then
	echo "not a version: $version" >&2
	exit 2
fi
line=${version%.*}

fail() {
	echo "release proof does not hold: $1" >&2
	exit 1
}

[ -f "$proof" ] || fail "$proof does not exist"
jq -e 'type == "object"' "$proof" >/dev/null 2>&1 || fail "$proof is not a JSON object"
# Unknown keys fail, so a field never gets ignored silently.
jq -e '(keys - ["schema","release_line","frozen_commit","result","floors"]) == []' "$proof" >/dev/null ||
	fail "unknown key in $proof"
[ "$(jq -r '.schema // empty' "$proof")" = 1 ] || fail "schema is not 1"
[ "$(jq -r '.release_line // empty' "$proof")" = "$line" ] ||
	fail "release_line is not $line, the proof belongs to another line"
[ "$(jq -r '.result // empty' "$proof")" = passed ] || fail "result is not passed"
jq -e --arg floors "$FLOORS" '(.floors | type == "object") and ((.floors | keys) == ($floors | split(" ") | sort))' "$proof" >/dev/null ||
	fail "floors are not exactly $FLOORS"
for f in $FLOORS; do
	[ "$(jq -r --arg f "$f" '.floors[$f]' "$proof")" = pass ] || fail "floor $f is not pass"
done

frozen=$(jq -r '.frozen_commit // empty' "$proof")
printf '%s' "$frozen" | grep -Eq '^[0-9a-f]{40}$' || fail "frozen_commit is not a full commit hash"
git rev-parse --verify --quiet "$frozen^{commit}" >/dev/null || fail "frozen commit $frozen is not in this history"
git merge-base --is-ancestor "$frozen" HEAD || fail "frozen commit $frozen is not an ancestor of HEAD"
if ! out=$(bash "$HERE/release-frozen-check.sh" "$frozen" 2>&1); then
	echo "$out" >&2
	fail "guarded paths differ from the frozen commit"
fi
echo "release proof holds for $version: frozen commit $frozen, floors $FLOORS passed"
