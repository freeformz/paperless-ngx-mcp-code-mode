#!/usr/bin/env bash
# Snapshot CI only. Print one Actions output; anything we can't prove is docs-only gets a full build.
set -euo pipefail

only_docs() {
  local change path seen=false
  while IFS= read -r -d '' change; do
    IFS= read -r -d '' path || return 1
    # The first two fields of a raw diff are old and new modes. Only ordinary files (or absent sides) qualify.
    [[ $change =~ ^:(100644|000000)' '(100644|000000)' ' ]] || return 1
    case "$path" in
      AGENTS.md|CONTRIBUTING.md|docs/*.md) seen=true ;;
      *) return 1 ;;
    esac
  done
  [[ $seen == true ]]
}

docs_only() {
  [[ ${BASE_SHA:-} =~ ^[0-9a-f]{40}$ && ${GITHUB_SHA:-} == "$(git rev-parse --verify HEAD)" ]] || return 1
  case ${GITHUB_EVENT_NAME:-} in
    pull_request)
      # checkout tests the synthetic merge, not the PR head. Its first parent must be the event's base.
      git rev-parse --verify -q HEAD^2 >/dev/null || return 1
      [[ $(git rev-parse --verify HEAD^1) == "$BASE_SHA" ]] || return 1
      ;;
    push)
      [[ ${FORCED:-} == false ]] || return 1
      git merge-base --is-ancestor "$BASE_SHA" HEAD || return 1
      ;;
    *) return 1 ;;
  esac

  # Check both sides of renames, including deletions, and never split a filename on whitespace or newlines.
  git diff --raw -z --no-renames --ignore-submodules=none "$BASE_SHA" HEAD -- | only_docs
}

if docs_only; then
  echo 'docs-only=true'
else
  echo 'docs-only=false'
fi
