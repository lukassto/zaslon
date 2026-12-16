#!/usr/bin/env bash
# End to end tests of `zaslon init`, `doctor`, `uninstall` and the dashboard in a throwaway Linux container.
#
#   bash tests/e2e/init-docker.sh
#
# Needs: docker, go. Builds static linux binaries (zaslon and zaslon-ui) for the container
# architecture, mounts them read-only together with the three scripts, and runs the scenarios on a
# pty with a clean HOME and a fake `claude`. init_e2e.py covers init, doctor and uninstall,
# ui_e2e.py the dashboard over HTTP, bundle_e2e.py the verified audit bundle. One container, removed on exit, hard timeout of 120 seconds each.
set -euo pipefail
HERE=$(cd "$(dirname "$0")" && pwd)
ROOT=$HERE/../..
IMAGE='python:3.12-alpine@sha256:c5ba3deef00c7758561a0f03c26f44f10589263d40e732b8748e0d1f38f6dd89'
NAME=zaslon-it-e2e-$$
WORK=$(mktemp -d)

cleanup() {
  docker rm -f "$NAME" >/dev/null 2>&1 || true
  rm -rf "$WORK"
}
trap cleanup EXIT

ARCH=$(docker version --format '{{.Server.Arch}}')
(cd "$ROOT" && CGO_ENABLED=0 GOOS=linux GOARCH="$ARCH" go build -trimpath -o "$WORK/zaslon" ./cmd/zaslon \
  && CGO_ENABLED=0 GOOS=linux GOARCH="$ARCH" go build -trimpath -o "$WORK/zaslon-ui" ./cmd/zaslon-ui)

# The fake claude only answers --version, which is all the host checks ask of it.
printf '#!/bin/sh\necho "2.1.300 (Claude Code)"\n' >"$WORK/claude"
chmod +x "$WORK/claude"

docker run -d --name "$NAME" --network none \
  -v "$WORK/zaslon:/opt/zaslon:ro" -v "$WORK/claude:/fakebin/claude:ro" \
  -v "$WORK/zaslon-ui:/opt/zaslon-ui:ro" \
  -v "$HERE/init_e2e.py:/e2e/init_e2e.py:ro" -v "$HERE/ui_e2e.py:/e2e/ui_e2e.py:ro" -v "$HERE/bundle_e2e.py:/e2e/bundle_e2e.py:ro" \
  "$IMAGE" sleep 330 >/dev/null
# The working directory is the project directory: the binary must not live inside it.
docker exec -w /root "$NAME" timeout 120 python3 -I /e2e/init_e2e.py
docker exec -w /root "$NAME" timeout 120 python3 -I /e2e/ui_e2e.py
docker exec -w /root "$NAME" timeout 120 python3 -I /e2e/bundle_e2e.py
