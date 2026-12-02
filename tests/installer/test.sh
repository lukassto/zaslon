#!/usr/bin/env bash
# shellcheck disable=SC2016  # container commands are single-quoted on purpose: they must expand inside the container
# Behaviour tests for install.sh against a FAKE release server, inside Linux containers.
#
#   bash test.sh            run everything
#   bash test.sh happy      run only cases whose name contains "happy"
#
# Needs: docker, python3. Nothing is downloaded from GitHub. The server listens on
# 127.0.0.1 only and is reached from containers as host.docker.internal.
# Images are pinned by digest (resolved once, see below); the two curl images are built
# once locally with a single package install each, there are no retry loops.
set -u
HERE=$(cd "$(dirname "$0")" && pwd)
W=$HERE/.work
INSTALLER=${INSTALLER:-$HERE/../../scripts/install.sh}

ALPINE='alpine@sha256:d9e853e87e55526f6b2917df91a2115c36dd7c696a35be12163d44e6e2a4b6bc'    # 3.20
DEBIAN='debian@sha256:e67eeead736ff7bbe258ef088bff683635c561b1fcfefad0806c1df4ab49ce0e'    # 12-slim
IMG_ALPINE_CURL=zaslon-it-alpine-curl
IMG_DEBIAN_CURL=zaslon-it-debian-curl
IMG_WGET=$ALPINE # busybox wget only, no curl

FILTER=${1:-}
PASS=0
FAIL=0
CASE=
CASE_FAILS=
CASE_T0=0
declare -a REPORT
SERVER_PID=

now_ms() { python3 -I -c 'import time;print(int(time.time()*1000))'; }

cleanup() {
  [ -n "$SERVER_PID" ] && kill "$SERVER_PID" 2>/dev/null
  rm -rf "$W"
}
trap cleanup EXIT

# ------------------------------------------------------------------ fixtures

make_stub() { # dir version
  mkdir -p "$1"
  printf '#!/bin/sh\ncase "$1" in version) echo "zaslon %s (stub)" ;; *) echo "stub: $*" ;; esac\n' "$2" >"$1/zaslon"
  chmod 755 "$1/zaslon"
  echo "stub license" >"$1/LICENSE"
  echo "stub readme" >"$1/README.md"
}

make_release() { # version [stub-reported-version]
  local v=$1 rep=${2:-$1} d="$W/srv/download/v$1" os arch
  mkdir -p "$d"
  : >"$d/checksums.txt"
  for os in linux darwin; do
    for arch in amd64 arm64; do
      local a="zaslon_${v}_${os}_${arch}.tar.gz" s="$W/stage/$v-$os-$arch"
      make_stub "$s" "$rep"
      COPYFILE_DISABLE=1 tar -C "$s" -czf "$d/$a" zaslon LICENSE README.md
      printf '%s  %s\n' "$(shasum -a 256 "$d/$a" | cut -d' ' -f1)" "$a" >>"$d/checksums.txt"
    done
  done
}

build_fixtures() {
  rm -rf "$W"
  mkdir -p "$W/srv/latest/download" "$W/stage" "$W/stubs/bin" "$W/ro"
  make_release 0.1.0
  make_release 0.2.0
  cp "$W/srv/download/v0.2.0/checksums.txt" "$W/srv/latest/download/checksums.txt"

  # 0.3.0: archive bytes changed after the checksum was computed (tampering).
  make_release 0.3.0
  for f in "$W"/srv/download/v0.3.0/*.tar.gz; do printf 'tampered' >>"$f"; done

  # 0.4.0: checksums.txt lists darwin only, no linux entry.
  make_release 0.4.0
  grep darwin "$W/srv/download/v0.4.0/checksums.txt" >"$W/x" && mv "$W/x" "$W/srv/download/v0.4.0/checksums.txt"

  # 0.5.0: a valid release, but the server cuts the archive short.
  make_release 0.5.0

  # 0.6.0: valid checksums, but the binary reports another version.
  make_release 0.6.0 9.9.9

  # 0.7.0: valid checksums, archive carries a path-traversal member.
  make_release 0.7.0
  python3 -I - "$W" <<'PY'
import hashlib, io, os, sys, tarfile
w = sys.argv[1]
d = f"{w}/srv/download/v0.7.0"
lines = []
for os_ in ("linux", "darwin"):
    for arch in ("amd64", "arm64"):
        name = f"zaslon_0.7.0_{os_}_{arch}.tar.gz"
        with tarfile.open(f"{d}/{name}", "w:gz") as t:
            body = b"#!/bin/sh\necho zaslon 0.7.0\n"
            ti = tarfile.TarInfo("zaslon"); ti.size = len(body); ti.mode = 0o755
            t.addfile(ti, io.BytesIO(body))
            ev = tarfile.TarInfo("../../evil"); ev.size = 1
            t.addfile(ev, io.BytesIO(b"x"))
        h = hashlib.sha256(open(f"{d}/{name}", "rb").read()).hexdigest()
        lines.append(f"{h}  {name}\n")
open(f"{d}/checksums.txt", "w").write("".join(lines))
PY

  # Real asset set: every release also carries checksums.txt.sigstore.json. The fake bundle
  # binds the SHA-256 of checksums.txt to the signer identity, which is what the cosign stub checks.
  local d
  for d in "$W"/srv/download/v*; do sign_release "$d" "$ID_OK"; done
  # 0.8.0: the release has no signature bundle at all.
  make_release 0.8.0
  sign_release "$W/srv/download/v0.8.0" "$ID_OK"
  rm "$W/srv/download/v0.8.0/checksums.txt.sigstore.json"
  # 0.9.0: signed by another workflow identity.
  make_release 0.9.0
  sign_release "$W/srv/download/v0.9.0" "https://github.com/evil/zaslon/.github/workflows/release-please.yml@refs/heads/main"
  # 0.10.0: checksums.txt was changed after it was signed (valid archive, edited list).
  make_release 0.10.0
  sign_release "$W/srv/download/v0.10.0" "$ID_OK"
  printf '%s  extra.tar.gz\n' "$(printf x | shasum -a 256 | cut -d' ' -f1)" >>"$W/srv/download/v0.10.0/checksums.txt"
  # Assets that only exist in the real release: SBOMs next to the archives.
  printf '{"bomFormat":"CycloneDX"}\n' >"$W/srv/download/v0.2.0/zaslon_0.2.0_linux_amd64.tar.gz.sbom.json"

  # gh stub: records its arguments. `gh auth status` exits GH_AUTH_RC (default 0, logged in),
  # everything else GH_RC (default 0) and prints a message on failure.
  cat >"$W/stubs/bin/gh" <<'GH'
#!/bin/sh
echo "$*" >>"${HOME:-/tmp}/gh.log"
if [ "$1" = auth ]; then exit "${GH_AUTH_RC:-0}"; fi
if [ "${GH_RC:-0}" != 0 ]; then echo "gh: HTTP 401: Requires authentication (stub)" >&2; fi
exit "${GH_RC:-0}"
GH
  chmod 755 "$W/stubs/bin/gh"

  # cosign stub: accepts `verify-blob FILE --bundle B --certificate-identity I --certificate-oidc-issuer ISS`
  # only when the bundle binds FILE's SHA-256 and the identity, like a real signature would.
  cat >"$W/stubs/bin/cosign" <<'COSIGN'
#!/bin/sh
echo "$*" >>"${HOME:-/tmp}/cosign.log"
case $1 in
  version) echo "GitVersion:    ${COSIGN_VER:-v3.1.6}"; exit 0 ;;
  verify-blob) ;;
  *) exit 2 ;;
esac
file=$2
shift 2
bundle= id= iss=
while [ $# -gt 0 ]; do
  case $1 in
    --bundle) bundle=$2; shift ;;
    --certificate-identity) id=$2; shift ;;
    --certificate-oidc-issuer) iss=$2; shift ;;
  esac
  shift
done
[ -f "$bundle" ] || { echo "Error: no bundle (stub)" >&2; exit 1; }
[ "$iss" = https://token.actions.githubusercontent.com ] || { echo "Error: wrong issuer (stub)" >&2; exit 1; }
sha=$(sha256sum "$file" | cut -d' ' -f1)
[ "$(cat "$bundle")" = "sha=$sha id=$id" ] || { echo "Error: none of the expected identities matched, or the bundle does not match checksums.txt (stub)" >&2; exit 1; }
echo "Verified OK" >&2
COSIGN
  chmod 755 "$W/stubs/bin/cosign"
  mkdir -p "$W/stubs/cosign-only" "$W/srv/cosign/v3.1.6"
  ln -s ../bin/cosign "$W/stubs/cosign-only/cosign"
  # The "pinned" cosign the installer downloads in the download cases is the same stub.
  local p
  for p in linux-amd64 linux-arm64 darwin-amd64 darwin-arm64; do cp "$W/stubs/bin/cosign" "$W/srv/cosign/v3.1.6/cosign-$p"; done
  COSIGN_STUB_SHA=$(shasum -a 256 "$W/stubs/bin/cosign" | cut -d' ' -f1)
}

ID_OK='https://github.com/lukassto/zaslon/.github/workflows/release-please.yml@refs/heads/main'

sign_release() { # dir identity
  printf 'sha=%s id=%s' "$(shasum -a 256 "$1/checksums.txt" | cut -d' ' -f1)" "$2" >"$1/checksums.txt.sigstore.json"
}

start_server() {
  python3 -I "$HERE/fakeserver.py" "$W/srv" "$W/port" &
  SERVER_PID=$!
  local i=0
  while [ ! -s "$W/port" ] && [ $i -lt 50 ]; do sleep 0.1; i=$((i + 1)); done
  PORT=$(cat "$W/port")
}

build_images() {
  # One package install per image, once. Skipped when the image already exists.
  if ! docker image inspect "$IMG_ALPINE_CURL" >/dev/null 2>&1; then
    printf 'FROM %s\nRUN apk add --no-cache curl ca-certificates\n' "$ALPINE" | docker build -q -t "$IMG_ALPINE_CURL" - >/dev/null
  fi
  if ! docker image inspect "$IMG_DEBIAN_CURL" >/dev/null 2>&1; then
    printf 'FROM %s\nRUN apt-get update -qq && apt-get install -y -qq --no-install-recommends curl ca-certificates >/dev/null && rm -rf /var/lib/apt/lists/*\n' "$DEBIAN" | docker build -q -t "$IMG_DEBIAN_CURL" - >/dev/null
  fi
}

# --------------------------------------------------------------- case helpers

OUT=
DOCKER_EXTRA=
# dk <image> <script>: run a script in a throwaway container as uid 1000, merged output in $OUT.
dk() {
  # shellcheck disable=SC2086
  OUT=$(docker run --rm --user 1000:1000 \
    --tmpfs /home/t:rw,exec,mode=0700,uid=1000,gid=1000 -e HOME=/home/t -w /home/t \
    --add-host host.docker.internal:host-gateway \
    -v "$INSTALLER":/inst/install.sh:ro -v "$W/stubs":/stubs:ro -v "$W/ro":/ro:ro -v "$W/srv":/srv-fix:ro \
    $DOCKER_EXTRA "$1" sh -c "$2" 2>&1)
  DOCKER_EXTRA=
}

# Environment prelude: test mode, fake server, gh stub on PATH.
PRE_GH() { echo "export ZASLON_TEST_MODE=1 ZASLON_TEST_BASE_URL=http://host.docker.internal:$PORT PATH=/stubs/bin:\$PATH; S='sh /inst/install.sh'; "; }
# cosign stub only: no gh.
PRE_NOGH() { echo "export ZASLON_TEST_MODE=1 ZASLON_TEST_BASE_URL=http://host.docker.internal:$PORT PATH=/stubs/cosign-only:\$PATH; S='sh /inst/install.sh'; "; }
# Neither gh nor cosign: the installer has to fetch its pinned cosign (the test server serves a stub for it).
PRE_NONE() { echo "export ZASLON_TEST_MODE=1 ZASLON_TEST_BASE_URL=http://host.docker.internal:$PORT ZASLON_TEST_COSIGN_SHA256=$COSIGN_STUB_SHA; S='sh /inst/install.sh'; "; }

begin() { # name
  CASE=$1
  CASE_FAILS=
  if [ -n "$FILTER" ] && [[ "$CASE" != *"$FILTER"* ]]; then
    CASE=
    return 1
  fi
  CASE_T0=$(now_ms)
  return 0
}

has() { printf '%s\n' "$OUT" | grep -qF -- "$1" || CASE_FAILS="$CASE_FAILS | missing: $1"; }
lacks() { ! printf '%s\n' "$OUT" | grep -qF -- "$1" || CASE_FAILS="$CASE_FAILS | unexpected: $1"; }
has_re() { printf '%s\n' "$OUT" | grep -qE -- "$1" || CASE_FAILS="$CASE_FAILS | missing regex: $1"; }
no_esc() { ! printf '%s' "$OUT" | grep -q "$(printf '\033')" || CASE_FAILS="$CASE_FAILS | escape code present"; }

end() {
  [ -n "$CASE" ] || return 0
  local ms=$(($(now_ms) - CASE_T0))
  if [ -z "$CASE_FAILS" ]; then
    PASS=$((PASS + 1))
    REPORT+=("PASS  ${ms}ms  $CASE")
  else
    FAIL=$((FAIL + 1))
    REPORT+=("FAIL  ${ms}ms  $CASE  [$CASE_FAILS ]")
    printf -- '--- output of failed case: %s\n%s\n---\n' "$CASE" "$OUT" >&2
  fi
}

# ---------------------------------------------------------------------- cases

happy_checks() { # shared assertions after a happy run
  has 'RC=0'
  has 'installed'
  has 'zaslon 0.2.0 (stub)'
  has 'verified with gh attestation verify'
  has 'matches the signed checksums.txt'
  has 'checksums.txt signed by the lukassto/zaslon release workflow on main (cosign 3 on PATH)'
  has 'sha256 of the archive, cosign signature of checksums.txt, GitHub attestation of the archive'
  lacks 'NOT checked'
  has 'BINDIR_LISTING=zaslon'
  has 'TMPLEFT=0'
  has 'MODE=-rwxr-xr-x'
  has 'created_bindir=1'
}

HAPPY_SCRIPT='$S; echo "RC=$?"; ~/.local/bin/zaslon version; echo "BINDIR_LISTING=$(ls -A ~/.local/bin | tr "\n" " " | sed "s/ $//")"; echo "TMPLEFT=$(ls -d /tmp/zaslon-install.* 2>/dev/null | wc -l | tr -d " ")"; echo "MODE=$(ls -l ~/.local/bin/zaslon | cut -c1-10)"; cat ~/.local/share/zaslon/install-receipt; echo GHLOG; cat ~/gh.log; echo COSIGNLOG; cat ~/cosign.log'

run_cases() {
  local PG PN PRE_NONE_X
  PG=$(PRE_GH)
  PN=$(PRE_NOGH)
  PRE_NONE_X=$(PRE_NONE)

  if begin "happy/alpine-curl-ash"; then
    dk "$IMG_ALPINE_CURL" "$PG$HAPPY_SCRIPT"
    happy_checks
    has 'auth status'
    has 'attestation verify /tmp/zaslon-install.'
    has '--repo lukassto/zaslon --signer-workflow lukassto/zaslon/.github/workflows/release-please.yml --source-ref refs/heads/main --deny-self-hosted-runners'
    has 'verify-blob /tmp/zaslon-install.'
    has '--certificate-identity https://github.com/lukassto/zaslon/.github/workflows/release-please.yml@refs/heads/main --certificate-oidc-issuer https://token.actions.githubusercontent.com'
    has 'warning: TEST MODE: releases come from http://host.docker.internal'
    end
  fi
  if begin "happy/debian-curl-dash"; then
    dk "$IMG_DEBIAN_CURL" "$PG$HAPPY_SCRIPT"
    happy_checks
    end
  fi
  if begin "happy/wget-only-busybox (no curl installed)"; then
    dk "$IMG_WGET" "$PG"'command -v curl >/dev/null && echo CURL-PRESENT || echo CURL-ABSENT; command -v wget >/dev/null && echo WGET-PRESENT; '"$HAPPY_SCRIPT"
    has 'CURL-ABSENT'
    has 'WGET-PRESENT'
    happy_checks
    end
  fi

  if begin "integrity/checksum-mismatch-aborts-without-install"; then
    dk "$IMG_ALPINE_CURL" "$PG"'$S --release 0.3.0; echo "RC=$?"; ls -A ~/.local 2>&1 | head -3; test -e ~/.local/bin/zaslon && echo INSTALLED || echo NOT-INSTALLED; test -e ~/.local/bin && echo BINDIR-CREATED || echo BINDIR-NOT-CREATED; cat ~/gh.log 2>/dev/null | wc -l'
    has 'RC=6'
    has 'SHA-256 mismatch'
    has 'NOT-INSTALLED'
    has 'BINDIR-NOT-CREATED'
    lacks 'build provenance'
    end
  fi
  if begin "integrity/truncated-download-aborts (curl)"; then
    dk "$IMG_ALPINE_CURL" "$PG"'$S --release 0.5.0; echo "RC=$?"; test -e ~/.local/bin/zaslon && echo INSTALLED || echo NOT-INSTALLED'
    has_re 'RC=(5|6)'
    has 'NOT-INSTALLED'
    end
  fi
  if begin "integrity/truncated-download-aborts (busybox wget)"; then
    dk "$IMG_WGET" "$PG"'$S --release 0.5.0; echo "RC=$?"; test -e ~/.local/bin/zaslon && echo INSTALLED || echo NOT-INSTALLED'
    has_re 'RC=(5|6)'
    has 'NOT-INSTALLED'
    end
  fi
  if begin "integrity/missing-checksums-entry"; then
    dk "$IMG_ALPINE_CURL" "$PG"'$S --release 0.4.0; echo "RC=$?"; test -e ~/.local/bin/zaslon && echo INSTALLED || echo NOT-INSTALLED'
    has 'RC=6'
    has 'has 0 entries'
    has 'NOT-INSTALLED'
    end
  fi
  if begin "integrity/path-traversal-member-in-archive (GNU tar rejects, busybox extracts only the named member)"; then
    dk "$IMG_DEBIAN_CURL" "$PG"'mkdir -p /home/t/tmpd; TMPDIR=/home/t/tmpd $S --release 0.7.0; echo "RC=$?"; test -e ~/.local/bin/zaslon && echo INSTALLED || echo NOT-INSTALLED; test -e /home/t/tmpd/evil && echo ESCAPED'
    has 'RC=6'
    has 'unsafe paths'
    has 'NOT-INSTALLED'
    lacks 'ESCAPED'
    end
  fi
  if begin "integrity/path-traversal-member-in-archive (busybox tar: nothing escapes)"; then
    dk "$IMG_ALPINE_CURL" "$PG"'mkdir -p /home/t/tmpd; TMPDIR=/home/t/tmpd $S --release 0.7.0; echo "RC=$?"; test -e /home/t/tmpd/evil && echo ESCAPED; test -e /home/evil && echo ESCAPED2; ls -A /home/t/tmpd | wc -l'
    has_re 'RC=(0|6)'
    lacks 'ESCAPED'
    end
  fi
  if begin "integrity/binary-reports-wrong-version"; then
    dk "$IMG_ALPINE_CURL" "$PG"'$S --release 0.6.0; echo "RC=$?"; test -e ~/.local/bin/zaslon && echo INSTALLED || echo NOT-INSTALLED'
    has 'RC=6'
    has 'expected version 0.6.0'
    has 'NOT-INSTALLED'
    end
  fi
  if begin "integrity/unknown-version-404"; then
    dk "$IMG_ALPINE_CURL" "$PG"'$S --release 8.8.8; echo "RC=$?"'
    has 'RC=5'
    has 'download failed'
    end
  fi

  if begin "platform/unsupported-os-and-arch"; then
    dk "$IMG_ALPINE_CURL" "$PG"'ZASLON_TEST_UNAME_S=FreeBSD $S; echo "RC1=$?"; ZASLON_TEST_UNAME_M=riscv64 $S; echo "RC2=$?"; ZASLON_TEST_UNAME_S=MINGW64_NT $S; echo "RC3=$?"; ZASLON_TEST_UNAME_S=Darwin ZASLON_TEST_UNAME_M=x86_64 $S --dry-run; echo "RC4=$?"'
    has 'RC1=3'
    has 'unsupported operating system: FreeBSD'
    has 'RC2=3'
    has 'unsupported CPU architecture: riscv64'
    has 'RC3=3'
    has 'Windows shells are not supported'
    has 'RC4=0'
    has 'darwin/amd64'
    end
  fi
  if begin "tools/neither-curl-nor-wget"; then
    dk "$IMG_WGET" "$PN"'mkdir /home/t/nodl; for t in sh tar uname mktemp mkdir rm mv cp chmod grep awk sed tr cut head wc ls cat dirname sha256sum sleep; do ln -s "$(command -v $t)" /home/t/nodl/$t; done; ln -s /stubs/bin/cosign /home/t/nodl/cosign; PATH=/home/t/nodl /home/t/nodl/sh /inst/install.sh; echo "RC=$?"; PATH=/home/t/nodl /home/t/nodl/sh /inst/install.sh --from-dir /srv-fix/download/v0.2.0 --release 0.2.0 --skip-attestation >/dev/null 2>&1; echo "RC_OFFLINE=$?"'
    has 'RC=4'
    has 'need curl or wget'
    has 'RC_OFFLINE=0'
    end
  fi

  if begin "idempotent/rerun-reports-already-installed-and-changes-nothing"; then
    dk "$IMG_ALPINE_CURL" "$PG"'$S >/dev/null 2>&1; echo "RC1=$?"; I1=$(ls -i ~/.local/bin/zaslon); R1=$(cat ~/.local/share/zaslon/install-receipt | md5sum); $S; echo "RC2=$?"; I2=$(ls -i ~/.local/bin/zaslon); R2=$(cat ~/.local/share/zaslon/install-receipt | md5sum); [ "$I1" = "$I2" ] && echo INODE-SAME; [ "$R1" = "$R2" ] && echo RECEIPT-SAME; ZASLON_TEST_BASE_URL=http://127.0.0.1:1 $S --release 0.2.0; echo "RC3=$?"'
    has 'RC1=0'
    has 'RC2=0'
    has 'already installed'
    has 'INODE-SAME'
    has 'RECEIPT-SAME'
    has 'RC3=0'
    end
  fi
  if begin "idempotent/modified-binary-is-detected-and-restored"; then
    dk "$IMG_ALPINE_CURL" "$PG"'$S >/dev/null 2>&1; echo "tamper" >> ~/.local/bin/zaslon; $S; echo "RC=$?"; ~/.local/bin/zaslon version'
    has 'differs from what the installer put there'
    has 'RC=0'
    has 'zaslon 0.2.0 (stub)'
    lacks 'tamper'
    end
  fi
  if begin "pinning/ZASLON_VERSION-and---release-and-upgrade"; then
    dk "$IMG_ALPINE_CURL" "$PG"'ZASLON_VERSION=0.1.0 $S >/dev/null 2>&1; echo "RC1=$?"; ~/.local/bin/zaslon version; $S --release v0.1.0; echo "RC2=$?"; $S; echo "RC3=$?"; ~/.local/bin/zaslon version; grep ^version= ~/.local/share/zaslon/install-receipt'
    has 'RC1=0'
    has 'zaslon 0.1.0 (stub)'
    has 'RC2=0'
    has 'already installed'
    has 'upgrading v0.1.0 to v0.2.0'
    has 'RC3=0'
    has 'zaslon 0.2.0 (stub)'
    has 'version=0.2.0'
    end
  fi
  if begin "install-dir/override-with-space-and-PATH-hint"; then
    dk "$IMG_ALPINE_CURL" "$PG"'ZASLON_INSTALL_DIR="/home/t/my bin" $S; echo "RC1=$?"; test -x "/home/t/my bin/zaslon" && echo AT-CUSTOM; test -e ~/.local/bin && echo DEFAULT-TOUCHED; PATH="/home/t/my bin:$PATH" ZASLON_INSTALL_DIR="/home/t/my bin" $S --force; echo "RC2=$?"; ZASLON_INSTALL_DIR="~/tilde-bin" $S >/dev/null 2>&1; test -x /home/t/tilde-bin/zaslon && echo TILDE-OK; cat ~/.bashrc ~/.profile ~/.zshrc 2>&1 | head -2'
    has 'RC1=0'
    has 'AT-CUSTOM'
    lacks 'DEFAULT-TOUCHED'
    has '/home/t/my bin is not on your PATH'
    has 'does not edit your shell files'
    has 'export PATH="/home/t/my bin:$PATH"'
    has 'RC2=0'
    has 'TILDE-OK'
    has 'No such file'
    end
  fi
  if begin "install-dir/PATH-hint-absent-when-dir-already-on-PATH"; then
    dk "$IMG_ALPINE_CURL" "$PG"'PATH="/home/t/.local/bin:$PATH" $S; echo "RC=$?"'
    has 'RC=0'
    lacks 'is not on your PATH'
    end
  fi
  if begin "install-dir/not-writable-fails-cleanly-no-sudo"; then
    dk "$IMG_ALPINE_CURL" "$PG"'$S --install-dir /ro; echo "RC1=$?"; $S --install-dir /ro/new/sub; echo "RC2=$?"; ZASLON_INSTALL_DIR=relative/dir $S; echo "RC3=$?"; $S --install-dir /; echo "RC4=$?"'
    has 'RC1=8'
    has 'never uses sudo'
    has 'RC2=8'
    has 'RC3=2'
    has 'absolute path'
    has 'RC4=2'
    end
  fi

  if begin "output/non-tty-has-no-escape-codes-and-no-banner"; then
    dk "$IMG_ALPINE_CURL" "$PG"'TERM=xterm-256color COLORTERM=truecolor $S; echo "RC=$?"; $S --force; $S --uninstall --yes --force >/dev/null 2>&1; TERM=xterm $S --dry-run'
    has 'RC=0'
    has 'zaslon installer'
    has '  ok platform'
    no_esc
    lacks '███'
    lacks '✓'
    end
  fi
  if begin "output/tty-shows-banner-and-colour"; then
    DOCKER_EXTRA='-t -e TERM=xterm-256color -e COLORTERM=truecolor'
    dk "$IMG_ALPINE_CURL" "$PG"'$S --dry-run; echo "RC=$?"'
    has 'RC=0'
    has '███████'
    has 'Ask before your agent does anything irreversible'
    has '✓'
    printf '%s' "$OUT" | grep -q "$(printf '\033')" || CASE_FAILS="$CASE_FAILS | tty should have colour"
    end
  fi
  if begin "output/tty-with-NO_COLOR-no-banner-no-escapes"; then
    DOCKER_EXTRA='-t -e TERM=xterm-256color -e COLORTERM=truecolor -e NO_COLOR=1'
    dk "$IMG_ALPINE_CURL" "$PG"'$S --dry-run; echo "RC=$?"'
    has 'RC=0'
    lacks '███'
    lacks 'Ask before your agent'
    no_esc
    end
  fi
  if begin "output/tty-TERM-dumb-no-banner-no-escapes"; then
    DOCKER_EXTRA='-t -e TERM=dumb'
    dk "$IMG_ALPINE_CURL" "$PG"'$S --dry-run; echo "RC=$?"'
    has 'RC=0'
    lacks '███'
    no_esc
    end
  fi
  if begin "output/quiet-prints-nothing-on-success-errors-stay"; then
    dk "$IMG_ALPINE_CURL" "$PG"'$S -q 2>/dev/null; echo "RC1=$?"; $S -q --release 8.8.8; echo "RC2=$?"'
    has 'RC1=0'
    has 'RC2=5'
    lacks 'zaslon installer'
    has 'error: download failed'
    end
  fi

  if begin "dry-run/changes-nothing"; then
    dk "$IMG_ALPINE_CURL" "$PG"'find /home/t /tmp -xdev 2>/dev/null | sort >/tmp/before.txt; $S --dry-run; echo "RC=$?"; find /home/t /tmp -xdev 2>/dev/null | sort >/tmp/after.txt; diff /tmp/before.txt /tmp/after.txt | grep -v "before.txt\|after.txt" | grep "^[<>]" && echo FS-CHANGED || echo FS-UNCHANGED'
    has 'RC=0'
    has 'would download zaslon_0.2.0_linux_'
    has 'nothing was changed'
    has 'FS-UNCHANGED'
    end
  fi
  if begin "verify-only/does-not-install"; then
    dk "$IMG_ALPINE_CURL" "$PG"'$S --verify-only; echo "RC1=$?"; test -e ~/.local && echo LOCAL-EXISTS || echo NOTHING-WRITTEN; $S --verify-only --release 0.3.0; echo "RC2=$?"'
    has 'RC1=0'
    has 'release is intact, nothing was installed'
    has 'NOTHING-WRITTEN'
    has 'RC2=6'
    end
  fi
  if begin "foreign/existing-binary-not-ours-needs---force"; then
    dk "$IMG_ALPINE_CURL" "$PG"'mkdir -p ~/.local/bin; echo "brew-made" >~/.local/bin/zaslon; chmod 755 ~/.local/bin/zaslon; $S; echo "RC1=$?"; cat ~/.local/bin/zaslon; $S --force >/dev/null 2>&1; echo "RC2=$?"; ~/.local/bin/zaslon version; grep created_bindir ~/.local/share/zaslon/install-receipt'
    has 'RC1=9'
    has 'was not installed by this script'
    has 'brew-made'
    has 'RC2=0'
    has 'zaslon 0.2.0 (stub)'
    has 'created_bindir=0'
    end
  fi

  if begin "uninstall/removes-only-what-installer-created (pre-existing dir with other files)"; then
    dk "$IMG_ALPINE_CURL" "$PG"'mkdir -p /home/t/bin; echo keep >/home/t/bin/other; mkdir -p ~/.local/share/zaslon-sibling; echo keep >~/.local/share/zaslon-sibling/f; echo keep >~/.claude-other; export ZASLON_INSTALL_DIR=/home/t/bin; $S >/dev/null 2>&1; $S --uninstall --yes; echo "RC=$?"; echo "LS=$(ls -A /home/t/bin | tr "\n" ",")"; test -e ~/.local/share/zaslon && echo DATADIR-LEFT || echo DATADIR-GONE; cat ~/.local/share/zaslon-sibling/f ~/.claude-other'
    has 'RC=0'
    has 'removed'
    has 'DATADIR-GONE'
    has 'LS=other,'
    end
  fi
  if begin "uninstall/removes-dirs-the-installer-created-and-nothing-else"; then
    dk "$IMG_ALPINE_CURL" "$PG"'$S >/dev/null 2>&1; test -d ~/.local/bin && echo BIN-CREATED; $S --uninstall --yes; echo "RC=$?"; test -e ~/.local/bin && echo BIN-LEFT || echo BIN-GONE; test -e ~/.local/share/zaslon && echo DATA-LEFT || echo DATA-GONE; test -d ~/.local && echo LOCAL-KEPT; $S --uninstall --yes; echo "RC2=$?"'
    has 'BIN-CREATED'
    has 'RC=0'
    has 'BIN-GONE'
    has 'DATA-GONE'
    has 'LOCAL-KEPT'
    has 'RC2=0'
    has 'nothing to uninstall'
    end
  fi
  if begin "uninstall/refuses-file-without-receipt-modified-file-and-live-hook"; then
    dk "$IMG_ALPINE_CURL" "$PG"'mkdir -p ~/.local/bin; echo x >~/.local/bin/zaslon; $S --uninstall --yes; echo "RC1=$?"; test -e ~/.local/bin/zaslon && echo STILL-THERE; rm ~/.local/bin/zaslon; $S >/dev/null 2>&1; echo more >>~/.local/bin/zaslon; $S --uninstall --yes; echo "RC2=$?"; test -e ~/.local/bin/zaslon && echo STILL-THERE2; $S --force >/dev/null 2>&1; mkdir -p ~/.claude; printf "{\"hooks\":{\"command\":\"/home/t/.local/bin/zaslon hook pre\"}}" >~/.claude/settings.json; $S --uninstall --yes; echo "RC3=$?"; test -e ~/.local/bin/zaslon && echo STILL-THERE3; $S --uninstall --yes --force >/dev/null 2>&1; echo "RC4=$?"; test -e ~/.local/bin/zaslon && echo STILL-THERE4 || echo GONE4; cat ~/.claude/settings.json | head -c 20'
    has 'RC1=9'
    has 'no install receipt'
    has 'STILL-THERE'
    has 'RC2=9'
    has 'differs from what the installer put there'
    has 'STILL-THERE2'
    has 'RC3=9'
    has 'would make Claude Code block tool calls'
    has 'STILL-THERE3'
    has 'RC4=0'
    has 'GONE4'
    has '{"hooks"'
    end
  fi
  if begin "uninstall/non-interactive-needs---yes"; then
    dk "$IMG_ALPINE_CURL" "$PG"'$S >/dev/null 2>&1; $S --uninstall; echo "RC=$?"; test -e ~/.local/bin/zaslon && echo STILL-THERE; $S --uninstall --dry-run; echo "RC2=$?"; test -e ~/.local/bin/zaslon && echo STILL-THERE2'
    has 'RC=2'
    has 'needs confirmation'
    has 'STILL-THERE'
    has 'RC2=0'
    has 'STILL-THERE2'
    end
  fi

  if begin "attestation/gh-missing-is-reported-not-fatal (cosign signature carries the chain)"; then
    dk "$IMG_ALPINE_CURL" "$PN"'command -v gh >/dev/null && echo GH-PRESENT || echo GH-ABSENT; $S; echo "RC=$?"; test -e ~/.local/bin/zaslon && echo INSTALLED || echo NOT-INSTALLED'
    has 'GH-ABSENT'
    has 'RC=0'
    has 'build provenance   NOT checked: gh is not installed'
    has 'sha256 of the archive, cosign signature of checksums.txt. NOT checked: GitHub attestation of the archive (gh is not installed)'
    has 'INSTALLED'
    end
  fi
  if begin "attestation/gh-installed-but-logged-out-is-reported-not-fatal"; then
    dk "$IMG_ALPINE_CURL" "$PG"'GH_AUTH_RC=1 $S; echo "RC=$?"; cat ~/gh.log'
    has 'RC=0'
    has 'NOT checked: GitHub attestation of the archive (gh is not logged in)'
    has 'auth status'
    lacks 'attestation verify'
    end
  fi
  if begin "attestation/explicit-opt-out-prints-warning-and-names-what-is-verified"; then
    dk "$IMG_ALPINE_CURL" "$PG"'$S --skip-attestation; echo "RC1=$?"; $S --uninstall --yes >/dev/null 2>&1; ZASLON_SKIP_ATTESTATION=1 $S; echo "RC2=$?"; cat ~/gh.log 2>&1 | head -2'
    has 'RC1=0'
    has 'warning: the GitHub attestation of the archive was NOT verified (--skip-attestation). Still verified: the cosign signature of checksums.txt and the SHA-256 of the archive.'
    has 'NOT checked: GitHub attestation of the archive (skipped by request)'
    has 'matches the signed checksums.txt'
    has 'cosign signature'
    has 'RC2=0'
    lacks 'attestation verify'
    end
  fi
  if begin "attestation/gh-present-but-verification-fails (output shown, nothing installed)"; then
    dk "$IMG_ALPINE_CURL" "$PG"'GH_RC=1 $S; echo "RC=$?"; test -e ~/.local/bin/zaslon && echo INSTALLED || echo NOT-INSTALLED'
    has 'RC=7'
    has 'HTTP 401'
    has 'gh attestation verify failed'
    has 'NOT-INSTALLED'
    end
  fi
  if begin "attestation/skip-does-not-skip-checksum"; then
    dk "$IMG_ALPINE_CURL" "$PN"'$S --skip-attestation --release 0.3.0; echo "RC=$?"'
    has 'RC=6'
    has 'SHA-256 mismatch'
    end
  fi

  if begin "signature/checksums-edited-after-signing-fails-before-checksum-check"; then
    dk "$IMG_ALPINE_CURL" "$PG"'$S --release 0.10.0; echo "RC=$?"; test -e ~/.local/bin/zaslon && echo INSTALLED || echo NOT-INSTALLED; cat ~/gh.log 2>/dev/null | wc -l'
    has 'RC=7'
    has 'cosign could not verify checksums.txt against https://github.com/lukassto/zaslon/.github/workflows/release-please.yml@refs/heads/main'
    has 'NOT-INSTALLED'
    lacks 'sha256 checksum'
    end
  fi
  if begin "signature/wrong-signer-identity"; then
    dk "$IMG_ALPINE_CURL" "$PG"'$S --release 0.9.0; echo "RC=$?"; test -e ~/.local/bin/zaslon && echo INSTALLED || echo NOT-INSTALLED'
    has 'RC=7'
    has 'none of the expected identities matched'
    has 'NOT-INSTALLED'
    end
  fi
  if begin "signature/missing-bundle"; then
    dk "$IMG_ALPINE_CURL" "$PG"'$S --release 0.8.0; echo "RC=$?"; test -e ~/.local/bin/zaslon && echo INSTALLED || echo NOT-INSTALLED'
    has 'RC=7'
    has 'the release has no checksums.txt.sigstore.json'
    has 'NOT-INSTALLED'
    end
  fi
  if begin "signature/skip-attestation-does-not-skip-the-signature"; then
    dk "$IMG_ALPINE_CURL" "$PN"'$S --skip-attestation --release 0.10.0; echo "RC=$?"'
    has 'RC=7'
    has 'cosign could not verify'
    end
  fi
  if begin "signature/cosign-too-old-on-PATH-falls-back-to-pinned-download"; then
    dk "$IMG_ALPINE_CURL" "$PN$(printf 'export ZASLON_TEST_COSIGN_SHA256=%s COSIGN_VER=v2.6.5; ' "$COSIGN_STUB_SHA")"'$S; echo "RC=$?"; head -1 ~/cosign.log'
    has 'RC=0'
    has 'cosign 3.1.6 (pinned, sha256 checked)'
    end
  fi
  if begin "signature/no-cosign-downloads-pinned-and-checks-its-sha256"; then
    dk "$IMG_ALPINE_CURL" "$PRE_NONE_X"'$S; echo "RC=$?"; test -e ~/.local/bin/zaslon && echo INSTALLED || echo NOT-INSTALLED'
    has 'RC=0'
    has 'cosign 3.1.6 (pinned, sha256 checked)'
    has 'checksums.txt signed by the lukassto/zaslon release workflow on main'
    has 'NOT checked: GitHub attestation of the archive (gh is not installed)'
    has 'INSTALLED'
    end
  fi
  if begin "signature/pinned-cosign-with-wrong-sha256-is-never-run"; then
    dk "$IMG_ALPINE_CURL" "$PRE_NONE_X"'ZASLON_TEST_COSIGN_SHA256=0000000000000000000000000000000000000000000000000000000000000000 $S; echo "RC=$?"; test -e ~/.local/bin/zaslon && echo INSTALLED || echo NOT-INSTALLED; ls ~/cosign.log 2>&1 | tail -1'
    has 'RC=6'
    has 'SHA-256 mismatch for the pinned cosign 3.1.6'
    has 'NOT-INSTALLED'
    has 'No such file'
    end
  fi
  if begin "signature/from-dir-without-cosign-says-what-to-do"; then
    DOCKER_EXTRA='--network none'
    dk "$IMG_ALPINE_CURL" 'export ZASLON_TEST_MODE=1; S="sh /inst/install.sh"; $S --from-dir /srv-fix/download/v0.2.0 --release 0.2.0 --skip-attestation; echo "RC=$?"'
    has 'RC=7'
    has 'cosign 3 or newer is needed'
    end
  fi

  if begin "offline/from-dir-without-network"; then
    DOCKER_EXTRA='--network none'
    dk "$IMG_ALPINE_CURL" 'export ZASLON_TEST_MODE=1 PATH=/stubs/cosign-only:$PATH; S="sh /inst/install.sh"; $S --from-dir /srv-fix/download/v0.2.0 --skip-attestation; echo "RC1=$?"; ~/.local/bin/zaslon version; $S --uninstall --yes >/dev/null 2>&1; $S --from-dir /srv-fix/download/v0.2.0 --release 0.2.0 --skip-attestation >/dev/null 2>&1; echo "RC2=$?"; $S --uninstall --yes >/dev/null 2>&1; $S --from-dir /srv-fix/download/v0.3.0 --release 0.3.0 --skip-attestation; echo "RC3=$?"'
    has 'RC1=0'
    has 'zaslon 0.2.0 (stub)'
    has 'RC2=0'
    has 'RC3=6'
    end
  fi

  if begin "pipe/curl-pipe-sh-style-stdin-with-args"; then
    dk "$IMG_ALPINE_CURL" "$PG"'cat /inst/install.sh | sh -s -- --dry-run; echo "RC1=$?"; cat /inst/install.sh | sh; echo "RC2=$?"; ~/.local/bin/zaslon version'
    has 'RC1=0'
    has 'nothing was changed'
    has 'RC2=0'
    has 'zaslon 0.2.0 (stub)'
    end
  fi

  if begin "partial-script/every-line-prefix-and-byte-prefix-does-nothing"; then
    DOCKER_EXTRA='--network none'
    dk "$IMG_ALPINE_CURL" 'f=/inst/install.sh; total=$(wc -l <$f | tr -d " "); size=$(wc -c <$f | tr -d " "); bad=0; runs=0
check() { runs=$((runs+1)); if [ -n "$(ls -A /home/t)" ] || [ -n "$(ls -d /tmp/zaslon-install.* 2>/dev/null)" ]; then bad=$((bad+1)); echo "SIDE-EFFECT at $1"; fi; case "$2" in *"zaslon installer"*|*"  ok "*|*"warning: "*) bad=$((bad+1)); echo "INSTALLER-OUTPUT at $1: $2";; esac; }
n=1; while [ $n -lt $total ]; do o=$(head -n $n $f | sh 2>&1); check "line-prefix-$n" "$o"; n=$((n+1)); done
b=1; while [ $b -lt $size ]; do o=$(head -c $b $f | sh 2>&1); check "byte-prefix-$b" "$o"; b=$((b+97)); done
b=$((size-90)); while [ $b -lt $((size-1)) ]; do o=$(head -c $b $f | sh 2>&1); check "tail-byte-prefix-$b" "$o"; b=$((b+1)); done
echo "PREFIXES=$runs BAD=$bad (the last prefix, minus only the final newline, is the complete script and is not a truncation)"; o=$(sh $f --help 2>&1); echo "$o" | head -1'
    has 'BAD=0'
    has_re 'PREFIXES=[0-9]{3,}'
    has 'Zaslon installer'
    lacks 'SIDE-EFFECT'
    lacks 'INSTALLER-OUTPUT'
    end
  fi

  if begin "injection/version-strings-and-options"; then
    dk "$IMG_ALPINE_CURL" "$PG"'try() { rm -f /tmp/pwn; "$@" >/tmp/o 2>&1; rc=$?; if [ -e /tmp/pwn ]; then echo "PWNED: $*"; fi; echo "rc=$rc $(head -c 90 /tmp/o | tr "\n" " ")"; }
try env ZASLON_VERSION="0.1.0;touch /tmp/pwn" sh /inst/install.sh
try env ZASLON_VERSION="\$(touch /tmp/pwn)" sh /inst/install.sh
try env ZASLON_VERSION="\`touch /tmp/pwn\`" sh /inst/install.sh
try env ZASLON_VERSION="1.0.0 && touch /tmp/pwn" sh /inst/install.sh
try env ZASLON_VERSION="../../etc/passwd" sh /inst/install.sh
try env ZASLON_VERSION="-1.0.0" sh /inst/install.sh
try env ZASLON_VERSION="1.0.0
touch /tmp/pwn" sh /inst/install.sh
try sh /inst/install.sh --release "9.9.9|touch /tmp/pwn"
try sh /inst/install.sh --release "--help"
try sh /inst/install.sh "--install-dir=/tmp/x;touch /tmp/pwn" --bogus
try sh /inst/install.sh ";touch /tmp/pwn"
echo DONE'
    has 'DONE'
    lacks 'PWNED'
    # every attempt must be a usage error (rc=2), never a network or install attempt
    [ "$(printf '%s\n' "$OUT" | grep -c '^rc=2 ')" = 11 ] || CASE_FAILS="$CASE_FAILS | not all 11 attempts were rejected with rc=2"
    end
  fi
  if begin "injection/install-dir-metacharacters-are-literal-newline-refused"; then
    dk "$IMG_ALPINE_CURL" "$PG"'rm -f /tmp/pwn; ZASLON_INSTALL_DIR="/home/t/\$(touch /tmp/pwn);\`touch /tmp/pwn\`" sh /inst/install.sh >/dev/null 2>&1; echo "RC1=$?"; echo "FOUND=$(find /home/t -name zaslon -type f)"; test -e /tmp/pwn && echo PWNED; ZASLON_INSTALL_DIR="/home/t/a
b" sh /inst/install.sh; echo "RC2=$?"; ZASLON_INSTALL_DIR="/home/t/esc$(printf "\033")[31m" sh /inst/install.sh; echo "RC3=$?"'
    has 'RC1=0'
    has 'FOUND=/home/t/$(touch '
    lacks 'PWNED'
    has 'RC2=2'
    has 'control characters'
    has 'RC3=2'
    end
  fi
  if begin "injection/test-hooks-refused-outside-test-mode-and-for-real-hosts"; then
    dk "$IMG_ALPINE_CURL" 'S="sh /inst/install.sh"; ZASLON_TEST_BASE_URL=http://127.0.0.1:1 $S; echo "RC1=$?"; ZASLON_TEST_UNAME_S=Linux $S; echo "RC2=$?"; ZASLON_TEST_MODE=1 ZASLON_TEST_BASE_URL=http://evil.example.com:80 $S; echo "RC3=$?"; ZASLON_TEST_MODE=1 ZASLON_TEST_BASE_URL="http://127.0.0.1:1;touch /tmp/pwn" $S; echo "RC4=$?"; ZASLON_TEST_MODE=1 ZASLON_TEST_BASE_URL=https://github.com/x $S; echo "RC5=$?"; test -e /tmp/pwn && echo PWNED'
    has 'RC1=2'
    has 'only for the installer test suite'
    has 'RC2=2'
    has 'RC3=2'
    has 'loopback or host.docker.internal'
    has 'RC4=2'
    has 'RC5=2'
    lacks 'PWNED'
    end
  fi
  if begin "injection/PATH-and-env-do-not-leak-into-decisions (HOME with spaces and quotes)"; then
    dk "$IMG_ALPINE_CURL" "$PG"'mkdir -p "/home/t/h o'"'"'me"; HOME="/home/t/h o'"'"'me" sh /inst/install.sh; echo "RC=$?"; HOME="/home/t/h o'"'"'me" sh /inst/install.sh --uninstall --yes; echo "RC2=$?"'
    has 'RC=0'
    has 'RC2=0'
    end
  fi
}

# A real release downloaded with `gh release download vX -D DIR` (the assets are never stored in the
# repository). Runs on the host with the real cosign: set ZASLON_REAL_RELEASE_DIR, ZASLON_REAL_RELEASE_REPO
# (owner/name the release was built in) and ZASLON_REAL_RELEASE_VERSION. The gh attestation is skipped
# because it needs the network and a repository that supports attestations.
run_real_release() {
  [ -n "${ZASLON_REAL_RELEASE_DIR:-}" ] || return 0
  local dir=$ZASLON_REAL_RELEASE_DIR repo=${ZASLON_REAL_RELEASE_REPO:?} v=${ZASLON_REAL_RELEASE_VERSION:?} home
  home=$(mktemp -d)
  if begin "real-release/genuine-assets-verify-with-real-cosign"; then
    OUT=$(HOME=$home ZASLON_TEST_MODE=1 ZASLON_TEST_REPO=$repo sh "$INSTALLER" --from-dir "$dir" --release "$v" --verify-only --skip-attestation 2>&1; echo "RC=$?")
    has 'RC=0'
    has 'checksums.txt signed by the '"$repo"' release workflow on main'
    has 'matches the signed checksums.txt'
    end
  fi
  if begin "real-release/wrong-repository-identity-is-rejected"; then
    OUT=$(HOME=$home ZASLON_TEST_MODE=1 ZASLON_TEST_REPO=lukassto/not-this-repo sh "$INSTALLER" --from-dir "$dir" --release "$v" --verify-only --skip-attestation 2>&1; echo "RC=$?")
    has 'RC=7'
    has 'cosign could not verify checksums.txt'
    end
  fi
  if begin "real-release/edited-checksums-are-rejected"; then
    local t
    t=$(mktemp -d)
    cp "$dir"/* "$t"/
    printf '%s  extra.tar.gz\n' "$(printf x | shasum -a 256 | cut -d' ' -f1)" >>"$t/checksums.txt"
    OUT=$(HOME=$home ZASLON_TEST_MODE=1 ZASLON_TEST_REPO=$repo sh "$INSTALLER" --from-dir "$t" --release "$v" --verify-only --skip-attestation 2>&1; echo "RC=$?")
    has 'RC=7'
    rm -rf "$t"
    end
  fi
  rm -rf "$home"
}

# ----------------------------------------------------------------------- main

[ -x /usr/local/bin/docker ] || command -v docker >/dev/null || {
  echo "docker not found" >&2
  exit 2
}
T_ALL=$(now_ms)
build_fixtures
T_FIX=$(now_ms)
start_server
build_images
T_IMG=$(now_ms)
echo "fixtures ready, server on 127.0.0.1:$PORT, images ready ($((T_FIX - T_ALL))ms fixtures, $((T_IMG - T_FIX))ms server+images)"
echo "shell versions: alpine=$(docker run --rm "$IMG_ALPINE_CURL" sh --help 2>&1 | head -1) | debian sh -> $(docker run --rm "$IMG_DEBIAN_CURL" readlink -f /bin/sh)"
run_cases
run_real_release
T_END=$(now_ms)
printf '\n'
printf '%s\n' "${REPORT[@]}"
printf '\n%d passed, %d failed, total %dms (cases %dms)\n' "$PASS" "$FAIL" "$((T_END - T_ALL))" "$((T_END - T_IMG))"
[ "$FAIL" = 0 ]
