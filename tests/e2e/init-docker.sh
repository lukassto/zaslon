#!/usr/bin/env bash
# End to end test of `zaslon init`, `doctor` and `uninstall` in a throwaway Linux container.
#
#   bash tests/e2e/init-docker.sh
#
# Needs: docker, go. Builds a static linux binary for the container architecture, mounts it
# read-only together with init_e2e.py, and runs the scenarios on a pty with a clean HOME and
# a fake `claude`. One container, removed on exit, hard timeout of 120 seconds.
set -euo pipefail
HERE=$(cd "$(dirname "$0")" && pwd)
ROOT=$HERE/../..
# shellcheck source=scripts/images.sh
. "$ROOT/scripts/images.sh"
IMAGE=$(image_ref "$PYTHON_IMAGE")
NAME=zaslon-it-e2e-$$
WORK=$(mktemp -d)

cleanup() {
  docker rm -f "$NAME" >/dev/null 2>&1 || true
  rm -rf "$WORK"
}
trap cleanup EXIT

ARCH=$(docker version --format '{{.Server.Arch}}')
(cd "$ROOT" && CGO_ENABLED=0 GOOS=linux GOARCH="$ARCH" go build -trimpath -o "$WORK/zaslon" ./cmd/zaslon)

# The fake claude only answers --version, which is all the host checks ask of it.
printf '#!/bin/sh\necho "2.1.300 (Claude Code)"\n' >"$WORK/claude"
chmod +x "$WORK/claude"

docker run -d --name "$NAME" --network none \
  -v "$WORK/zaslon:/opt/zaslon:ro" -v "$WORK/claude:/fakebin/claude:ro" \
  -v "$HERE/init_e2e.py:/e2e/init_e2e.py:ro" \
  "$IMAGE" sleep 130 >/dev/null
# The working directory is the project directory: the binary must not live inside it.
docker exec -w /root "$NAME" timeout 120 python3 -I /e2e/init_e2e.py
