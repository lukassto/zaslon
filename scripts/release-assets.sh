#!/usr/bin/env bash
# Shared release commands. The release workflow, the reproducibility workflow
# and scripts/release-rehearsal.sh call these, so the rules bundle, the list of
# uploaded files and the hash comparison exist in one place only.
#
#   release-assets.sh rules VERSION        build build/zaslon-rules_VERSION.tar.gz
#   release-assets.sh rules-sbom VERSION   write its SPDX SBOM next to it (syft)
#   release-assets.sh assets [--unsigned]  print the files a release uploads
#   release-assets.sh compare REFERENCE    compare local archives with REFERENCE
#
# Every command runs from the repository root, after GoReleaser for `assets`
# and `compare`.
set -euo pipefail

die() {
  echo "::error::$*" >&2
  exit 1
}

bundle_path() {
  printf 'build/zaslon-rules_%s.tar.gz' "$1"
}

# The bundle carries the commit time as file time, so the same commit gives the
# same bytes on any machine.
cmd_rules() {
  [ "$#" -eq 1 ] && [ -n "$1" ] || die "usage: release-assets.sh rules VERSION"
  go run ./scripts/mkrules -version "$1" -mtime "$(git log -1 --format=%ct)" -out build
}

# The bundle is not an archive of a build, so GoReleaser does not catalog it.
# syft writes the SBOM here, GoReleaser lists it in checksums.txt through
# checksum.extra_files and the upload takes it from there.
cmd_rules_sbom() {
  [ "$#" -eq 1 ] && [ -n "$1" ] || die "usage: release-assets.sh rules-sbom VERSION"
  local bundle
  bundle="$(bundle_path "$1")"
  [ -f "$bundle" ] || die "$bundle does not exist, run 'release-assets.sh rules $1' first"
  syft "$bundle" --output "spdx-json=$bundle.sbom.json"
}

# Prints one path per line: checksums.txt, its signature bundle and every file
# checksums.txt names, which is what verify-release.yml checks. Fails when one
# of them is missing. --unsigned leaves out the signature bundle, for builds
# that skip signing.
cmd_assets() {
  local unsigned=false
  case "${1-}" in
    --unsigned) unsigned=true ;;
    "") ;;
    *) die "usage: release-assets.sh assets [--unsigned]" ;;
  esac
  [ -f dist/checksums.txt ] || die "dist/checksums.txt does not exist, run GoReleaser first"
  local files=(dist/checksums.txt)
  [ "$unsigned" = true ] || files+=(dist/checksums.txt.sigstore.json)
  local _ name dir found
  while read -r _ name; do
    [ -n "$name" ] || continue
    found=""
    for dir in dist build scripts; do
      if [ -f "$dir/$name" ]; then
        found="$dir/$name"
        break
      fi
    done
    [ -n "$found" ] || die "checksums.txt lists $name, but no such file exists in dist/, build/ or scripts/"
    files+=("$found")
  done <dist/checksums.txt
  local f
  for f in "${files[@]}"; do
    [ -f "$f" ] || die "missing $f"
  done
  printf '%s\n' "${files[@]}"
}

# Compares the SHA-256 of every archive that REFERENCE/checksums.txt lists with
# the file of the same name in dist/ or build/. REFERENCE is a flat directory
# like a `gh release download`. On a difference it prints the Go build info of
# both binaries, which usually names the cause.
cmd_compare() {
  [ "$#" -eq 1 ] && [ -n "$1" ] || die "usage: release-assets.sh compare REFERENCE_DIR"
  local ref="$1"
  [ -f "$ref/checksums.txt" ] || die "$ref/checksums.txt does not exist"
  local status=0 compared=0 want name built got rel new bin
  while read -r want name; do
    [ -n "$name" ] || continue
    case "$name" in
      *.tar.gz | *.zip) ;;
      *) continue ;;
    esac
    compared=$((compared + 1))
    built="dist/$name"
    [ -f "$built" ] || built="build/$name"
    if [ ! -f "$built" ]; then
      echo "::error::The reference lists $name but this build did not produce it"
      status=1
      continue
    fi
    got="$(sha256sum "$built" | cut -d' ' -f1)"
    if [ "$got" = "$want" ]; then
      echo "same    $name  $got"
      continue
    fi
    echo "::error::DIFFERENT $name: reference $want, this build $got"
    status=1
    rel="$(mktemp -d)"
    new="$(mktemp -d)"
    case "$name" in
      *.zip)
        unzip -q "$ref/$name" -d "$rel"
        unzip -q "$built" -d "$new"
        ;;
      *)
        tar -xzf "$ref/$name" -C "$rel"
        tar -xzf "$built" -C "$new"
        ;;
    esac
    for bin in zaslon zaslon.exe; do
      [ -f "$rel/$bin" ] || continue
      echo "--- sha256 of $bin: reference / this build"
      sha256sum "$rel/$bin" "$new/$bin"
      echo "--- go version -m diff (reference vs this build) for $name"
      diff <(go version -m "$rel/$bin") <(go version -m "$new/$bin") || true
    done
  done <"$ref/checksums.txt"
  # An empty or unexpected checksums.txt must not pass as "nothing differs".
  if [ "$compared" -eq 0 ]; then
    die "$ref/checksums.txt lists no archive, nothing was compared"
  fi
  echo "Compared $compared archives"
  return "$status"
}

main() {
  [ "$#" -ge 1 ] || die "usage: release-assets.sh rules|rules-sbom|assets|compare ..."
  local cmd="$1"
  shift
  case "$cmd" in
    rules) cmd_rules "$@" ;;
    rules-sbom) cmd_rules_sbom "$@" ;;
    assets) cmd_assets "$@" ;;
    compare) cmd_compare "$@" ;;
    *) die "unknown command: $cmd" ;;
  esac
}

main "$@"
