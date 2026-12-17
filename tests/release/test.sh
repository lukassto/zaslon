#!/usr/bin/env bash
# Tests for scripts/release-version-rule.sh and scripts/release-frozen-check.sh in throwaway
# git repositories. No network.
set -u
HERE=$(cd "$(dirname "$0")" && pwd)
RULE=$HERE/../../scripts/release-version-rule.sh
FROZEN=$HERE/../../scripts/release-frozen-check.sh
WORK=$(mktemp -d)
trap 'rm -rf "$WORK"' EXIT
PASS=0
FAIL=0

git_() { git -c user.name=t -c user.email=t@example.invalid -c commit.gpgsign=false "$@"; }

new_repo() { # name
	mkdir -p "$WORK/$1" && cd "$WORK/$1" || exit 1
	git init -q -b main .
	mkdir -p eval internal/policy
	printf '{\n  ".": "0.1.1"\n}\n' >.release-please-manifest.json
	printf 'gate:\n  guarded:\n    - internal/policy\n    - eval/baselines\n  counter: x\n' >eval/config.yaml
	echo a >internal/policy/a.txt
	git_ add -A && git_ commit -q -m "chore: start"
	git_ tag v0.1.1
}
commit() { git_ commit -q --allow-empty -m "$1"; }

expect() { # name want_exit command...
	local name=$1 want=$2 got
	shift 2
	"$@" >"$WORK/out" 2>&1
	got=$?
	if [ "$got" -eq "$want" ]; then
		PASS=$((PASS + 1))
	else
		FAIL=$((FAIL + 1))
		echo "FAIL $name: exit $got, want $want"
		cat "$WORK/out"
	fi
}

# Squash history: three feats make a minor release fine, two do not, none means patch.
new_repo squash
commit "feat(mcp): a"
commit "feat(policy)!: b"
expect "squash 2 feats" 1 bash "$RULE" pr
commit "feat: c"
expect "squash 3 feats" 0 bash "$RULE" pr

# A Release-As footer pins the version: a patch with two feats is fine, a minor is not.
new_repo release_as
commit "feat(mcp): a"
commit "feat: b"
git_ commit -q --allow-empty -m "chore: release 0.1.2" -m "Release-As: 0.1.2"
expect "release-as patch with 2 feats" 0 bash "$RULE" pr
expect "release-as is reported" 0 bash -c "bash '$RULE' pr | grep -q 'version 0.1.2 (Release-As)'"
git_ commit -q --allow-empty -m "chore: release 0.2.0" -m "Release-As: 0.2.0"
expect "release-as minor with 2 feats" 1 bash "$RULE" pr

new_repo release_as_prose
commit "feat: a"
git_ commit -q --allow-empty -m "chore: note" -m "A line that only mentions \`Release-As: 0.1.2\` is no footer."
expect "release-as in prose does not count" 1 bash "$RULE" pr

new_repo patch
commit "fix: a"
commit "chore: b"
expect "patch only" 0 bash "$RULE" pr

new_repo breaking
commit "fix(policy)!: a"
expect "breaking is a minor bump" 1 bash "$RULE" pr

# Merge-commit history: the feats sit on a side branch, first-parent counting would see none.
new_repo merges
git_ checkout -q -b side
commit "feat: a"
commit "feat: b"
git_ checkout -q main
git_ merge -q --no-ff -m "Merge branch side" side
expect "merge history, 2 feats" 1 bash "$RULE" pr
git_ checkout -q -b side2
commit "feat: c"
git_ checkout -q main
git_ merge -q --no-ff -m "Merge branch side2" side2
expect "merge history, 3 feats" 0 bash "$RULE" pr
expect "merge commit subjects do not count" 0 bash -c "bash '$RULE' pr | grep -q 'feat commits since v0.1.1: 3'"

# Release branch: the manifest decides.
new_repo release
commit "feat: a"
printf '{\n  ".": "0.2.0"\n}\n' >.release-please-manifest.json
git_ commit -q -am "chore(main): release 0.2.0"
expect "release 0.2.0 with 1 feat" 1 bash "$RULE" release
commit "feat: b"
commit "feat: c"
expect "release 0.2.0 with 3 feats" 0 bash "$RULE" release
printf '{\n  ".": "0.1.2"\n}\n' >.release-please-manifest.json
git_ commit -q -am "chore(main): release 0.1.2"
expect "release 0.1.2" 0 bash "$RULE" release

new_repo usage
expect "unknown mode" 2 bash "$RULE" nope
rm -rf .git
expect "no repository" 2 bash "$RULE" pr

# Frozen check.
new_repo frozen
sha=$(git rev-parse HEAD)
expect "frozen equal" 0 bash "$FROZEN" "$sha"
echo b >README.md && git_ add -A && git_ commit -q -m "docs: x"
expect "unguarded change" 0 bash "$FROZEN" "$sha"
echo b >internal/policy/a.txt && git_ commit -q -am "fix: y"
expect "guarded change" 1 bash "$FROZEN" "$sha"
sha=$(git rev-parse HEAD)
echo t >internal/policy/a_test.go && git_ add -A && git_ commit -q -m "test: x"
expect "guarded test file added" 0 bash "$FROZEN" "$sha"
mkdir -p internal/policy/testdata/fuzz && echo d >internal/policy/testdata/fuzz/c && git_ add -A && git_ commit -q -m "test: y"
expect "guarded testdata added" 0 bash "$FROZEN" "$sha"
echo g >internal/policy/b.go && git_ add -A && git_ commit -q -m "fix: z"
expect "guarded code next to tests" 1 bash "$FROZEN" "$sha"
echo c >internal/policy/testdata.go && git_ add -A && git_ commit -q -m "fix: w"
expect "file named like testdata is code" 1 bash "$FROZEN" "$sha"
expect "unknown sha" 2 bash "$FROZEN" deadbeef
expect "no argument" 2 bash "$FROZEN"
git_ rm -q -r internal/policy && git_ commit -q -m "chore: z"
expect "guarded path removed" 1 bash "$FROZEN" "$sha"

echo "release script tests: $PASS passed, $FAIL failed"
[ "$FAIL" -eq 0 ]
