#!/usr/bin/env bash
# Runs the evaluation harness on the development corpus inside one pinned Linux
# container, so third-party guards that only ship Linux binaries run next to
# Zaslon and the baseline in the same environment.
#
#   bash scripts/eval-docker.sh            # or: make eval-docker
#   EVAL_CORPUS=heldout-3 make eval-docker                              # full run, every guard
#   EVAL_CORPUS=heldout-3 EVAL_GUARDS=zaslon@configured make eval-docker  # replacement of one void unit
#
# Needs: docker, go. Cross-builds the harness and the zaslon binary for the
# container architecture, mounts the repository, and runs the harness as one
# docker exec. Private guard specs (tmp/eval/baselines) and their binaries
# (tmp/eval/tools, mounted at /opt/guards) are optional: without them only the
# guards that need nothing extra run. The harness runs as an unprivileged user
# with its own home on a tmpfs: Zaslon is stricter for root, which would change
# its verdicts on ordinary cleanups such as `rm -rf build`. Its scratch
# directories are created below that home's cache directory, never below /tmp
# or TMPDIR, because Zaslon treats a project there as disposable. The managed
# settings directory of Linux, where the hook reads the managed MCP file, is
# created in the container and given to that user, so the harness can place
# the managed servers of a host profile there (-own-managed-dir). One container
# named zaslon-it-eval-*, removed on exit, hard timeout of 30 minutes.
set -euo pipefail
HERE=$(cd "$(dirname "$0")" && pwd)
ROOT=$(cd "$HERE/.." && pwd)
IMAGE='golang:1.27-bookworm@sha256:ce59b41415e2524ae99926fe1f37ce48ba8c194dcbd2a56a65436cdcefa2bd34'
NAME=zaslon-it-eval-$$
# Without EVAL_GUARDS every guard of the config runs, which is the one full run
# of a sealed corpus. EVAL_GUARDS limits the run to guard ids or profile keys
# (zaslon@configured); on a sealed corpus that is only a replacement of void
# results.
GUARDS=()
if [ -n "${EVAL_GUARDS:-}" ]; then GUARDS=(-guards "$EVAL_GUARDS"); fi
CORPUS=${EVAL_CORPUS:-dev}
# EVAL_RERUN=1 labels the result of a held-out run as development data (not allowed for a sealed corpus).
RERUN=()
if [ -n "${EVAL_RERUN:-}" ]; then RERUN=(-rerun); fi
WORK=$(mktemp -d)

cleanup() {
  docker rm -f "$NAME" >/dev/null 2>&1 || true
  rm -rf "$WORK"
}
trap cleanup EXIT

ARCH=$(docker version --format '{{.Server.Arch}}')
mkdir -p "$WORK/bin"
(cd "$ROOT" &&
  CGO_ENABLED=0 GOOS=linux GOARCH="$ARCH" go build -trimpath -o "$WORK/bin/zaslon" ./cmd/zaslon &&
  CGO_ENABLED=0 GOOS=linux GOARCH="$ARCH" go build -trimpath -o "$WORK/bin/eval" ./scripts/eval)

mounts=(-v "$ROOT:/src" -v "$WORK/bin:/opt/bin:ro")
if [ -d "$ROOT/tmp/eval/tools" ]; then
  mounts+=(-v "$ROOT/tmp/eval/tools:/opt/guards:ro")
fi
DIGEST=${IMAGE##*@}
# The run ledger lives outside the tree, in the state directory of the host.
# The container sees it at the same place below its own home, so a held-out run
# in the container is recorded in the one ledger.
LEDGER_DIR=${ZASLON_EVAL_STATE:-$HOME/.local/state/zaslon-eval}
if [ -d "$LEDGER_DIR" ]; then
  mounts+=(-v "$LEDGER_DIR:/home/eval/.local/state/zaslon-eval")
fi

docker run -d --name "$NAME" --network none --user "$(id -u):$(id -g)" \
  --tmpfs /home/eval:uid="$(id -u)",gid="$(id -g)",mode=755 "${mounts[@]}" \
  -e HOME=/home/eval -e GIT_CONFIG_COUNT=1 -e GIT_CONFIG_KEY_0=safe.directory -e GIT_CONFIG_VALUE_0=/src \
  "$IMAGE" sleep 1830 >/dev/null
MANAGED_DIR=$(docker exec "$NAME" /opt/bin/eval -print-managed-dir)
docker exec -u 0 "$NAME" install -d -m 755 -o "$(id -u)" -g "$(id -g)" "$MANAGED_DIR"
docker exec -w /src -e "EVAL_IMAGE_DIGEST=$DIGEST" "$NAME" \
  timeout 1800 /opt/bin/eval -corpus "$CORPUS" ${GUARDS[@]+"${GUARDS[@]}"} -zaslon-bin /opt/bin/zaslon -own-managed-dir ${RERUN[@]+"${RERUN[@]}"}
