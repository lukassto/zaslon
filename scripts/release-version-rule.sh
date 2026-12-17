#!/usr/bin/env bash
# Version rule: a minor release needs at least three `feat` commits since the last release.
#
#   release-version-rule.sh pr        pull request into main: the bump release-please would make
#   release-version-rule.sh release   release branch: the version in .release-please-manifest.json
#                                     against the last tag
#
# Commits are counted with --no-merges. Counting first-parent commits would give zero on a
# history that joins branches with merge commits. Exit codes: 0 rule met, 1 rule broken,
# 2 wrong usage or no tag to compare with.
set -euo pipefail

MIN_FEATS=3
mode=${1:-}
case "$mode" in pr | release) ;; *)
	echo "usage: $0 pr|release" >&2
	exit 2
	;;
esac

last=$(git describe --tags --abbrev=0 --match 'v[0-9]*' HEAD 2>/dev/null) || {
	echo "no release tag is reachable from HEAD; fetch the tags (fetch-depth: 0)" >&2
	exit 2
}

subjects=$(git log --no-merges --format=%s "$last..HEAD")
feats=$(printf '%s\n' "$subjects" | grep -cE '^feat(\(.+\))?!?:' || true)
# With bump-minor-pre-major a breaking change below 1.0.0 is a minor bump too.
breaking=$(printf '%s\n' "$subjects" | grep -cE '^[a-z]+(\(.+\))?!:' || true)
if git log --no-merges --format=%B "$last..HEAD" | grep -qE '^BREAKING[ -]CHANGE:'; then
	breaking=$((breaking + 1))
fi

if [ "$mode" = pr ]; then
	bump="patch"
	# release-please takes the version from a "Release-As: x.y.z" footer when one is in the
	# range (the newest wins), so the rule judges that version instead of the bump the commit
	# types would give. Merge commits count here too: a footer may sit in any commit.
	# The log is read into a variable first: a reader that stops early in a pipe would make
	# git log die of SIGPIPE, and pipefail would end the script.
	bodies=$(git log --format=%B "$last..HEAD")
	release_as=$(sed -nE '/^Release-As: *[0-9]+\.[0-9]+\.[0-9]+ *$/{s/^Release-As: *([0-9.]+) *$/\1/p;q;}' <<<"$bodies")
	if [ -n "$release_as" ]; then
		last_minor=${last#v}
		last_minor=${last_minor%.*}
		if [ "${release_as%.*}" != "$last_minor" ]; then bump=minor; fi
		proposed="version $release_as (Release-As) after $last"
	else
		if [ "$feats" -gt 0 ] || [ "$breaking" -gt 0 ]; then bump=minor; fi
		proposed="a $bump bump after $last"
	fi
else
	manifest=$(git show HEAD:.release-please-manifest.json 2>/dev/null) || {
		echo ".release-please-manifest.json is missing on this branch" >&2
		exit 2
	}
	version=$(printf '%s\n' "$manifest" | sed -nE 's/.*"\.": *"([0-9]+\.[0-9]+\.[0-9]+)".*/\1/p')
	if [ -z "$version" ]; then
		echo "no version for the root package in .release-please-manifest.json" >&2
		exit 2
	fi
	bump="patch"
	last_minor=${last#v}
	last_minor=${last_minor%.*}
	if [ "${version%.*}" != "$last_minor" ]; then bump=minor; fi
	proposed="version $version after $last"
fi

echo "proposed: $proposed ($bump), feat commits since $last: $feats (minimum $MIN_FEATS)"
if [ "$bump" = minor ] && [ "$feats" -lt "$MIN_FEATS" ]; then
	cat >&2 <<EOF
Version rule broken: a minor release needs at least $MIN_FEATS feat commits since the last release, and there are $feats.
Remedy: release a patch. Merge a pull request into next with an empty commit whose squash message
ends with the footer line "Release-As: x.y.z" (the patch version, on a line of its own), so that it reaches main in a squashed
commit. Or recheck whether a commit that adds a feature is typed fix or chore.
EOF
	exit 1
fi
