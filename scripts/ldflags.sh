#!/usr/bin/env bash
# Prints the -ldflags string for a build. Every knob is overridable through the
# environment, so a build can be pointed at another release source without
# editing code:
#
#   VERSION=v1.4.0 \
#   UPDATES_API=https://api.github.com/repos/me/nettools/releases \
#   NEW_VERSION_URL=https://example.com/download/{version} \
#   ./scripts/ldflags.sh
#
# Unset variables fall back to the defaults baked into version.go.
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
VERSION="${VERSION:-$(git -C "$ROOT" describe --tags --always --dirty 2>/dev/null || echo dev)}"

flags=(-s -w "-X main.version=${VERSION}")

add() { # add <var> <value>
  local var="$1" val="$2"
  if [ -n "$val" ]; then
    flags+=("-X main.${var}=${val}")
  fi
}

add appName "${APP_NAME:-}"
add updatesAPI "${UPDATES_API:-}"
add newVersionURL "${NEW_VERSION_URL:-}"
add updateCheckMinutes "${UPDATE_CHECK_MINUTES:-}"

printf '%s ' "${flags[@]}"
