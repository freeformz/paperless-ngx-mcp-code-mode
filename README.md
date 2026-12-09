# paperless-ngx-mcp-code-mode

> **Status: exploratory / pre-alpha.** `search`, `describe` and `execute` work, including downloads and uploads. The design is in [docs/PRD.md](docs/PRD.md).

This is a "code mode" [MCP](https://modelcontextprotocol.io) server for [Paperless-ngx](https://github.com/paperless-ngx/paperless-ngx), written in Go.

[paperless-ngx-mcp](https://github.com/freeformz/paperless-ngx-mcp) exposes the API as more than 100 individual tools. This server takes a different approach, the one in Cloudflare's [Code Mode](https://blog.cloudflare.com/code-mode), and exposes the **entire** Paperless-ngx REST API through three tools:

| Tool | What it does |
|---|---|
| `search` | Fuzzy full-text search over the API operations (bleve). |
| `describe` | The full detail of one operation: its TypeScript signature, parameters, and request and response shapes. |
| `execute` | Runs JavaScript or TypeScript in a sandbox ([goja](https://github.com/dop251/goja)) against a typed `api` object, and returns the result. |

Agents load three small tool definitions instead of more than a hundred. Multi-step work runs as a single script, and intermediate results never pass through the model's context.

```js
// An example execute script
const tag = (await api.tags_list({ name__iexact: "needs-review" })).results[0];
const ids = [];
for await (const d of api.paginate("documents_list", { is_tagged: false, created__year: 2025 }, { max: 500 })) ids.push(d.id);
await api.bulk_edit({}, { documents: ids, method: "add_tag", parameters: { tag: tag.id } });
return { tagged: ids.length };
```

## Install

Each [release](https://github.com/freeformz/paperless-ngx-mcp-code-mode/releases) has:
- binaries for macOS, Linux and Windows on amd64 and arm64;
- an MCPB bundle per platform (`.mcpb`), which Claude Desktop installs directly. Its install dialog asks for the URL and token, and optionally the call policies (read-only by default), the download directory and one upload directory. The other settings, and more than one upload directory, need the environment variables below.

Or build from source:

```sh
go install github.com/freeformz/paperless-ngx-mcp-code-mode/cmd/paperless-ngx-mcp-code-mode@latest
```

`paperless-ngx-mcp-code-mode mcp` is the MCP server, over stdio. At startup it checks the configuration, fetches your instance's API schema (which also checks the token and that the instance supports API version 10), validates it, and builds the operation model and the TypeScript declarations, or loads them from its cache. Any problem exits non-zero with a message saying what to fix. It then serves MCP on stdin and stdout until stdin closes or it gets a signal; logs go to stderr.

`search({query: "add tag to documents"})` lists matching operations, one per line (`bulk_edit POST /api/documents/bulk_edit/ — Perform a bulk edit operation on a list of documents [write]`), and tolerates typos. `describe({operation: "documents_list", depth: 1})` returns an operation's TypeScript signature with notes, and `describe({operation: "Document"})` a schema; a misspelled name gets "did you mean" suggestions. `execute({code})` runs the script and returns `{result, calls}`, plus `logs` when it logged anything, and `truncated` and `hint` when the result had to be cut to fit. A failing script returns `{error, calls}` and any logs, with the stack mapped to the script's own lines.

An MCP client configuration, for example Claude Code's `.mcp.json`:

```json
{
  "mcpServers": {
    "paperless": {
      "command": "paperless-ngx-mcp-code-mode",
      "args": ["mcp"],
      "env": { "PAPERLESS_URL": "https://paperless.example.com", "PAPERLESS_TOKEN": "…" }
    }
  }
}
```

## How it works

- The server fetches the API schema from your instance at startup (`/api/schema/`). It builds an operation index and TypeScript types from it, and caches them on disk under the schema's hash, so a later start with the same schema skips that work.
- The sandbox has no network, filesystem or environment access. Every API call goes through host functions that check it against the spec and add the auth token. Scripts never see the token.
- Operations that return a file, such as `documents_download_retrieve`, write it to the download directory and return `{path, contentType, bytes, filename}`; the script gets the path, not the bytes. Uploads work the other way: a file field takes a local path, such as `api.documents_post_document_create({}, {document: "/scans/receipt.pdf", tags: [3]})`. The file must be a regular file inside `PAPERLESS_MCP_UPLOAD_DIRS`, and stay inside its directory after symlinks; files in the download directory are refused.
- The server is read-only by default: every write is blocked, except three POSTs that only read: `documents_selection_data_create`, `storage_paths_test` and `bulk_download`. [Call policies](#call-policies) can allow writes, all of them or only some.

## Configuration

Everything is set through environment variables. If a value is invalid, the server doesn't start, and every bad variable is reported at once. A `PAPERLESS_MCP_*` variable the server doesn't recognise produces a warning. The server connects to `PAPERLESS_URL` directly: `HTTP_PROXY`, `HTTPS_PROXY` and `NO_PROXY` are ignored. Details are in [PRD §5.5](docs/PRD.md), and the network rules in §6.

| Variable | Required | Default |
|---|---|---|
| `PAPERLESS_URL` | yes | |
| `PAPERLESS_TOKEN` | yes | |
| `PAPERLESS_MCP_POLICIES` | | `read-only\|op.onlyReads` (see [Call policies](#call-policies)) |
| `PAPERLESS_MCP_CACHE_DIR` | | user cache dir; each instance gets its own folder under it |
| `PAPERLESS_MCP_DOWNLOAD_DIR` | | a temporary directory, removed on shutdown. A directory you set is created if missing and never cleaned up |
| `PAPERLESS_MCP_UPLOAD_DIRS` | | none (uploads are disabled); separated by `:` on Unix and `;` on Windows. It must not overlap a `PAPERLESS_MCP_DOWNLOAD_DIR` you set |
| `PAPERLESS_MCP_HTTP_TIMEOUT` | | `30s` |
| `PAPERLESS_MCP_EXEC_TIMEOUT` | | `30s` |
| `PAPERLESS_MCP_EXEC_MAX_CALLS` | | `200` |
| `PAPERLESS_MCP_EXEC_RESULT_MAX_BYTES` | | `24KiB` (IEC units: `KiB`, `MiB`, `GiB`; at least `8KiB`) |
| `PAPERLESS_MCP_EXEC_LOG_MAX_BYTES` | | `8KiB` (at least `8KiB`) |


## Call policies

Every `api.*` call in `execute` must satisfy every call policy before it is sent. A policy is a [CEL](https://cel.dev) expression that returns a bool. `PAPERLESS_MCP_POLICIES` holds one per line, as `NAME|EXPRESSION`; blank lines and `#` comments are skipped. Names use lower-case letters, digits, `-` and `_`, and appear in the refusal. A bad expression stops the server at startup.

An expression sees:

| Variable | What it is |
|---|---|
| `op.operationId`, `op.method`, `op.path`, `op.tags` | The operation, as in `search` and `describe` |
| `op.isWrite` | The method is not GET or HEAD |
| `op.onlyReads` | A read, or one of the three POSTs that only read |
| `params` | The path and query parameters, after validation |
| `body` | The request body, or `null` |

When the variable is unset, the only policy is `read-only|op.onlyReads`. Setting it replaces that default, so keep a read-only rule in your own list if you still want one. `NONE` alone allows every call.

A refused call throws `RefusedError` with every refusing policy in `refusals`. A policy that fails to evaluate, such as one reading `body.method` on a body without it, refuses the call. `search` marks `[blocked]` operations that some policy always refuses, and `describe` names the policies that block or may refuse an operation.

Examples (in a shell, `$'…'` turns `\n` into a newline):

```sh
# Allow every write
PAPERLESS_MCP_POLICIES=NONE

# Reads, plus creating and editing tags
PAPERLESS_MCP_POLICIES='tags|op.onlyReads || op.operationId in ["tags_create", "tags_update", "tags_partial_update"]'

# Any write but a delete
PAPERLESS_MCP_POLICIES='no-delete|op.method != "DELETE"'

# Reads, plus bulk_edit that only adds or removes tags
PAPERLESS_MCP_POLICIES=$'reads|op.onlyReads || op.operationId == "bulk_edit"\ntagging|op.operationId != "bulk_edit" || body.method in ["add_tag", "remove_tag", "modify_tags"]'
```

The details are in [PRD §5.4](docs/PRD.md).

## Evaluation

`eval/` runs a task suite with real agents (Claude through `claude -p`, GPT through `codex exec`, and Hermes Agent with whatever model its profile runs) against MCP servers, each run on a fresh, seeded paperless-ngx, and scores each run by checking the library afterwards. It costs model tokens, so it isn't part of CI. Run it with `make eval`; see [eval/README.md](eval/README.md).

On tool-definition cost alone, paperless-ngx-mcp v0.9.3's 131 tools take about 46k tokens of context, and this server's three about 840.

## License

MIT. See [LICENSE](LICENSE).
