#!/usr/bin/env bash
# Release rehearsal: runs the release build of the committed HEAD twice in the
# pinned GoReleaser image, once as root and once as uid 1001 with another
# working directory, another home and fresh file times, and fails unless:
#
#   - `goreleaser check` accepts .goreleaser.yaml,
#   - the rules bundle and its SBOM build like in the release workflow,
#   - dist/checksums.txt lists the rules bundle, its SBOM and install.sh, and
#     every file the release would upload exists (release-assets.sh assets),
#   - every archive and the rules bundle have the same SHA-256 in both runs,
#     checked with the comparison of the reproducibility workflow.
#
# Only Docker and git are needed on the host. Signing, publishing and the
# GitHub release are skipped: see docs/explanation/supply-chain.md for what a
# rehearsal cannot show. The output stays in build/release-rehearsal/.
#
# The host part keeps to bash 3.2, the version macOS ships.
set -euo pipefail

# goreleaser/goreleaser:v2.20.3, the GoReleaser version of the release
# workflow, pinned by the digest of its multi-platform index. The image brings
# go, git, syft and cosign.
IMAGE="goreleaser/goreleaser:v2.20.3@sha256:3019e0e61c99808e42ce60c9cf77f7882685ffd2bd09d18ef6da8f9c9810e71c"

die() {
  echo "release-rehearsal: $*" >&2
  exit 1
}

assert_clean() {
  local dirty
  dirty="$(git status --porcelain)"
  [ -z "$dirty" ] || die "the tree is dirty $1, a release would refuse it: $dirty"
}

# Runs inside the container, in the clone of the bundle at $1. $2 is root or
# user. The root run copies what the release would upload to /out, the user
# run compares its own build against that copy.
inner() {
  local work="$1" role="$2"
  cd "$work"
  if [ "$role" = user ]; then
    # Fresh file times on every file: an archive that takes them from the
    # checkout instead of the commit differs from the root run.
    find . -path ./.git -prune -o -exec touch {} +
  fi
  echo "== [$role] goreleaser check ($(id -u):$(id -g), $work)"
  goreleaser check

  local version
  version="$(git describe --tags --abbrev=0 2>/dev/null || echo v0.0.0)"
  version="${version#v}"
  echo "== [$role] rules bundle $version and its SBOM"
  scripts/release-assets.sh rules "$version"
  scripts/release-assets.sh rules-sbom "$version"

  # The real release refuses a dirty tree, and Go stamps vcs.modified into the
  # binaries, so the tree must stay clean: before the build, and after it,
  # where `go mod tidy` (a before hook) could have changed go.mod or go.sum.
  assert_clean "before GoReleaser"
  echo "== [$role] goreleaser release --snapshot"
  local log
  log="$(mktemp)"
  goreleaser release --snapshot --clean --skip=publish,sign,announce >"$log" 2>&1 ||
    {
      cat "$log"
      die "goreleaser release --snapshot failed"
    }
  assert_clean "after GoReleaser"

  echo "== [$role] release assets"
  local assets listed f name
  assets="$(scripts/release-assets.sh assets --unsigned)"
  listed="$(awk '{print $2}' dist/checksums.txt)"
  for name in "zaslon-rules_${version}.tar.gz" "zaslon-rules_${version}.tar.gz.sbom.json" install.sh; do
    printf '%s\n' "$listed" | grep -qxF "$name" || die "dist/checksums.txt does not list $name"
  done
  for f in dist/*.tar.gz dist/*.zip; do
    [ -f "$f" ] || continue
    printf '%s\n' "$listed" | grep -qxF "${f#dist/}" || die "dist/checksums.txt does not list ${f#dist/}"
  done
  printf '%s\n' "$assets" | sed 's/^/  /'

  if [ "$role" = root ]; then
    # A flat copy, like `gh release download` of the real release.
    # shellcheck disable=SC2086 # one path per line, no spaces in asset names
    cp $assets /out/
    chown -R "$HOST_UID:$HOST_GID" /out
  else
    echo "== [$role] SHA-256 of this build against the root build"
    scripts/release-assets.sh compare /ref
  fi
}

host() {
  command -v docker >/dev/null || die "docker is needed"
  local repo out
  repo="$(git rev-parse --show-toplevel)"
  out="${RELEASE_REHEARSAL_DIR:-$repo/build/release-rehearsal}"
  if [ -n "$(git -C "$repo" status --porcelain)" ]; then
    echo "release-rehearsal: the working tree has uncommitted changes, the rehearsal builds the committed HEAD $(git -C "$repo" rev-parse --short HEAD)" >&2
  fi
  rm -rf "$out"
  mkdir -p "$out/root"
  # A bundle of HEAD and the tags is the source, so each container clones a
  # repository it owns and the host checkout stays untouched, also when it is
  # a git worktree whose .git is only a pointer.
  git -C "$repo" bundle create "$out/src.bundle" HEAD --tags 2>/dev/null

  local common=(--rm -e SYFT_CHECK_FOR_APP_UPDATE=false
    -v "$out/src.bundle:/in/src.bundle:ro" --entrypoint bash "$IMAGE")
  # The clone path differs between the runs, so a leaked build path differs too.
  # shellcheck disable=SC2016 # expanded by the shell in the container
  local boot='git -c advice.detachedHead=false clone --quiet /in/src.bundle "$1" && exec bash "$1/scripts/release-rehearsal.sh" inner "$1" "$2"'

  docker run -e HOST_UID="$(id -u)" -e HOST_GID="$(id -g)" \
    -v "$out/root:/out" "${common[@]}" -c "$boot" _ /build/a root ||
    die "the root run failed, see above"

  docker run --user=1001:1001 -e HOME=/tmp/h -e GOPATH=/tmp/h/go -e GOCACHE=/tmp/h/cache \
    -v "$out/root:/ref:ro" "${common[@]}" -c "$boot" _ /tmp/h/rehearsal-b user ||
    die "the uid 1001 run failed or built other bytes than the root run, see above"

  echo "release-rehearsal: passed. Root and uid 1001 built the same archives and rules bundle, every release asset exists."
}

case "${1-}" in
  inner)
    shift
    inner "$@"
    ;;
  "") host ;;
  *) die "usage: release-rehearsal.sh" ;;
esac
