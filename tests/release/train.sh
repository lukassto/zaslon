#!/usr/bin/env bash
# Tests for scripts/release-train.sh and scripts/release-proof-verify.sh in throwaway git
# repositories with a local bare "origin" and a fake `gh`. No network.
set -u
HERE=$(cd "$(dirname "$0")" && pwd)
TRAIN=$HERE/../../scripts/release-train.sh
PROOF=$HERE/../../scripts/release-proof-verify.sh
WORK=$(mktemp -d)
trap 'rm -rf "$WORK"' EXIT
PASS=0
FAIL=0

git_() { git -c user.name=t -c user.email=t@example.invalid -c commit.gpgsign=false "$@"; }
commit() { git_ commit -q --allow-empty -m "$1"; }

# The fake gh answers `pr view` from $FAKE/pr.json and `api .../check-runs` from
# $FAKE/checks.json, applying the --jq filter it is given.
mkdir -p "$WORK/bin" "$WORK/fake"
cat >"$WORK/bin/gh" <<'GH'
#!/usr/bin/env bash
case "$1 $2" in
"pr view") cat "$FAKE/pr.json" ;;
"api repos/"*)
	filter=
	while [ "$#" -gt 0 ]; do
		if [ "$1" = --jq ]; then filter=$2; fi
		shift
	done
	jq -r "$filter" "$FAKE/checks.json"
	;;
*) echo "fake gh: unexpected $*" >&2; exit 9 ;;
esac
GH
chmod +x "$WORK/bin/gh"
export FAKE=$WORK/fake GH_REPO=example/repo PATH="$WORK/bin:$PATH"
# The test tags are minutes old: no gap, except in the test of the gap itself.
export RELEASE_TRAIN_MIN_GAP_HOURS=0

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
expect_out() { # name pattern: the last output matches
	if grep -q -- "$2" "$WORK/out"; then PASS=$((PASS + 1)); else
		FAIL=$((FAIL + 1))
		echo "FAIL $1: output lacks $2"
		cat "$WORK/out"
	fi
}

# new_repo NAME: bare origin, a clone at WORK/NAME with main at v0.1.1 and a guarded path.
new_repo() {
	git init -q --bare -b main "$WORK/$1.git"
	git clone -q "$WORK/$1.git" "$WORK/$1" 2>/dev/null
	cd "$WORK/$1" || exit 1
	git_ checkout -q -b main
	mkdir -p eval internal/policy
	printf '{\n  ".": "0.1.1"\n}\n' >.release-please-manifest.json
	printf 'gate:\n  guarded:\n    - internal/policy\n  counter: x\n' >eval/config.yaml
	echo a >internal/policy/a.txt
	git_ add -A && git_ commit -q -m "chore: start"
	git_ tag v0.1.1
	git_ push -q origin main v0.1.1
}

# release_pr NAME VERSION: a release-please branch on origin with the manifest at VERSION, and the
# pull request files that the fake gh reports.
release_pr() {
	git_ checkout -q -b "release-please--branches--main" main
	printf '{\n  ".": "%s"\n}\n' "$1" >.release-please-manifest.json
	echo "## $1" >CHANGELOG.md
	git_ add -A && git_ commit -q -m "chore(main): release $1"
	git_ push -q origin HEAD:refs/heads/release-please--branches--main
	sha=$(git rev-parse HEAD)
	git -C "$WORK/$NAME.git" update-ref refs/pull/7/head "$sha"
	git_ checkout -q main
	set_pr OPEN main release-please--branches--main false "autorelease: pending" "$sha" CHANGELOG.md .release-please-manifest.json
	set_checks success success
}

set_pr() { # state base branch cross label sha files...
	local state=$1 base=$2 branch=$3 cross=$4 label=$5 sha=$6
	shift 6
	jq -n --arg s "$state" --arg b "$base" --arg h "$branch" --argjson c "$cross" --arg l "$label" --arg o "$sha" \
		'{state:$s,baseRefName:$b,headRefName:$h,isCrossRepository:$c,headRefOid:$o,labels:[{name:$l}],files:($ARGS.positional|map({path:.}))}' \
		--args "$@" >"$FAKE/pr.json"
}
set_checks() { # gate-conclusion rule-conclusion ("none" leaves the check out)
	jq -n --arg g "$1" --arg r "$2" '{check_runs:([
		(if $g != "none" then {id:1,name:"gate",conclusion:$g} else empty end),
		(if $r != "none" then {id:2,name:"version-rule",conclusion:$r} else empty end),
		{id:3,name:"lint",conclusion:"success"}])}' >"$FAKE/checks.json"
}
write_proof() { # frozen line [result]
	jq -n --arg f "$1" --arg l "$2" --arg r "${3:-passed}" '{schema:1,release_line:$l,frozen_commit:$f,result:$r,
		floors:{F1:"pass",F2:"pass",F3:"pass",F4:"pass",F5:"pass",F6:"pass"}}' >eval/release-proof.json
}

# --- assess: patch releases ---------------------------------------------------------------
NAME="patch"
new_repo patch
commit "fix: a"
git_ push -q origin main
release_pr 0.1.2
expect "patch release is merged" 0 bash "$TRAIN" assess 7
expect_out "patch bump reported" '^bump=patch$'
expect_out "version reported" '^version=0.1.2$'

set_checks failure success
expect "failed gate holds" 10 bash "$TRAIN" assess 7
set_checks none success
expect "missing gate holds" 10 bash "$TRAIN" assess 7
set_checks success skipped
expect "skipped version-rule holds" 10 bash "$TRAIN" assess 7
set_checks success none
expect "missing version-rule holds" 10 bash "$TRAIN" assess 7
set_checks success success
expect "green again" 0 bash "$TRAIN" assess 7
expect "a release within the gap holds" 10 env RELEASE_TRAIN_MIN_GAP_HOURS=20 bash "$TRAIN" assess 7
expect_out "the gap is named" 'waits 20 hours between releases'

sha=$(jq -r .headRefOid "$FAKE/pr.json")
set_pr CLOSED main release-please--branches--main false "autorelease: pending" "$sha" CHANGELOG.md
expect "closed pull request holds" 10 bash "$TRAIN" assess 7
set_pr OPEN main release-please--branches--main true "autorelease: pending" "$sha" CHANGELOG.md
expect "fork pull request is refused" 1 bash "$TRAIN" assess 7
set_pr OPEN next release-please--branches--main false "autorelease: pending" "$sha" CHANGELOG.md
expect "wrong base is refused" 1 bash "$TRAIN" assess 7
set_pr OPEN main feature/x false "autorelease: pending" "$sha" CHANGELOG.md
expect "wrong branch is refused" 1 bash "$TRAIN" assess 7
set_pr OPEN main release-please--branches--main false "bug" "$sha" CHANGELOG.md
expect "missing label is refused" 1 bash "$TRAIN" assess 7
set_pr OPEN main release-please--branches--main false "autorelease: pending" "$sha" CHANGELOG.md scripts/release-train.sh
expect "extra changed file is refused" 1 bash "$TRAIN" assess 7
set_pr OPEN main release-please--branches--main false "autorelease: pending" "$sha" CHANGELOG.md eval/release-proof.json
expect "a proof riding along is refused" 1 bash "$TRAIN" assess 7
set_pr OPEN main release-please--branches--main false "autorelease: pending" 0000000000000000000000000000000000000000 CHANGELOG.md
expect "head that moved holds" 10 bash "$TRAIN" assess 7
expect "no argument" 2 bash "$TRAIN" assess
expect "unknown command" 2 bash "$TRAIN" nope

# --- assess: minor releases ---------------------------------------------------------------
NAME=minor
new_repo minor
commit "feat(a): a"
commit "feat(b): b"
git_ push -q origin main
release_pr 0.2.0
expect "minor with 2 feats holds (version rule)" 10 bash "$TRAIN" assess 7

NAME=minor3
new_repo minor3
commit "feat(a): a"
commit "feat(b): b"
commit "feat(c): c"
git_ push -q origin main
release_pr 0.2.0
expect "minor without proof holds" 10 bash "$TRAIN" assess 7
expect_out "hold names the proof" 'needs a proof'

# The proof is committed on main, before the release branch is cut.
NAME=minorproof
new_repo minorproof
commit "feat(a): a"
commit "feat(b): b"
commit "feat(c): c"
frozen=$(git rev-parse HEAD)
write_proof "$frozen" 0.2
git_ add -A && git_ commit -q -m "chore(eval): record the held-out result"
git_ push -q origin main
release_pr 0.2.0
expect "minor with proof is merged" 0 bash "$TRAIN" assess 7
expect_out "minor bump reported" '^bump=minor$'

NAME=minorold
new_repo minorold
commit "feat(a): a"
commit "feat(b): b"
commit "feat(c): c"
frozen=$(git rev-parse HEAD)
write_proof "$frozen" 0.1
git_ add -A && git_ commit -q -m "chore(eval): record"
git_ push -q origin main
release_pr 0.2.0
expect "proof of another line holds" 10 bash "$TRAIN" assess 7

# --- proof verifier -----------------------------------------------------------------------
new_repo proof
commit "feat: a"
frozen=$(git rev-parse HEAD)
write_proof "$frozen" 0.2
expect "proof holds" 0 bash "$PROOF" eval/release-proof.json 0.2.0
expect "proof holds for a later patch of the line" 0 bash "$PROOF" eval/release-proof.json 0.2.3
expect "proof of another line" 1 bash "$PROOF" eval/release-proof.json 0.3.0
expect "missing file" 1 bash "$PROOF" nope.json 0.2.0
write_proof "$frozen" 0.2 failed
expect "result not passed" 1 bash "$PROOF" eval/release-proof.json 0.2.0
write_proof "$frozen" 0.2
jq '.floors.F3 = "fail"' eval/release-proof.json >p.json && mv p.json eval/release-proof.json
expect "one floor failed" 1 bash "$PROOF" eval/release-proof.json 0.2.0
write_proof "$frozen" 0.2
jq 'del(.floors.F6)' eval/release-proof.json >p.json && mv p.json eval/release-proof.json
expect "a floor missing" 1 bash "$PROOF" eval/release-proof.json 0.2.0
write_proof "$frozen" 0.2
jq '.note = "x"' eval/release-proof.json >p.json && mv p.json eval/release-proof.json
expect "unknown key" 1 bash "$PROOF" eval/release-proof.json 0.2.0
echo '[]' >eval/release-proof.json
expect "not an object" 1 bash "$PROOF" eval/release-proof.json 0.2.0
write_proof "abc123" 0.2
expect "short hash" 1 bash "$PROOF" eval/release-proof.json 0.2.0
write_proof "0000000000000000000000000000000000000000" 0.2
expect "unknown commit" 1 bash "$PROOF" eval/release-proof.json 0.2.0
write_proof "$frozen" 0.2
orphan=$(git commit-tree "$(git rev-parse "HEAD^{tree}")" -m orphan)
write_proof "$orphan" 0.2
expect "frozen commit not an ancestor" 1 bash "$PROOF" eval/release-proof.json 0.2.0
write_proof "$frozen" 0.2
echo changed >internal/policy/a.txt && git_ commit -q -am "fix: guarded"
expect "guarded paths changed after the freeze" 1 bash "$PROOF" eval/release-proof.json 0.2.0
expect "bad version" 2 bash "$PROOF" eval/release-proof.json 0.2
expect "no arguments" 2 bash "$PROOF"

# --- tag-bump -----------------------------------------------------------------------------
new_repo tags
for t in v0.1.0 v0.1.2 v0.2.0 v0.10.0 v1.0.0 v1.0.1; do
	commit "chore: $t"
	git_ tag "$t"
done
expect "patch tag" 0 bash "$TRAIN" tag-bump v0.1.2
expect_out "patch" '^patch$'
bump() { bash "$TRAIN" tag-bump "$1" 2>/dev/null; }
check_bump() { # tag want
	if [ "$(bump "$1")" = "$2" ]; then PASS=$((PASS + 1)); else
		FAIL=$((FAIL + 1))
		echo "FAIL tag-bump $1: got $(bump "$1"), want $2"
	fi
}
check_bump v0.1.1 patch
check_bump v0.2.0 minor
check_bump v0.10.0 minor
check_bump v1.0.0 major
check_bump v1.0.1 patch
check_bump v0.1.0 minor # the first tag has nothing before it: fail closed
check_bump v9.9.9 minor # an unknown tag has no predecessor
check_bump "v0.1.2; rm -rf" minor
check_bump main minor
expect "tag-bump needs a tag" 2 bash "$TRAIN" tag-bump

# --- fast-forward -------------------------------------------------------------------------
new_repo ff
git_ push -q origin main:next
expect "equal branches" 0 bash "$TRAIN" fast-forward
commit "fix: release commit on main"
git_ push -q origin main
expect "pure fast-forward" 0 bash "$TRAIN" fast-forward
if [ "$(git -C "$WORK/ff.git" rev-parse next)" = "$(git -C "$WORK/ff.git" rev-parse main)" ]; then PASS=$((PASS + 1)); else
	FAIL=$((FAIL + 1))
	echo "FAIL fast-forward did not move next"
fi
git_ checkout -q -b work main
commit "feat: new work on next"
git_ push -q origin work:next
git_ checkout -q main
commit "fix: another release commit"
git_ push -q origin main
before=$(git -C "$WORK/ff.git" rev-parse next)
expect "diverged branches stop" 3 bash "$TRAIN" fast-forward
if [ "$(git -C "$WORK/ff.git" rev-parse next)" = "$before" ]; then PASS=$((PASS + 1)); else
	FAIL=$((FAIL + 1))
	echo "FAIL diverged next was moved"
fi
cat >"$WORK/ff.git/hooks/update" <<'HOOK'
#!/bin/sh
[ "$1" = refs/heads/next ] && exit 1
exit 0
HOOK
chmod +x "$WORK/ff.git/hooks/update"
git -C "$WORK/ff.git" update-ref refs/heads/next "$(git -C "$WORK/ff.git" rev-parse main~1)"
expect "rejected push is reported" 1 bash "$TRAIN" fast-forward

echo "release train tests: $PASS passed, $FAIL failed"
[ "$FAIL" -eq 0 ]
