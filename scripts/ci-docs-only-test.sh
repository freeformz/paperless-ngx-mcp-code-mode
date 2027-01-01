#!/usr/bin/env bash
# Exercise the exact event/checkout comparisons CI makes without any remotes.
set -euo pipefail

classifier=$(cd "$(dirname "$0")" && pwd)/ci-docs-only.sh
repo=$(mktemp -d)
trap 'rm -rf "$repo"' EXIT
cd "$repo"
export GIT_CONFIG_GLOBAL=/dev/null GIT_CONFIG_NOSYSTEM=1
# A caller such as a Git hook can point Git at a different worktree or index even after cd.
repo_vars=$(git rev-parse --local-env-vars)
while IFS= read -r var; do unset "$var"; done <<< "$repo_vars"
git init -q -b main
git config user.name CI
git config user.email ci@example.com

commit() {
  git add -A
  git commit -qm fixture
}

# expect RESULT EVENT BASE [FORCED [CHECKOUT_SHA]]
expect() {
  local got
  got=$(GITHUB_EVENT_NAME=$2 BASE_SHA=$3 FORCED=${4-} GITHUB_SHA=${5-$(git rev-parse HEAD)} "$classifier")
  if [[ $got != "docs-only=$1" ]]; then
    echo "line ${BASH_LINENO[0]}: expected docs-only=$1, got $got" >&2
    exit 1
  fi
}

mkdir -p docs/agents
echo shipped > README.md
echo old > docs/old.md
commit
start=$(git rev-parse HEAD)
git switch -qc topic
git mv docs/old.md 'docs/agents/new name.md'
touch AGENTS.md CONTRIBUTING.md
commit
expect true push "$start" false
expect false push "$start" true
expect false push "$start"
expect false push "$start" false "$start"
expect false push "$(git rev-parse HEAD)" false
expect false push 0000000000000000000000000000000000000000 false 2>/dev/null
expect false push missing false
expect false pull_request "$start"
expect false unknown "$start" false

# The base has advanced since the branch point. Comparing to the topic tip would include the JS change.
git switch -q main
touch prelude.js
commit
base=$(git rev-parse HEAD)
expect false push "$(git rev-parse topic)" false
git merge -q --no-ff -m merge topic
expect true pull_request "$base"
expect false pull_request "$start"
expect true push "$base" false
expect false push "$start" false

base=$(git rev-parse HEAD)
git rm -q AGENTS.md
commit
expect true push "$base" false

# A shipped file renamed into docs is still a deletion outside docs.
base=$(git rev-parse HEAD)
git mv README.md docs/README.md
commit
expect false push "$base" false
base=$(git rev-parse HEAD)
ln -s prelude.js AGENTS.md
commit
expect false push "$base" false

# The newline must not split one unknown path into two docs.
for path in README.md LICENSE THIRD_PARTY_NOTICES.txt manifest.json .mise.toml .github/workflows/ci.yml \
            docs/tool.js unknown.md $'CONTRIBUTING.md\nAGENTS.md'; do
  base=$(git rev-parse HEAD)
  mkdir -p "$(dirname "$path")"
  echo edit >> "$path"
  echo edit >> docs/PRD.md
  commit
  expect false push "$base" false
done
