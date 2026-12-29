#!/usr/bin/env bash
# Verifies the release files in dist/: the six archives and six MCPB bundles of VERSION, and checksums.txt over all
# of them. scripts/package.sh runs it. Usage:
#   MCPB=path/to/mcpb scripts/verify-release.sh VERSION
set -euo pipefail

VERSION="${1:?usage: scripts/verify-release.sh VERSION}"
: "${MCPB:?set MCPB to the mcpb CLI, as scripts/package.sh does}"
NAME=paperless-ngx-mcp-code-mode
ROOT=$(cd "$(dirname "$0")/.." && pwd)
DIST="$ROOT/dist"

WORK=$(mktemp -d)
trap 'rm -rf "$WORK"' EXIT

fail() {
  echo "verify-release: $*" >&2
  exit 1
}

# same_list WHAT EXPECTED ACTUAL compares two lists, one item per line, ignoring order.
same_list() {
  diff <(sort <<<"$2") <(sort <<<"$3") >&2 || fail "unexpected $1 (< expected, > actual)"
}

# The source manifest's environment is what a bundle passes the server: every setting comes from the install dialog,
# with no fixed or development values, the token is stored as a secret and the default policy is read-only.
jq -e '
  .user_config as $config
  | .server.mcp_config.env
    == {
      PAPERLESS_URL: "${user_config.paperless_url}",
      PAPERLESS_TOKEN: "${user_config.paperless_token}",
      PAPERLESS_MCP_POLICIES: "${user_config.policies}",
      PAPERLESS_MCP_DOWNLOAD_DIR: "${user_config.download_dir}",
      PAPERLESS_MCP_UPLOAD_DIRS: "${user_config.upload_dir}"
    }
  and ($config | keys) == ["download_dir", "paperless_token", "paperless_url", "policies", "upload_dir"]
  and $config.paperless_token.sensitive
  and $config.policies.default == "read-only|op.onlyReads"
  and ([$config.paperless_url, $config.paperless_token] | all(.required and (has("default") | not)))
  and .server.mcp_config.args == ["mcp"]
' "$ROOT/manifest.json" >/dev/null || fail "manifest.json's env or user_config changed; check it and update this script"

# check_binary FILE GOOS GOARCH checks what a binary was built for and how.
check_binary() {
  local info setting
  info=$(go version -m "$1")
  for setting in "GOOS=$2" "GOARCH=$3" CGO_ENABLED=0 -trimpath=true; do
    grep -qF -- "build	$setting" <<<"$info" || fail "$1: not built with $setting"
  done
  if [ "$2/$3" = "$(go env GOHOSTOS)/$(go env GOHOSTARCH)" ]; then
    [ "$("$1" --version)" = "$NAME version $VERSION" ] || fail "$1: --version is not $VERSION"
  fi
}

expected=""
for os in darwin linux windows; do
  for arch in amd64 arm64; do
    ext="" archive_ext=tar.gz platform=$os
    if [ "$os" = windows ]; then
      ext=.exe archive_ext=zip platform=win32
    fi
    base="${NAME}_${VERSION}_${os}_${arch}"
    archive="$base.$archive_ext"
    bundle="$base.mcpb"
    expected+="$archive"$'\n'"$bundle"$'\n'
    [ -f "$DIST/$archive" ] || fail "missing $archive"
    [ -f "$DIST/$bundle" ] || fail "missing $bundle"

    a="$WORK/$base/archive" b="$WORK/$base/bundle"
    mkdir -p "$a" "$b"
    if [ "$archive_ext" = zip ]; then
      unzip -q "$DIST/$archive" -d "$a"
    else
      tar -xzf "$DIST/$archive" -C "$a"
    fi
    unzip -q "$DIST/$bundle" -d "$b"

    same_list "files in $archive" "$(printf '%s\n' "$NAME$ext" LICENSE README.md THIRD_PARTY_NOTICES.txt)" \
      "$(cd "$a" && find . -type f | sed 's|^\./||')"
    same_list "files in $bundle" \
      "$(printf '%s\n' "server/$NAME$ext" LICENSE THIRD_PARTY_NOTICES.txt manifest.json)" \
      "$(cd "$b" && find . -type f | sed 's|^\./||')"
    for f in LICENSE THIRD_PARTY_NOTICES.txt; do
      cmp "$ROOT/$f" "$a/$f" || fail "$archive: $f differs from the repository's"
      cmp "$ROOT/$f" "$b/$f" || fail "$bundle: $f differs from the repository's"
    done

    # unzip and tar restore the recorded Unix modes. Windows has no executable bit.
    if [ "$os" != windows ]; then
      [ -x "$a/$NAME" ] || fail "$archive: $NAME is not executable"
      [ -x "$b/server/$NAME" ] || fail "$bundle: server/$NAME is not executable"
    fi
    check_binary "$a/$NAME$ext" "$os" "$arch"
    cmp "$a/$NAME$ext" "$b/server/$NAME$ext" || fail "$bundle: its binary differs from $archive's"

    "$MCPB" validate "$b/manifest.json" >/dev/null || fail "$bundle: invalid manifest"
    jq -e --arg version "$VERSION" --arg platform "$platform" --arg entry "server/$NAME$ext" \
      --slurpfile source "$ROOT/manifest.json" '
      .version == $version
      and .compatibility.platforms == [$platform]
      and .server.entry_point == $entry
      and .server.mcp_config.command == "${__dirname}/" + $entry
      and (.server.mcp_config | has("platform_overrides") | not)
      and .server.mcp_config.env == $source[0].server.mcp_config.env
      and .server.mcp_config.args == $source[0].server.mcp_config.args
      and .user_config == $source[0].user_config
    ' "$b/manifest.json" >/dev/null || fail "$bundle: wrong manifest"
  done
done
expected=${expected%$'\n'}

same_list "archives and bundles in dist/" "$expected" \
  "$(cd "$DIST" && find . -maxdepth 1 -type f \( -name '*.tar.gz' -o -name '*.zip' -o -name '*.mcpb' \) | sed 's|^\./||')"
same_list "files in checksums.txt" "$expected" "$(awk '{print $2}' "$DIST/checksums.txt")"
(cd "$DIST" && shasum -a 256 -c checksums.txt >/dev/null) || fail "checksum mismatch"

echo "verified 6 archives, 6 MCPB bundles and checksums.txt for $VERSION"
