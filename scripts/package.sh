#!/usr/bin/env bash
# Builds the release files into dist/ and verifies them, without publishing anything: the archives from goreleaser,
# the MCPB bundles from scripts/mcpb.sh, and checksums.txt over both. Usage:
#   scripts/package.sh        a snapshot of the working tree, as on a pull request
#   scripts/package.sh TAG    the release of TAG, which must be checked out and clean. goreleaser's before hooks,
#                             which run the whole test suite, run first.
# It needs goreleaser and Go (mise install), bmcpb, jq, unzip and shasum.
set -euo pipefail

TAG="${1:-}"
cd "$(dirname "$0")/.."

# The bloody-mcpb action sets MCPB to an absolute path. Check it before starting goreleaser.
if ! MCPB=$(command -v -- "${MCPB:-bmcpb}") || [[ ! -f $MCPB || ! -x $MCPB ]]; then
  echo "package: install bmcpb on PATH or set MCPB to its executable path (see CONTRIBUTING.md)" >&2
  exit 1
fi
export MCPB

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
