#!/usr/bin/env bash
# Assembles the Dockerfile's build context from a goreleaser dist directory: the Linux binaries that artifacts.json
# names, LICENSE and THIRD_PARTY_NOTICES.txt, and nothing else. Run from the repository root. Usage:
#
#   scripts/image-context.sh <dist-dir> <out-dir>
set -euo pipefail

DIST="${1:?usage: image-context.sh <dist-dir> <out-dir>}"
OUT="${2:?usage: image-context.sh <dist-dir> <out-dir>}"
NAME=paperless-ngx-mcp-code-mode

# <out-dir> must not exist yet: everything in it goes into the image.
mkdir "$OUT" "$OUT/cache"
cp LICENSE THIRD_PARTY_NOTICES.txt "$OUT/"

for arch in amd64 arm64; do
  path=$(jq -r --arg arch "$arch" --arg name "$NAME" \
    '[.[] | select(.type == "Binary" and .goos == "linux" and .goarch == $arch and .extra.ID == $name)]
     | if length == 1 then .[0].path else error("want one linux/\($arch) binary, got \(length)") end' \
    "$DIST/artifacts.json")
  mkdir -p "$OUT/linux/$arch"
  # artifacts.json paths start with goreleaser's dist directory, wherever it has been downloaded to since.
  cp "$DIST/${path#dist/}" "$OUT/linux/$arch/$NAME"
done

# The image keeps the files' modes, and an artifact download loses the executable bit.
chmod -R u=rwX,go=rX "$OUT"
chmod 0755 "$OUT"/linux/*/"$NAME"
