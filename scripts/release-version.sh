#!/usr/bin/env bash
# Checks a release tag and prints what the release workflow needs to know about it, as GITHUB_OUTPUT lines.
# The tag must be "v" plus a SemVer version without build metadata (a Docker tag can't hold "+"), and HEAD, the
# tagged commit, must be on main. latest is true for the highest final (not prerelease) version on main. Usage:
#   scripts/release-version.sh TAG
set -euo pipefail

TAG="${1:?usage: scripts/release-version.sh TAG}"
MAIN="${MAIN_REF:-origin/main}"

NUM='(0|[1-9][0-9]*)'
ID="($NUM|[0-9]*[A-Za-z-][0-9A-Za-z-]*)"
FINAL="^v$NUM\.$NUM\.$NUM$"
SEMVER="^v$NUM\.$NUM\.$NUM(-$ID(\.$ID)*)?$"

fail() {
  echo "::error::$*" >&2
  exit 1
}

[[ $TAG =~ $SEMVER ]] || fail "tag '$TAG' is not vMAJOR.MINOR.PATCH[-PRERELEASE]"
COMMIT=$(git rev-parse --verify --quiet "refs/tags/$TAG^{commit}") || fail "no tag '$TAG'"
[ "$COMMIT" = "$(git rev-parse HEAD)" ] || fail "tag '$TAG' is not the checked out commit"
git merge-base --is-ancestor "$COMMIT" "$MAIN" || fail "tag '$TAG' ($COMMIT) is not on $MAIN"

PRERELEASE=true
LATEST=false
if [[ $TAG =~ $FINAL ]]; then
  PRERELEASE=false
  HIGHEST=$(git tag --merged "$MAIN" --list 'v*' | grep -E "$FINAL" | sort -V | tail -n 1)
  if [ "$HIGHEST" = "$TAG" ]; then
    LATEST=true
  fi
fi

printf 'version=%s\nprerelease=%s\nlatest=%s\n' "${TAG#v}" "$PRERELEASE" "$LATEST"
