#!/usr/bin/env bash
# Prints the release notes of TAG: docs/releases/TAG.md when there is one, otherwise a short overview with links.
# The release workflow appends the container image to them. Usage:
#   scripts/release-notes.sh TAG
# It links into GITHUB_REPOSITORY, which GitHub Actions sets.
set -euo pipefail

TAG="${1:?usage: scripts/release-notes.sh TAG}"
BASE="${GITHUB_SERVER_URL:-https://github.com}/${GITHUB_REPOSITORY:?set GITHUB_REPOSITORY to owner/name}/blob/$TAG"
cd "$(dirname "$0")/.."

if [ -f "docs/releases/$TAG.md" ]; then
  cat "docs/releases/$TAG.md"
  exit
fi

cat <<NOTES
A [code mode](https://blog.cloudflare.com/code-mode) MCP server for Paperless-ngx: its whole REST API through three
tools, \`search\`, \`describe\` and \`execute\`. It is read-only unless you configure otherwise. The project is
exploratory: before 1.0, tools, configuration and defaults may change in any release.

- [Install and configure]($BASE/README.md)
NOTES
if [ -f docs/migration.md ]; then
  echo "- [Migrate from paperless-ngx-mcp]($BASE/docs/migration.md)"
fi
cat <<'NOTES'

Each of macOS, Linux and Windows, on amd64 and arm64, has an archive and an MCPB bundle. `checksums.txt` covers all
of them.
NOTES
