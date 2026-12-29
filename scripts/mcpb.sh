#!/usr/bin/env bash
# Builds one MCPB bundle per platform from goreleaser's binaries in dist/, with manifest.json's version, platform
# and binary name filled in, using the official MCPB CLI. scripts/package.sh runs it. Usage:
#   MCPB=path/to/mcpb scripts/mcpb.sh VERSION
# The bundles are written to dist/.
set -euo pipefail

VERSION="${1:?usage: scripts/mcpb.sh VERSION}"
: "${MCPB:?set MCPB to the mcpb CLI, as scripts/package.sh does}"
NAME=paperless-ngx-mcp-code-mode
ROOT=$(cd "$(dirname "$0")/.." && pwd)

WORK=$(mktemp -d)
trap 'rm -rf "$WORK"' EXIT

jq -r '.[] | select(.type == "Binary") | [.path, .goos, .goarch] | @tsv' "$ROOT/dist/artifacts.json" >"$WORK/binaries"
while IFS=$'\t' read -r BINARY_PATH GOOS GOARCH; do
  case "$GOOS" in
    darwin)  PLATFORM=darwin EXT= ;;
    linux)   PLATFORM=linux EXT= ;;
    windows) PLATFORM=win32 EXT=.exe ;;
    *)       echo "unknown OS $GOOS" >&2; exit 1 ;;
  esac

  BUNDLE_DIR="$WORK/${GOOS}_${GOARCH}"
  mkdir -p "$BUNDLE_DIR/server"
  cp "$ROOT/$BINARY_PATH" "$BUNDLE_DIR/server/$NAME$EXT"
  chmod 755 "$BUNDLE_DIR/server/$NAME$EXT"
  cp "$ROOT/LICENSE" "$ROOT/THIRD_PARTY_NOTICES.txt" "$BUNDLE_DIR/"
  # Each bundle is for one platform, so it needs no platform_overrides.
  jq --arg version "$VERSION" --arg platform "$PLATFORM" --arg ext "$EXT" '
    .version = $version
    | .compatibility.platforms = [$platform]
    | .server.entry_point += $ext
    | .server.mcp_config.command += $ext
    | del(.server.mcp_config.platform_overrides)
  ' "$ROOT/manifest.json" >"$BUNDLE_DIR/manifest.json"

  "$MCPB" pack "$BUNDLE_DIR" "$ROOT/dist/${NAME}_${VERSION}_${GOOS}_${GOARCH}.mcpb"
done <"$WORK/binaries"
