#!/usr/bin/env bash
# Collects the built binaries into versioned archives under dist/.
# Assumes `wails build` and the CLI build already ran for the host platform.
set -euo pipefail

VERSION="${1:-dev}"
ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
DIST="$ROOT/dist"
BIN="$ROOT/build/bin"

GOOS="$(go env GOHOSTOS)"
GOARCH="$(go env GOHOSTARCH)"
NAME="nettools-${VERSION}-${GOOS}-${GOARCH}"

mkdir -p "$DIST"
STAGE="$(mktemp -d)"
trap 'rm -rf "$STAGE"' EXIT

case "$GOOS" in
  darwin)
    APP="$BIN/nettools.app"
    [ -d "$APP" ] || { echo "erro: $APP não encontrado (rode 'make gui' antes)" >&2; exit 1; }
    cp -R "$APP" "$STAGE/"
    cp "$BIN/nettools-cli" "$STAGE/nettools-cli"
    chmod +x "$STAGE/nettools-cli"
    if command -v codesign >/dev/null 2>&1; then
      # Ad-hoc signature so the bundle runs locally without Gatekeeper errors.
      codesign --force --deep --sign - "$STAGE/nettools.app" >/dev/null 2>&1 || true
    fi
    ARCHIVE="$DIST/${NAME}.zip"
    (cd "$STAGE" && zip -qry "$ARCHIVE" .)
    ;;
  windows)
    cp "$BIN/nettools.exe" "$STAGE/"
    cp "$BIN/nettools-cli.exe" "$STAGE/"
    ARCHIVE="$DIST/${NAME}.zip"
    if command -v zip >/dev/null 2>&1; then
      (cd "$STAGE" && zip -qry "$ARCHIVE" .)
    else
      # Windows runners have no zip on PATH; the System32 bsdtar writes zip
      # via -a (MSYS converts the paths for the native executable).
      /c/Windows/System32/tar.exe -a -cf "$ARCHIVE" -C "$STAGE" .
    fi
    ;;
  *)
    cp "$BIN/nettools" "$STAGE/"
    cp "$BIN/nettools-cli" "$STAGE/"
    ARCHIVE="$DIST/${NAME}.tar.gz"
    tar -czf "$ARCHIVE" -C "$STAGE" .
    ;;
esac

echo "artefato: $ARCHIVE"
ls -lh "$ARCHIVE"