#!/usr/bin/env bash
# Builds the release files into dist/ and verifies them, without publishing anything: the archives from goreleaser,
# the MCPB bundles from scripts/mcpb.sh, and checksums.txt over both. Usage:
#   scripts/package.sh        a snapshot of the working tree, as on a pull request
#   scripts/package.sh TAG    the release of TAG, which must be checked out and clean. goreleaser's before hooks,
#                             which run the whole test suite, run first.
# It needs goreleaser and Go (mise install), Node with npm, jq, unzip and shasum.
set -euo pipefail

TAG="${1:-}"
cd "$(dirname "$0")/.."

# The official MCPB CLI, at the version in scripts/mcpb-cli's lockfile. It's installed outside the repository, so
# that goreleaser doesn't see a dirty tree.
TOOLS=$(mktemp -d)
trap 'rm -rf "$TOOLS"' EXIT
cp scripts/mcpb-cli/package.json scripts/mcpb-cli/package-lock.json "$TOOLS/"
(cd "$TOOLS" && npm ci --ignore-scripts --no-audit --no-fund)
export MCPB="$TOOLS/node_modules/.bin/mcpb"

if [ -n "$TAG" ]; then
  GORELEASER_CURRENT_TAG="$TAG" goreleaser release --clean --skip=publish,announce
else
  goreleaser release --clean --snapshot --skip=before,publish,announce
fi

VERSION=$(jq -r '.version' dist/metadata.json)
if [ -n "$TAG" ] && [ "$VERSION" != "${TAG#v}" ]; then
  echo "goreleaser built version $VERSION, not ${TAG#v}" >&2
  exit 1
fi

scripts/mcpb.sh "$VERSION"
(cd dist && shasum -a 256 -- *.tar.gz *.zip *.mcpb >checksums.txt)
scripts/verify-release.sh "$VERSION"
