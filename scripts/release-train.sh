#!/usr/bin/env bash
# Decisions of the weekly release train (.github/workflows/release-train.yml).
#
#   release-train.sh assess PR_NUMBER   may the train merge this release pull request?
#   release-train.sh tag-bump TAG       patch, minor or major: TAG against the tag before it
#   release-train.sh fast-forward       move next to main when that is a pure fast-forward
#
# assess prints key=value lines (pr, sha, version, bump) on stdout. Exit codes: 0 merge it,
# 10 hold (a normal wait: pull request closed, checks not green, minor without proof), 1 refuse
# (the pull request is not what release-please makes), 2 wrong usage or missing tool.
# fast-forward: 0 done or already equal, 3 not a pure fast-forward (the caller opens an issue),
# 1 the push was rejected. It never forces.
#
# assess checks out the pull request head, so the workflow runs a copy of this directory taken
# before (bash reads a script while it runs). It needs gh, jq, a clone with all tags and GH_REPO.
set -euo pipefail

# What a release pull request may change. A proof of a held-out run or a script riding along
# would let the pull request vouch for itself.
ALLOWED_FILES=(CHANGELOG.md .release-please-manifest.json)
RELEASE_LABEL="autorelease: pending"
BRANCH_PREFIX="release-please--"
BASE=main
# Checks that must be green on the head: the one required gate, and the version rule job, which
# only runs in the full tier (a skipped one is not green).
REQUIRED_CHECKS=(gate version-rule)
MINOR_PROOF=eval/release-proof.json
# Hours that must pass since the last release before the train merges the next one, so that a
# promotion merged soon after a release does not publish a second version the same day.
MIN_GAP_HOURS=${RELEASE_TRAIN_MIN_GAP_HOURS:-20}

HERE=$(cd "$(dirname "$0")" && pwd)

hold() {
	echo "hold: $1" >&2
	exit 10
}
refuse() {
	echo "refuse: $1" >&2
	exit 1
}
usage() {
	echo "usage: $0 assess PR_NUMBER | tag-bump TAG | fast-forward" >&2
	exit 2
}
need() {
	command -v "$1" >/dev/null || {
		echo "$1 is required" >&2
		exit 2
	}
}

# bump_of OLD NEW: both x.y.z without the v.
bump_of() {
	local o=$1 n=$2
	if [ "${o%%.*}" != "${n%%.*}" ]; then
		echo major
	elif [ "$(echo "$o" | cut -d. -f2)" != "$(echo "$n" | cut -d. -f2)" ]; then
		echo minor
	else
		echo patch
	fi
}

# The tag below TAG in version order. Anything unexpected prints minor, which keeps the manual
# approval, so this fails closed.
tag_bump() {
	local tag=$1 prev
	printf '%s' "$tag" | grep -Eq '^v[0-9]+\.[0-9]+\.[0-9]+$' || {
		echo minor
		return
	}
	prev=$(git tag --list 'v*' --sort=-v:refname | grep -E '^v[0-9]+\.[0-9]+\.[0-9]+$' |
		awk -v t="$tag" 'f { print; exit } $0 == t { f = 1 }') || true
	if [ -z "$prev" ]; then
		echo minor
		return
	fi
	bump_of "${prev#v}" "${tag#v}"
}

# The conclusion of the newest run of a check on a commit, or none.
check_conclusion() { # sha name
	gh api "repos/$GH_REPO/commits/$1/check-runs?per_page=100" \
		--jq ".check_runs | map(select(.name == \"$2\")) | sort_by(.id) | last | .conclusion // \"none\""
}

# Refuses a pull request that is not a plain release-please pull request into main.
assert_release_pr() { # info-json
	local info=$1 f name ok branch
	[ "$(jq -r .state <<<"$info")" = OPEN ] || hold "the pull request is $(jq -r .state <<<"$info")"
	[ "$(jq -r .baseRefName <<<"$info")" = "$BASE" ] || refuse "the pull request does not target $BASE"
	[ "$(jq -r .isCrossRepository <<<"$info")" = false ] || refuse "the pull request comes from a fork"
	branch=$(jq -r .headRefName <<<"$info")
	case "$branch" in "$BRANCH_PREFIX"*) ;; *) refuse "branch $branch is not a release-please branch" ;; esac
	jq -e --arg l "$RELEASE_LABEL" '[.labels[].name] | index($l)' <<<"$info" >/dev/null ||
		refuse "the pull request has no \"$RELEASE_LABEL\" label"
	while IFS= read -r f; do
		ok=0
		for name in "${ALLOWED_FILES[@]}"; do [ "$f" = "$name" ] && ok=1; done
		[ "$ok" = 1 ] || refuse "the pull request changes $f, which a release pull request must not"
	done < <(jq -r '.files[].path' <<<"$info")
}

assess() {
	local pr=$1 info sha name c version last bump age
	need gh
	need jq
	: "${GH_REPO:?GH_REPO is required}"
	info=$(gh pr view "$pr" --json state,baseRefName,headRefName,headRefOid,isCrossRepository,labels,files)
	assert_release_pr "$info"
	sha=$(jq -r .headRefOid <<<"$info")

	for name in "${REQUIRED_CHECKS[@]}"; do
		c=$(check_conclusion "$sha" "$name")
		[ "$c" = success ] || hold "check $name on $sha is $c"
	done

	git fetch --quiet origin "refs/pull/$pr/head"
	[ "$(git rev-parse FETCH_HEAD)" = "$sha" ] || hold "the head of pull request $pr moved while assessing"
	git checkout --quiet --detach "$sha"
	bash "$HERE/release-version-rule.sh" release >&2 || hold "the version rule does not pass"

	version=$(sed -nE 's/.*"\.": *"([0-9]+\.[0-9]+\.[0-9]+)".*/\1/p' .release-please-manifest.json)
	[ -n "$version" ] || refuse "no version in .release-please-manifest.json"
	last=$(git describe --tags --abbrev=0 --match 'v[0-9]*' "origin/$BASE" 2>/dev/null) || hold "no release tag on $BASE"
	bump=$(bump_of "${last#v}" "$version")
	age=$(($(date +%s) - $(git log -1 --format=%ct "$last")))
	[ "$age" -ge $((MIN_GAP_HOURS * 3600)) ] ||
		hold "the last release $last is $((age / 3600)) hours old, the train waits $MIN_GAP_HOURS hours between releases"
	if [ "$bump" != patch ]; then
		bash "$HERE/release-proof-verify.sh" "$MINOR_PROOF" "$version" >&2 ||
			hold "a $bump release needs a proof of a passed held-out run in $MINOR_PROOF"
	fi
	printf 'pr=%s\nsha=%s\nversion=%s\nbump=%s\n' "$pr" "$sha" "$version" "$bump"
}

fast_forward() {
	git fetch --quiet origin main next
	if [ "$(git rev-parse origin/main)" = "$(git rev-parse origin/next)" ]; then
		echo "next already equals main"
		return 0
	fi
	if ! git merge-base --is-ancestor origin/next origin/main; then
		echo "next has commits that main does not have: not a pure fast-forward" >&2
		return 3
	fi
	# A plain push of a descendant: the server refuses anything that is not a fast-forward.
	git push origin origin/main:refs/heads/next || return 1
	echo "next moved to $(git rev-parse --short origin/main)"
}

cmd=${1:-}
case "$cmd" in
assess) if [ "$#" -eq 2 ]; then assess "$2"; else usage; fi ;;
tag-bump) if [ "$#" -eq 2 ]; then tag_bump "$2"; else usage; fi ;;
fast-forward) fast_forward ;;
*) usage ;;
esac
