#!/usr/bin/env bash
# Builds one MCPB bundle per platform from goreleaser's binaries in dist/,
# with manifest.json's version and platform filled in. Usage:
#   scripts/mcpb.sh VERSION
# The bundles are written to dist/.
set -euo pipefail

VERSION="${1:?usage: scripts/mcpb.sh VERSION}"
NAME=paperless-ngx-mcp-code-mode
ROOT=$(cd "$(dirname "$0")/.." && pwd)

jq -c '.[] | select(.type == "Binary")' "$ROOT/dist/artifacts.json" | while read -r artifact; do
  BINARY_PATH=$(jq -r '.path' <<<"$artifact")
  GOOS=$(jq -r '.goos' <<<"$artifact")
  GOARCH=$(jq -r '.goarch' <<<"$artifact")

  case "$GOOS" in
    darwin)  PLATFORM=darwin ;;
    linux)   PLATFORM=linux ;;
    windows) PLATFORM=win32 ;;
    *)       echo "unknown OS $GOOS, skipping" >&2; continue ;;
  esac

  BINARY="$NAME"
  if [ "$GOOS" = windows ]; then
    BINARY="$NAME.exe"
  fi

  BUNDLE_DIR=$(mktemp -d)
  mkdir -p "$BUNDLE_DIR/server"
  cp "$ROOT/$BINARY_PATH" "$BUNDLE_DIR/server/$BINARY"
  chmod +x "$BUNDLE_DIR/server/$BINARY"
  jq --arg version "$VERSION" --arg platform "$PLATFORM" \
    '.version = $version | .compatibility.platforms = [$platform]' \
    "$ROOT/manifest.json" >"$BUNDLE_DIR/manifest.json"

  BUNDLE="$ROOT/dist/${NAME}_${VERSION}_${GOOS}_${GOARCH}.mcpb"
  rm -f "$BUNDLE"
  (cd "$BUNDLE_DIR" && zip -qr "$BUNDLE" .)
  rm -rf "$BUNDLE_DIR"
  echo "built $BUNDLE"
done
