#!/bin/sh
# Zaslon installer.
#
# What it does: downloads one release archive from GitHub Releases and verifies
# it, in this order, before it installs one file: <dir>/zaslon.
#   1. the cosign signature of checksums.txt (keyless bundle, identity pinned to
#      this repository's release workflow on main), with a pinned cosign
#   2. the SHA-256 of the archive against the signed checksums.txt
#   3. the GitHub attestation of the archive, when gh is installed and logged in
# `zaslon update` runs the same checks in the same order.
#
# What it never does: use sudo, edit shell rc files, edit Claude Code settings,
# ask questions while installing, or send telemetry.
#
# Read it first, then run it:
#   curl -fsSLO https://github.com/lukassto/zaslon/releases/latest/download/install.sh
#   sh install.sh --help
#
# Layout rule: nothing runs at top level. Every statement is inside a function
# and the last line calls main, so a truncated download defines functions at
# most and can never execute half an installation.

# ---------------------------------------------------------------- defaults

set_defaults() {
  NAME=zaslon
  REPO_DEFAULT='lukassto/zaslon'
  REPO=$REPO_DEFAULT
  RELEASES="https://github.com/$REPO/releases"

  # Keyless signing identity of the release workflow, see docs/explanation/supply-chain.md.
  SIGNER_WORKFLOW_PATH='.github/workflows/release-please.yml'
  SIGNER_REF='refs/heads/main'
  OIDC_ISSUER='https://token.actions.githubusercontent.com'
  BUNDLE=checksums.txt.sigstore.json
  # The cosign the installer downloads when none on PATH is acceptable. The sha256
  # values come from the cosign release (cosign_checksums.txt) and are checked
  # before the file is ever run. Update both together, see docs/explanation/supply-chain.md.
  COSIGN_VERSION=3.1.6
  COSIGN_MIN_MAJOR=3
  COSIGN_BASE='https://github.com/sigstore/cosign/releases/download'
  COSIGN=
  COSIGN_NOTE=
  ATTEST_RESULT=
  ATTEST_REASON=

  REQ_VERSION=${ZASLON_VERSION:-}
  REQ_DIR=${ZASLON_INSTALL_DIR:-}
  SKIP_ATTEST=0
  [ "${ZASLON_SKIP_ATTESTATION:-}" = 1 ] && SKIP_ATTEST=1
  ACTION=install # install | uninstall
  DRY_RUN=0
  VERIFY_ONLY=0
  ASSUME_YES=0
  FORCE=0
  WITH_UI=0
  QUIET=0
  FROM_DIR=

  TMP=
  TMPBIN=
  CREATED_BINDIR=0
  CREATED_DATADIR=0
  OUT_COLOR=0
  ERR_COLOR=0
  FETCHER=
  TEST_MODE=0
}

# ------------------------------------------------------------------ output

setup_output() {
  OUT_COLOR=0
  ERR_COLOR=0
  if [ -z "${NO_COLOR:-}" ] && [ "${TERM:-}" != dumb ] && [ -n "${TERM:-}" ]; then
    [ -t 1 ] && OUT_COLOR=1
    [ -t 2 ] && ERR_COLOR=1
  fi
}

# paint <fd 1|2> <ansi code> <text>
paint() {
  _p_on=$OUT_COLOR
  [ "$1" = 2 ] && _p_on=$ERR_COLOR
  if [ "$_p_on" = 1 ]; then
    printf '\033[%sm%s\033[0m' "$2" "$3"
  else
    printf '%s' "$3"
  fi
}

say() {
  [ "$QUIET" = 1 ] && return 0
  printf '%s\n' "$*"
}

# step <label> <value>: one finished step, "ok" or a check mark on a colour terminal
step() {
  [ "$QUIET" = 1 ] && return 0
  if [ "$OUT_COLOR" = 1 ]; then
    printf '  %s %-18s %s\n' "$(paint 1 32 '✓')" "$1" "$2"
  else
    printf '  ok %-18s %s\n' "$1" "$2"
  fi
}

warn() {
  printf '%s %s\n' "$(paint 2 33 'warning:')" "$*" >&2
}

# die <exit code> <message...>: the message goes to stderr, never hidden
die() {
  _d_code=$1
  shift
  printf '%s %s\n' "$(paint 2 31 'error:')" "$*" >&2
  exit "$_d_code"
}

banner() {
  # Only on a colour-capable terminal: never when piped, quiet, NO_COLOR or TERM=dumb.
  [ "$QUIET" = 1 ] && return 0
  [ "$OUT_COLOR" = 1 ] || return 0
  case ${COLORTERM:-} in
    truecolor | 24bit) _b_col='38;2;185;35;255' ;;
    *) _b_col='38;5;135' ;;
  esac
  printf '\033[%sm' "$_b_col"
  cat <<'BANNER'
███████  ███   ███████╗ █████╗ ███████╗██╗      ██████╗ ███╗   ██╗
▀▀▀▀▀▀▀  ███   ╚══███╔╝██╔══██╗██╔════╝██║     ██╔═══██╗████╗  ██║
 ███     ███     ███╔╝ ███████║███████╗██║     ██║   ██║██╔██╗ ██║
 ███     ▀▀▀    ███╔╝  ██╔══██║╚════██║██║     ██║   ██║██║╚██╗██║
 ███ ███████   ███████╗██║  ██║███████║███████╗╚██████╔╝██║ ╚████║
 ▀▀▀ ▀▀▀▀▀▀▀   ╚══════╝╚═╝  ╚═╝╚══════╝╚══════╝ ╚═════╝ ╚═╝  ╚═══╝

               Ask before your agent does anything irreversible
BANNER
  printf '\033[0m\n'
}

usage() {
  cat <<'USAGE'
Zaslon installer

Usage: sh install.sh [options]

Options:
  --release VERSION      install this version instead of the latest (env ZASLON_VERSION)
  --install-dir DIR      install into DIR (env ZASLON_INSTALL_DIR, default ~/.local/bin)
  --skip-attestation     do not verify the GitHub attestation of the archive. Prints a
                         warning; the cosign signature of checksums.txt and the SHA-256
                         are still enforced (env ZASLON_SKIP_ATTESTATION=1)
  --from-dir DIR         offline: take the archive and checksums.txt from DIR
  --dry-run              show what would happen, change nothing
  --verify-only          download and verify, do not install
  --force                reinstall, or replace a file this script did not install
  --with-ui              also install zaslon-ui, the dashboard, of the same release and verify it the same way
  --uninstall            remove the binary and the receipt this script created
  -y, --yes              answer yes to the uninstall confirmation
  -q, --quiet            print errors and the final result only
  -h, --help             show this text

Environment: NO_COLOR disables colour. The installer asks nothing while installing.
https_proxy and SSL_CERT_FILE / CURL_CA_BUNDLE are honoured through curl.
The signature check uses cosign 3 or newer from PATH, or downloads a pinned cosign
(version and SHA-256 are in this script) and checks it before running it.

Exit codes:
  0 ok            1 internal error     2 bad usage or input   3 unsupported platform
  4 missing tool  5 download failed    6 integrity failed     7 signature or provenance failed
  8 filesystem    9 refused to touch something this script did not create
USAGE
}

# ------------------------------------------------------------------ helpers

need() {
  command -v "$1" >/dev/null 2>&1
}

cleanup() {
  [ -n "$TMPBIN" ] && rm -f "$TMPBIN"
  [ -n "$TMP" ] && rm -rf "$TMP"
  return 0
}

on_signal() {
  printf '\n' >&2
  exit 130
}

parse_args() {
  while [ $# -gt 0 ]; do
    case $1 in
      --release)
        [ $# -ge 2 ] || die 2 "--release needs a value"
        REQ_VERSION=$2
        shift
        ;;
      --release=*) REQ_VERSION=${1#--release=} ;;
      --install-dir)
        [ $# -ge 2 ] || die 2 "--install-dir needs a value"
        REQ_DIR=$2
        shift
        ;;
      --install-dir=*) REQ_DIR=${1#--install-dir=} ;;
      --from-dir)
        [ $# -ge 2 ] || die 2 "--from-dir needs a value"
        FROM_DIR=$2
        shift
        ;;
      --from-dir=*) FROM_DIR=${1#--from-dir=} ;;
      --skip-attestation) SKIP_ATTEST=1 ;;
      --dry-run) DRY_RUN=1 ;;
      --verify-only) VERIFY_ONLY=1 ;;
      --force) FORCE=1 ;;
      --with-ui) WITH_UI=1 ;;
      --uninstall) ACTION=uninstall ;;
      -y | --yes) ASSUME_YES=1 ;;
      -q | --quiet) QUIET=1 ;;
      -h | --help)
        usage
        exit 0
        ;;
      *) die 2 "unknown option: $(printf '%s' "$1" | tr -cd '[:alnum:]_.=/:-' | cut -c1-60) (see --help)" ;;
    esac
    shift
  done
}

# Test hook. The base URL and platform overrides exist only for the installer's
# own test suite. They are refused unless ZASLON_TEST_MODE=1 is set, the base
# must point at a loopback or docker-host name, and a loud warning is printed.
setup_test_mode() {
  if [ "${ZASLON_TEST_MODE:-}" = 1 ]; then
    TEST_MODE=1
  elif [ -n "${ZASLON_TEST_BASE_URL:-}${ZASLON_TEST_UNAME_S:-}${ZASLON_TEST_UNAME_M:-}${ZASLON_TEST_REPO:-}${ZASLON_TEST_COSIGN_SHA256:-}" ]; then
    die 2 "ZASLON_TEST_* variables are only for the installer test suite and need ZASLON_TEST_MODE=1"
  fi
  [ "$TEST_MODE" = 1 ] || return 0
  if [ -n "${ZASLON_TEST_BASE_URL:-}" ]; then
    case $ZASLON_TEST_BASE_URL in
      http://127.0.0.1:* | http://localhost:* | http://host.docker.internal:* | http://\[::1\]:*) ;;
      *) die 2 "test mode accepts only a loopback or host.docker.internal base URL" ;;
    esac
    case $ZASLON_TEST_BASE_URL in
      *[!A-Za-z0-9._:/-]*) die 2 "test base URL contains unexpected characters" ;;
    esac
    RELEASES=$ZASLON_TEST_BASE_URL
    COSIGN_BASE=$ZASLON_TEST_BASE_URL/cosign
  fi
  if [ -n "${ZASLON_TEST_REPO:-}" ]; then
    printf '%s\n' "$ZASLON_TEST_REPO" | grep -Eq '^[A-Za-z0-9._-]+/[A-Za-z0-9._-]+$' || die 2 "test repository must look like owner/name"
    REPO=$ZASLON_TEST_REPO
    [ -n "${ZASLON_TEST_BASE_URL:-}" ] || RELEASES="https://github.com/$REPO/releases"
  fi
  warn "TEST MODE: releases come from ${RELEASES}, not from GitHub. Never use this outside the test suite."
}

# ---------------------------------------------------------- input validation

valid_version() {
  # 1.2.3 or 1.2.3-rc.1, no leading v, nothing else.
  case $1 in
    '' | *[!0-9A-Za-z.-]*) return 1 ;;
  esac
  printf '%s\n' "$1" | grep -Eq '^[0-9]+\.[0-9]+\.[0-9]+(-[0-9A-Za-z]+(\.[0-9A-Za-z]+)*)?$'
}

normalize_inputs() {
  if [ -n "$REQ_VERSION" ]; then
    REQ_VERSION=${REQ_VERSION#v}
    valid_version "$REQ_VERSION" || die 2 "invalid version: expected 1.2.3 or v1.2.3 (letters, digits, dots, hyphens only)"
  fi

  # A path may contain spaces or shell characters. It is only ever used quoted.
  # Control characters (newline, escapes) are refused: they corrupt the receipt and the output.
  if [ -z "$REQ_DIR" ]; then
    [ -n "${HOME:-}" ] || die 2 "HOME is not set; pass --install-dir"
    BINDIR=$HOME/.local/bin
  else
    # shellcheck disable=SC2088
    case $REQ_DIR in
      '~') REQ_DIR=${HOME:-} ;;
      '~/'*) REQ_DIR=${HOME:-}/${REQ_DIR#'~/'} ;;
    esac
    BINDIR=$REQ_DIR
  fi
  case $BINDIR in
    /*) ;;
    *) die 2 "install directory must be an absolute path" ;;
  esac
  # Count the bytes, a command substitution would swallow a trailing newline.
  # ([:print:] is broken in busybox tr, [:cntrl:] works everywhere.)
  if [ "$(printf '%s' "$BINDIR" | tr -cd '[:cntrl:]' | wc -c | tr -d ' ')" != 0 ]; then
    die 2 "install directory contains control characters"
  fi
  BINDIR=${BINDIR%/}
  [ -n "$BINDIR" ] || die 2 "refusing to install into /"
  TARGET=$BINDIR/$NAME

  if [ -n "$FROM_DIR" ]; then
    [ -d "$FROM_DIR" ] || die 2 "--from-dir: not a directory: $FROM_DIR"
  fi

  DATA_HOME=${XDG_DATA_HOME:-${HOME:-}/.local/share}
  [ -n "${HOME:-}" ] || [ -n "${XDG_DATA_HOME:-}" ] || die 2 "HOME is not set"
  DATADIR=$DATA_HOME/$NAME
  RECEIPT=$DATADIR/install-receipt
}

# ----------------------------------------------------------------- platform

detect_platform() {
  _s=$(uname -s 2>/dev/null || echo unknown)
  _m=$(uname -m 2>/dev/null || echo unknown)
  if [ "$TEST_MODE" = 1 ]; then
    _s=${ZASLON_TEST_UNAME_S:-$_s}
    _m=${ZASLON_TEST_UNAME_M:-$_m}
  fi
  case $_s in
    Linux) OS=linux ;;
    Darwin) OS=darwin ;;
    MINGW* | MSYS* | CYGWIN*) die 3 "Windows shells are not supported by this script. Use WSL, or the zip from the release page." ;;
    *) die 3 "unsupported operating system: $(printf '%s' "$_s" | tr -cd '[:alnum:]_.-' | cut -c1-30)" ;;
  esac
  case $_m in
    x86_64 | amd64) ARCH=amd64 ;;
    aarch64 | arm64) ARCH=arm64 ;;
    *) die 3 "unsupported CPU architecture: $(printf '%s' "$_m" | tr -cd '[:alnum:]_.-' | cut -c1-30)" ;;
  esac
  # A shell running under Rosetta reports x86_64 on an Apple Silicon Mac. Install the native build.
  if [ "$OS" = darwin ] && [ "$ARCH" = amd64 ] && [ "$TEST_MODE" != 1 ]; then
    if [ "$(sysctl -n sysctl.proc_translated 2>/dev/null)" = 1 ]; then
      ARCH=arm64
    fi
  fi
  # The Linux binaries are static (CGO_ENABLED=0), so glibc and musl need no separate asset.
}

detect_tools() {
  if need curl; then
    FETCHER=curl
  elif need wget; then
    FETCHER=wget
  elif [ -z "$FROM_DIR" ]; then
    die 4 "need curl or wget to download. Install one, or use --from-dir with files you downloaded yourself."
  fi
  for _t in tar uname mktemp mkdir rm mv cp chmod grep awk sed tr cut head wc; do
    need "$_t" || die 4 "required tool not found: $_t"
  done
  if need sha256sum; then
    SHATOOL=sha256sum
  elif need shasum; then
    SHATOOL=shasum
  elif need openssl; then
    SHATOOL=openssl
  else
    die 4 "no SHA-256 tool found (sha256sum, shasum or openssl). The installer never skips the checksum."
  fi
}

sha256_of() {
  case $SHATOOL in
    sha256sum) sha256sum "$1" | cut -d' ' -f1 ;;
    shasum) shasum -a 256 "$1" | cut -d' ' -f1 ;;
    openssl) openssl dgst -sha256 -r "$1" | cut -d' ' -f1 ;;
  esac
}

# ------------------------------------------------------------------- network

# fetch <url> <dest>: HTTPS only in production, errors stay visible.
fetch() {
  if [ "$FETCHER" = curl ]; then
    if [ "$TEST_MODE" = 1 ]; then
      curl -fsSL --connect-timeout 15 --max-time 120 -o "$2" "$1"
    else
      curl -fsSL --proto '=https' --proto-redir '=https' --tlsv1.2 \
        --connect-timeout 15 --max-time 600 --retry 2 -o "$2" "$1"
    fi
  else
    wget -q -O "$2" "$1"
  fi
}

# get <remote path under releases> <local name> <dest>
get() {
  if [ -n "$FROM_DIR" ]; then
    [ -f "$FROM_DIR/$2" ] || die 5 "--from-dir: missing file: $2"
    cp "$FROM_DIR/$2" "$3" || die 8 "cannot copy $2"
  else
    fetch "$RELEASES/$1" "$3" || die 5 "download failed: $RELEASES/$1"
  fi
}

# ---------------------------------------------------------- release resolving

resolve_version() {
  if [ -n "$REQ_VERSION" ]; then
    VERSION=$REQ_VERSION
    CHANNEL=pinned
  else
    # GitHub serves releases/latest/download/<asset> for the newest release, and the archive
    # name carries the version, so checksums.txt alone tells us what "latest" is.
    get "latest/download/checksums.txt" checksums.txt "$TMP/checksums.latest"
    VERSION=$(sed -n "s/^[0-9a-fA-F]\\{64\\}  ${NAME}_\\(.*\\)_${OS}_${ARCH}\\.tar\\.gz\$/\\1/p" "$TMP/checksums.latest" | head -n 1)
    [ -n "$VERSION" ] || die 6 "latest checksums.txt has no entry for ${OS}/${ARCH}"
    valid_version "$VERSION" || die 6 "latest checksums.txt names an invalid version"
    CHANNEL=latest
  fi
  ARCHIVE=${NAME}_${VERSION}_${OS}_${ARCH}.tar.gz
}

# ---------------------------------------------------------------- receipt

# The receipt is data, never sourced. read_receipt <key>
receipt_get() {
  [ -f "$RECEIPT" ] || return 1
  sed -n "s/^$1=//p" "$RECEIPT" | head -n 1
}

write_receipt() {
  if [ ! -d "$DATADIR" ]; then
    mkdir -p "$DATADIR" || die 8 "cannot create $DATADIR"
    CREATED_DATADIR=1
  else
    CREATED_DATADIR=$(receipt_get created_datadir || echo 0)
    [ -n "$CREATED_DATADIR" ] || CREATED_DATADIR=0
  fi
  if [ -f "$RECEIPT" ] && [ "$CREATED_BINDIR" = 0 ]; then
    CREATED_BINDIR=$(receipt_get created_bindir || echo 0)
    [ -n "$CREATED_BINDIR" ] || CREATED_BINDIR=0
  fi
  _r=$(mktemp "$DATADIR/.receipt.XXXXXX") || die 8 "cannot write into $DATADIR"
  {
    printf 'binary=%s\n' "$TARGET"
    printf 'version=%s\n' "$VERSION"
    printf 'sha256=%s\n' "$NEW_SHA"
    printf 'created_bindir=%s\n' "$CREATED_BINDIR"
    printf 'created_datadir=%s\n' "$CREATED_DATADIR"
  } >"$_r"
  mv -f "$_r" "$RECEIPT" || die 8 "cannot write $RECEIPT"
}

# ----------------------------------------------------------- state inspection

# Sets STATE to: absent | current | modified | other-version | foreign
inspect_target() {
  STATE=absent
  if [ -L "$TARGET" ] || [ -e "$TARGET" ]; then
    _rb=$(receipt_get binary || true)
    if [ "$_rb" = "$TARGET" ] && [ -f "$TARGET" ] && [ ! -L "$TARGET" ]; then
      OLD_VERSION=$(receipt_get version || true)
      _rs=$(receipt_get sha256 || true)
      _ns=$(sha256_of "$TARGET")
      if [ "$_ns" != "$_rs" ]; then
        STATE=modified
      elif [ "$OLD_VERSION" = "$VERSION" ]; then
        STATE=current
      else
        STATE=other-version
      fi
    else
      STATE=foreign
    fi
  fi
}

# ---------------------------------------------------------------- verification

signer_identity() {
  printf 'https://github.com/%s/%s@%s' "$REPO" "$SIGNER_WORKFLOW_PATH" "$SIGNER_REF"
}

# cosign_major <binary>: prints the major version, or nothing when it is not cosign.
cosign_major() {
  _cv=$("$1" version 2>/dev/null </dev/null | sed -n 's/^GitVersion:[[:space:]]*v\{0,1\}\([0-9][0-9]*\)\..*/\1/p' | head -n 1)
  case $_cv in '' | *[!0-9]*) return 0 ;; esac
  printf '%s' "$_cv"
}

# Pinned sha256 of the cosign binary for this platform.
cosign_pinned_sha() {
  case $OS-$ARCH in
    linux-amd64) printf '%s' 318a99ade4156a0c4113aa983b46c0a0830fa7896a096c63121ee47b610a94c6 ;;
    linux-arm64) printf '%s' bbb2ebc765f483cf9fac42da8763dddc2b55b350ee12ea0c44a520a6d6d52334 ;;
    darwin-amd64) printf '%s' a91eebd5824c1d40a2f3fb730a65f470ec0acf99e5c63dc7b79c322eeb9b5549 ;;
    darwin-arm64) printf '%s' 0ce6045c42e9f21427b3a8b70d54b130ca35cdd88a38358cc303fc6fec7366ba ;;
  esac
}

# Sets COSIGN to a cosign that may be run: one on PATH with an acceptable
# version, or the pinned download after its SHA-256 matched.
ensure_cosign() {
  if need cosign; then
    _cm=$(cosign_major "$(command -v cosign)")
    if [ -n "$_cm" ] && [ "$_cm" -ge "$COSIGN_MIN_MAJOR" ]; then
      COSIGN=$(command -v cosign)
      COSIGN_NOTE="cosign $_cm on PATH"
      return 0
    fi
  fi
  if [ -n "$FROM_DIR" ]; then
    die 7 "cosign $COSIGN_MIN_MAJOR or newer is needed to verify the signature and is not on PATH. Install it (https://docs.sigstore.dev/cosign/system_config/installation/), or run without --from-dir so the installer can fetch a pinned one."
  fi
  _want=${ZASLON_TEST_COSIGN_SHA256:-$(cosign_pinned_sha)}
  [ -n "$_want" ] || die 3 "no pinned cosign for $OS/$ARCH"
  mkdir "$TMP/cosign" || die 8 "cannot create a temporary directory"
  fetch "$COSIGN_BASE/v$COSIGN_VERSION/cosign-$OS-$ARCH" "$TMP/cosign/cosign" || die 5 "download failed: $COSIGN_BASE/v$COSIGN_VERSION/cosign-$OS-$ARCH"
  _got=$(sha256_of "$TMP/cosign/cosign")
  [ "$_got" = "$_want" ] || die 6 "SHA-256 mismatch for the pinned cosign $COSIGN_VERSION (expected $_want, got $_got). Nothing was installed."
  chmod 755 "$TMP/cosign/cosign" || die 8 "cannot chmod the cosign binary"
  COSIGN=$TMP/cosign/cosign
  COSIGN_NOTE="cosign $COSIGN_VERSION (pinned, sha256 checked)"
}

# Check 1: nothing in checksums.txt is trusted before its signature verifies.
signature_check() {
  if [ -n "$FROM_DIR" ]; then
    [ -f "$FROM_DIR/$BUNDLE" ] || die 7 "the release has no $BUNDLE, so the signature cannot be verified. Nothing was installed."
    cp "$FROM_DIR/$BUNDLE" "$TMP/$BUNDLE" || die 8 "cannot copy $BUNDLE"
  else
    fetch "$RELEASES/download/v$VERSION/$BUNDLE" "$TMP/$BUNDLE" || die 7 "the release has no $BUNDLE ($RELEASES/download/v$VERSION/$BUNDLE), so the signature cannot be verified. Nothing was installed."
  fi
  ensure_cosign
  if ! "$COSIGN" verify-blob "$TMP/checksums.txt" --bundle "$TMP/$BUNDLE" \
    --certificate-identity "$(signer_identity)" --certificate-oidc-issuer "$OIDC_ISSUER" >"$TMP/cosign.out" 2>&1 </dev/null; then
    cat "$TMP/cosign.out" >&2
    die 7 "cosign could not verify checksums.txt against $(signer_identity). Nothing was installed."
  fi
  step "cosign signature" "checksums.txt signed by the $REPO release workflow on main ($COSIGN_NOTE)"
}

# Check 3: the attestation of the archive. Without a logged-in gh it is
# reported as not checked, never as passed.
attestation_check() {
  if [ "$SKIP_ATTEST" = 1 ]; then
    warn "the GitHub attestation of the archive was NOT verified (--skip-attestation). Still verified: the cosign signature of checksums.txt and the SHA-256 of the archive."
    ATTEST_RESULT=skipped
    ATTEST_REASON="skipped by request"
    return 0
  fi
  if ! need gh; then
    ATTEST_RESULT=unavailable
    ATTEST_REASON="gh is not installed"
    return 0
  fi
  if ! gh auth status >/dev/null 2>&1 </dev/null; then
    ATTEST_RESULT=unavailable
    ATTEST_REASON="gh is not logged in"
    return 0
  fi
  set -- attestation verify "$ARCHIVE_PATH" --repo "$REPO" --signer-workflow "$REPO/$SIGNER_WORKFLOW_PATH" --source-ref "$SIGNER_REF" --deny-self-hosted-runners
  if [ -n "$FROM_DIR" ] && [ -f "$FROM_DIR/attestation.jsonl" ]; then
    set -- "$@" --bundle "$FROM_DIR/attestation.jsonl"
    [ -f "$FROM_DIR/trusted_root.jsonl" ] && set -- "$@" --custom-trusted-root "$FROM_DIR/trusted_root.jsonl"
  fi
  if ! gh "$@" >"$TMP/gh.out" 2>&1 </dev/null; then
    cat "$TMP/gh.out" >&2
    printf '%s gh attestation verify failed. Nothing was installed.\n' "$(paint 2 31 'error:')" >&2
    exit 7
  fi
  ATTEST_RESULT=verified
}

verify_archive() {
  signature_check
  # Exactly one checksum entry, 64 hex characters, matching the downloaded bytes.
  _entries=$(awk -v f="$ARCHIVE" '$2 == f { n++ } END { print n + 0 }' "$TMP/checksums.txt")
  [ "$_entries" = 1 ] || die 6 "checksums.txt has $_entries entries for $ARCHIVE (expected exactly 1). Nothing was installed."
  EXPECTED=$(awk -v f="$ARCHIVE" '$2 == f { print $1 }' "$TMP/checksums.txt")
  printf '%s\n' "$EXPECTED" | grep -Eq '^[0-9a-fA-F]{64}$' || die 6 "checksums.txt entry for $ARCHIVE is malformed"
  EXPECTED=$(printf '%s' "$EXPECTED" | tr 'A-F' 'a-f')
  NEW_ARCHIVE_SHA=$(sha256_of "$ARCHIVE_PATH")
  if [ "$NEW_ARCHIVE_SHA" != "$EXPECTED" ]; then
    die 6 "SHA-256 mismatch for $ARCHIVE (expected $EXPECTED, got $NEW_ARCHIVE_SHA). Nothing was installed."
  fi
  step "sha256 checksum" "matches the signed checksums.txt"
  attestation_check
  _done='sha256 of the archive, cosign signature of checksums.txt'
  if [ "$ATTEST_RESULT" = verified ]; then
    step "build provenance" "verified with gh attestation verify"
    step "verified" "$_done, GitHub attestation of the archive"
  else
    step "build provenance" "NOT checked: $ATTEST_REASON"
    step "verified" "$_done. NOT checked: GitHub attestation of the archive ($ATTEST_REASON)"
  fi
}

extract_binary() {
  _bad=$(tar -tzf "$ARCHIVE_PATH" 2>/dev/null | grep -E '(^/|(^|/)\.\.(/|$))' || true)
  [ -z "$_bad" ] || die 6 "archive contains unsafe paths. Nothing was installed."
  mkdir "$TMP/x" || die 8 "cannot create a temporary directory"
  tar -xzf "$ARCHIVE_PATH" -C "$TMP/x" "$NAME" 2>/dev/null || die 6 "archive does not contain a $NAME file"
  [ -f "$TMP/x/$NAME" ] && [ ! -L "$TMP/x/$NAME" ] || die 6 "archive entry $NAME is not a regular file"
  chmod 755 "$TMP/x/$NAME" || die 8 "cannot chmod the extracted binary"
  # Smoke test of the verified file before it replaces anything.
  case $NAME in
    zaslon-ui) _va=--version ;;
    *) _va=version ;;
  esac
  _v=$("$TMP/x/$NAME" "$_va" </dev/null 2>&1) || die 6 "the downloaded binary does not run on this machine: $(printf '%s' "$_v" | head -n 1 | cut -c1-120)"
  case $_v in
    *"$VERSION"*) ;;
    *) die 6 "the binary reports '$(printf '%s' "$_v" | head -n 1 | cut -c1-60)', expected version $VERSION" ;;
  esac
}

# -------------------------------------------------------------------- install

install_binary() {
  if [ ! -d "$BINDIR" ]; then
    mkdir -p "$BINDIR" 2>/dev/null || die 8 "cannot create $BINDIR (no permission?). Pick another directory with --install-dir. The installer never uses sudo."
    CREATED_BINDIR=1
  fi
  [ -w "$BINDIR" ] || die 8 "$BINDIR is not writable. Pick another directory with --install-dir. The installer never uses sudo."
  TMPBIN=$(mktemp "$BINDIR/.$NAME.XXXXXX") || die 8 "cannot write into $BINDIR (read-only or no permission?). Pick another directory with --install-dir. The installer never uses sudo."
  cp "$TMP/x/$NAME" "$TMPBIN" || die 8 "cannot copy into $BINDIR"
  chmod 755 "$TMPBIN" || die 8 "cannot chmod in $BINDIR"
  mv -f "$TMPBIN" "$TARGET" || die 8 "cannot move the binary into place"
  TMPBIN=
  NEW_SHA=$(sha256_of "$TARGET")
  write_receipt
}

# Fail before any download when the target cannot possibly be written.
preflight_dir() {
  _pd=$BINDIR
  while [ ! -d "$_pd" ]; do
    _pd=$(dirname "$_pd")
  done
  [ -w "$_pd" ] || die 8 "$_pd is not writable, so $BINDIR cannot be created or used. Pick another directory with --install-dir. The installer never uses sudo."
}

path_hint() {
  case ":${PATH:-}:" in
    *":$BINDIR:"*) ;;
    *)
      say ""
      say "  $BINDIR is not on your PATH. The installer does not edit your shell files."
      say "  Add it yourself if you want to type 'zaslon' without the full path:"
      case ${SHELL:-} in
        */fish) say "    fish_add_path $BINDIR" ;;
        *) say "    export PATH=\"$BINDIR:\$PATH\"   # put this in your shell profile" ;;
      esac
      say "  (zaslon init registers the absolute path, so the hook works either way.)"
      ;;
  esac
  _found=$(command -v "$NAME" 2>/dev/null || true)
  if [ -n "$_found" ] && [ "$_found" != "$TARGET" ]; then
    warn "another '$NAME' comes first on PATH: $_found"
  fi
}

next_steps() {
  say ""
  say "  Not protecting anything yet: the hook is registered by the next step, as yourself in a terminal."
  say "    $TARGET init      show the settings change, ask, then register the hook"
  say "    $TARGET doctor    check that it is set up safely"
}

do_install() {
  detect_tools
  detect_platform
  TMP=$(mktemp -d "${TMPDIR:-/tmp}/zaslon-install.XXXXXX") || die 8 "cannot create a temporary directory"
  banner
  say "zaslon installer"
  step "platform" "$OS/$ARCH"
  resolve_version
  step "release" "v$VERSION ($CHANNEL)"
  inspect_target
  case $STATE in
    current)
      if [ "$FORCE" != 1 ] && [ "$VERIFY_ONLY" != 1 ]; then
        step "already installed" "$TARGET (v$VERSION, unchanged since install)"
        path_hint
        return 0
      fi
      ;;
    foreign)
      if [ "$FORCE" != 1 ] && [ "$VERIFY_ONLY" != 1 ]; then
        die 9 "$TARGET exists and was not installed by this script (package manager or go install?). Use --force to replace it, or --install-dir for another place."
      fi
      ;;
    modified)
      [ "$VERIFY_ONLY" = 1 ] || warn "$TARGET differs from what the installer put there. It will be replaced."
      ;;
    other-version)
      say "  upgrading v$OLD_VERSION to v$VERSION"
      ;;
  esac

  preflight_dir
  if [ "$DRY_RUN" = 1 ]; then
    step "dry run" "would download ${ARCHIVE} and checksums.txt from ${FROM_DIR:-$RELEASES/download/v$VERSION/}"
    [ "$VERIFY_ONLY" = 1 ] || step "dry run" "would install $TARGET (state: $STATE) and write $RECEIPT"
    say "  nothing was changed."
    return 0
  fi

  get "download/v$VERSION/checksums.txt" checksums.txt "$TMP/checksums.txt"
  ARCHIVE_PATH=$TMP/$ARCHIVE
  get "download/v$VERSION/$ARCHIVE" "$ARCHIVE" "$ARCHIVE_PATH"
  step "downloaded" "$ARCHIVE"
  verify_archive
  extract_binary
  if [ "$VERIFY_ONLY" = 1 ]; then
    step "verify only" "release is intact, nothing was installed"
    return 0
  fi
  install_binary
  step "installed" "$TARGET"
  path_hint
  next_steps
}

# ------------------------------------------------------------------ uninstall

do_uninstall() {
  [ -f "$RECEIPT" ] || {
    if [ -e "$TARGET" ] || [ -L "$TARGET" ]; then
      die 9 "$TARGET exists but there is no install receipt, so this script did not create it. Remove it yourself (or with the package manager that installed it)."
    fi
    say "nothing to uninstall: no receipt at $RECEIPT"
    return 0
  }
  _rb=$(receipt_get binary || true)
  [ -n "$_rb" ] || die 9 "receipt is unreadable: $RECEIPT"
  case $_rb in
    /*) ;;
    *) die 9 "receipt names a relative path; refusing" ;;
  esac
  _bindir=$(dirname "$_rb")
  # The binary the receipt names, nothing else.
  if [ -e "$_rb" ] || [ -L "$_rb" ]; then
    if [ -L "$_rb" ] || [ ! -f "$_rb" ]; then
      die 9 "$_rb is not a regular file any more; refusing to remove it"
    fi
    _rs=$(receipt_get sha256 || true)
    if [ "$(sha256_of "$_rb")" != "$_rs" ] && [ "$FORCE" != 1 ]; then
      die 9 "$_rb differs from what the installer put there (modified or replaced). Use --force to remove it anyway."
    fi
  fi
  # A registered hook with onFailure=block would block every tool call once the binary is gone.
  _settings=${HOME:-}/.claude/settings.json
  if [ -f "$_settings" ] && grep -qF "$_rb" "$_settings" 2>/dev/null && [ "$FORCE" != 1 ]; then
    die 9 "$_settings still registers $_rb as a hook. Removing it would make Claude Code block tool calls. Run '$_rb uninstall' first, then this again (or use --force)."
  fi
  if [ "$DRY_RUN" = 1 ]; then
    say "would remove $_rb and $RECEIPT. Nothing was changed."
    return 0
  fi
  if [ "$ASSUME_YES" != 1 ]; then
    if [ -t 0 ] && [ -t 1 ]; then
      printf 'Remove %s and its receipt? [y/N] ' "$_rb"
      read -r _ans
      case $_ans in y | Y | yes | YES) ;; *) die 2 "aborted" ;; esac
    else
      die 2 "uninstall needs confirmation: run it in a terminal or pass --yes"
    fi
  fi
  rm -f "$_rb" || die 8 "cannot remove $_rb"
  step "removed" "$_rb"
  if [ "$(receipt_get created_bindir || echo 0)" = 1 ]; then
    rmdir "$_bindir" 2>/dev/null && step "removed" "$_bindir (created by the installer, now empty)"
  fi
  _cd=$(receipt_get created_datadir || echo 0)
  rm -f "$RECEIPT" || die 8 "cannot remove $RECEIPT"
  step "removed" "$RECEIPT"
  if [ "$_cd" = 1 ]; then
    rmdir "$DATADIR" 2>/dev/null && step "removed" "$DATADIR (created by the installer, now empty)"
  fi
  say "  Your Claude Code settings and Zaslon's own state/config were not touched by this script."
}

# ----------------------------------------------------------------------- main

main() {
  set -u
  umask 077
  set_defaults
  parse_args "$@"
  setup_output
  setup_test_mode
  trap cleanup EXIT
  trap on_signal INT TERM HUP
  normalize_inputs
  case $ACTION in
    uninstall)
      detect_tools_for_uninstall
      do_uninstall
      if [ "$WITH_UI" = 1 ]; then
        NAME=zaslon-ui
        normalize_inputs
        do_uninstall
      fi
      ;;
    *)
      do_install
      if [ "$WITH_UI" = 1 ]; then install_ui; fi
      ;;
  esac
}

# The dashboard is the second binary of the same release. It is installed with
# the same checks, at exactly the version that was just installed, so the two
# never differ.
install_ui() {
  [ -z "${TMP:-}" ] || rm -rf "$TMP"
  TMP=
  NAME=zaslon-ui
  REQ_VERSION=$VERSION
  normalize_inputs
  do_install
}

detect_tools_for_uninstall() {
  for _t in sed grep rm dirname; do
    need "$_t" || die 4 "required tool not found: $_t"
  done
  if need sha256sum; then
    SHATOOL=sha256sum
  elif need shasum; then
    SHATOOL=shasum
  elif need openssl; then
    SHATOOL=openssl
  else
    die 4 "no SHA-256 tool found"
  fi
}

# The call is a brace group on purpose: any proper prefix of this line is a syntax
# error ("main" alone would run), so a cut inside it cannot start an install.
{ main "$@"; }
