# paperless-ngx-mcp-code-mode

> **Status: exploratory, pre-1.0.** Tools, configuration and defaults may change in any release. Start read-only, and keep backups of your library before you allow writes.

This is a "code mode" [MCP](https://modelcontextprotocol.io) server for [Paperless-ngx](https://github.com/paperless-ngx/paperless-ngx), written in Go. It is an independent project, not part of Paperless-ngx. The design is in [docs/PRD.md](docs/PRD.md).

[paperless-ngx-mcp](https://github.com/freeformz/paperless-ngx-mcp) exposes the API as more than 100 individual tools. This server takes a different approach, the one in Cloudflare's [Code Mode](https://blog.cloudflare.com/code-mode), and exposes the Paperless-ngx REST API, as your instance's schema describes it, through three tools:

| Tool | What it does |
|---|---|
| `search` | Fuzzy full-text search over the API operations (bleve). |
| `describe` | The full detail of one operation: its TypeScript signature, parameters, and request and response shapes. |
| `execute` | Runs JavaScript or TypeScript in a sandbox ([goja](https://github.com/dop251/goja)) against a typed `api` object, and returns the result. |

Agents load three small tool definitions instead of more than a hundred. Multi-step work runs as a single script, and intermediate results stay out of the model's context unless the script returns, logs or throws them.

```js
// An example execute script. It only reads, so the default policy allows it.
const page = await api.documents_list({ is_tagged: false, created__year: 2025, page_size: 1 });
return { untagged: page.count };
```

## Getting started, read-only

With no call policies configured, the server blocks every write.

1. **Get an API token.** In the Paperless-ngx web UI, open **My Profile** and copy the API auth token. Better: create a user just for your agent, with only the view permissions it needs, and use its token. Paperless then enforces the limit as well as this server.
2. **[Install](#install)** the server.
3. **Add it to your MCP client.** For example, Claude Code's `.mcp.json` (keep a file holding a token out of version control):

   ```json
   {
     "mcpServers": {
       "paperless": {
         "command": "/path/to/paperless-ngx-mcp-code-mode",
         "args": ["mcp"],
         "env": {
           "PAPERLESS_URL": "https://paperless.example.com",
           "PAPERLESS_TOKEN": "your-api-token"
         }
       }
     }
   }
   ```

4. **Ask something**, such as "How many documents did I add this year, by correspondent?" A script that tries to write fails with `RefusedError`.

What a script returns, logs or fails with goes to your agent, and so to your model provider. Read [Privacy and security](#privacy-and-security) before pointing it at sensitive documents.

## Compatibility

- **Paperless-ngx** with REST API version 10. Integration tests run against 3.6.3. We retain compatibility with 3.5.1 and test its schema fixes separately; other releases that serve version 10 are untested. 2.x is not supported. The server exits at startup if your instance doesn't serve version 10.
- **Binaries and bundles:** macOS, Linux and Windows, on amd64 (x86-64) and arm64. There are no 32-bit builds.
- **Docker image:** `linux/amd64` and `linux/arm64`.
- **MCP client:** any that runs a stdio server. There is no HTTP transport.

Operation names and parameter types come from your instance. For example, `profile_social_account_providers_retrieve` in 3.5.1 is `profile_social_account_providers_list` in 3.6.3. Check `search` and `describe` when updating scripts or call policies after an upgrade.

## Install

### Release binaries

Each [release](https://github.com/freeformz/paperless-ngx-mcp-code-mode/releases) has an archive per platform, named `paperless-ngx-mcp-code-mode_<version>_<os>_<arch>.tar.gz` (`.zip` for Windows):

| Your machine | `<os>_<arch>` |
|---|---|
| Mac with Apple silicon | `darwin_arm64` |
| Intel Mac | `darwin_amd64` |
| Linux | `linux_amd64` (`uname -m` says `x86_64`) or `linux_arm64` (`aarch64`) |
| Windows | `windows_amd64` or `windows_arm64` |

Download it with the release's `checksums.txt`, and check it before unpacking:

```sh
sha256sum --ignore-missing -c checksums.txt      # Linux
shasum -a 256 --ignore-missing -c checksums.txt  # macOS
```

On Windows, compare the output of `Get-FileHash <file> -Algorithm SHA256` with the file's line in `checksums.txt`.

A matching checksum shows that the download is intact. It doesn't prove who built it, and the binaries are not code-signed or notarized, so your operating system may warn about them or block them.

Unpack the archive and put `paperless-ngx-mcp-code-mode` where your MCP client can run it.

### Claude Desktop (MCPB bundle)

Each release includes unsigned `.mcpb` bundles. Choose the matching `<os>_<arch>` and verify its SHA-256 against `checksums.txt` before opening it in Claude Desktop. Follow your administrator’s installation policy. Claude Desktop may warn that Anthropic hasn't verified the developer.

1. Install the extension and enter the Paperless-ngx URL and API token. Leave the default read-only policy in place to start. The download directory and one upload directory are optional.
2. Save and confirm the settings. If **Desktop extension** shows **Disabled**, switch it on.
3. Check that **Paperless-ngx (code mode)** lists `search`, `describe` and `execute`.

Installation and connection were tested in Claude Desktop on Apple silicon. **Claude Desktop on Windows is unverified.** A Linux bundle does not imply Claude Desktop support on Linux. For other settings or more than one upload directory, use a manual MCP configuration with the [environment variables](#configuration).

### Docker

The image is `ghcr.io/freeformz/paperless-ngx-mcp-code-mode`. It runs as a non-root user (UID 65532) and serves MCP on stdio, so the client needs `-i` and no ports are published:

```json
{
  "mcpServers": {
    "paperless": {
      "command": "docker",
      "args": [
        "run", "-i", "--rm",
        "--read-only", "--tmpfs", "/tmp", "--cap-drop", "ALL", "--security-opt", "no-new-privileges",
        "-v", "paperless-mcp-cache:/cache",
        "-e", "PAPERLESS_URL", "-e", "PAPERLESS_TOKEN",
        "ghcr.io/freeformz/paperless-ngx-mcp-code-mode:0.1.1", "mcp"
      ],
      "env": {
        "PAPERLESS_URL": "https://paperless.example.com",
        "PAPERLESS_TOKEN": "your-api-token"
      }
    }
  }
}
```

`-e NAME` with no value passes the variable through, so the token isn't on the command line. The `/cache` volume keeps the processed API schema between runs.

**Tags.** A release is tagged with its exact version (`0.1.1`). The minor version (`0.1`) and `latest` follow the newest final release. A release candidate gets only its full tag (such as `0.2.0-rc.1`). Pin the exact version to control upgrades.

**Network.** Inside the container, `localhost` is the container. For Paperless on the same host, use `http://host.docker.internal:<port>` (on Linux, add `--add-host host.docker.internal:host-gateway`), or join the Paperless container's network and use its service name. If you restrict `PAPERLESS_ALLOWED_HOSTS`, include that name.

**Files.** The container sees only what you mount, and `execute` returns and accepts paths *inside* the container. Mount a directory at the same path as on the host if your agent has to open the files.

- **Downloads** go to a temporary directory in the container and vanish with it. To keep them, add `--mount type=bind,src=/abs/downloads,dst=/abs/downloads` and `-e PAPERLESS_MCP_DOWNLOAD_DIR=/abs/downloads`. Downloads are readable only by the user that wrote them, so also pass `--user <your-uid>:<your-gid>` on Linux. When overriding the UID, add `-e PAPERLESS_MCP_CACHE_DIR=/tmp/cache` or mount a writable cache for that UID; `/cache` belongs to UID 65532.
- **Uploads:** add `--mount type=bind,src=/abs/uploads,dst=/abs/uploads,readonly` and `-e PAPERLESS_MCP_UPLOAD_DIRS=/abs/uploads`. The files must be readable by the container's user.

Mount only the directories you need, never your home directory or the Docker socket.

### From source

With Go 1.27.5 or newer:

```sh
go install github.com/freeformz/paperless-ngx-mcp-code-mode/cmd/paperless-ngx-mcp-code-mode@latest
```

## Coming from paperless-ngx-mcp?

The tools, the write defaults and some settings differ, and some features have no equivalent. See the [migration guide](docs/migration.md), which includes how to roll back.

## How it works

`paperless-ngx-mcp-code-mode mcp` is the MCP server, over stdio. At startup it checks the configuration, fetches your instance's API schema (which also checks the token and the API version), validates it, and builds the operation model and TypeScript declarations, or loads them from a cache keyed by the schema's hash. Any problem exits non-zero with a message saying what to fix. It serves MCP until stdin closes or it gets a signal; logs go to stderr.

- `search({query: "add tag to documents"})` lists matching operations, one per line (`bulk_edit POST /api/documents/bulk_edit/ — Perform a bulk edit operation on a list of documents [write]`), and tolerates typos.
- `describe({operation: "documents_list", depth: 1})` returns an operation's TypeScript signature with notes, and `describe({operation: "Document"})` a schema; a misspelled name gets "did you mean" suggestions.
- `execute({code})` runs the script and returns `{result, calls}`, plus `logs` when it logged anything, and `truncated` and `hint` when the result had to be cut to fit. A failing script returns `{error, calls}` and any logs, with the stack mapped to the script's own lines.

The sandbox has no network, filesystem or environment access. Every API call goes through host functions that check it against the schema and the call policies, and add the token.

Operations that return a file, such as `documents_download_retrieve`, write it to the download directory and return `{path, contentType, bytes, filename}`; the script gets the path, not the bytes. Uploads work the other way: a file field takes a local path, such as `api.documents_post_document_create({}, {document: "/scans/receipt.pdf", tags: [3]})`. The file must be a regular file inside `PAPERLESS_MCP_UPLOAD_DIRS`, and stay inside its directory after symlinks; files in the download directory are refused.

## Configuration

Everything is set through environment variables. If a value is invalid, the server doesn't start, and every bad variable is reported at once. A `PAPERLESS_MCP_*` variable the server doesn't recognise produces a warning. The server connects to `PAPERLESS_URL` directly: `HTTP_PROXY`, `HTTPS_PROXY` and `NO_PROXY` are ignored, and redirects are not followed. Details are in [PRD §5.5](docs/PRD.md), and the network rules in §6.

| Variable | Required | Default |
|---|---|---|
| `PAPERLESS_URL` | yes | |
| `PAPERLESS_TOKEN` | yes | |
| `PAPERLESS_MCP_POLICIES` | | `read-only\|op.onlyReads` (see [Call policies](#call-policies)) |
| `PAPERLESS_MCP_CACHE_DIR` | | user cache dir (`/cache` in the Docker image); each instance gets its own folder under it |
| `PAPERLESS_MCP_DOWNLOAD_DIR` | | a temporary directory, removed on shutdown. A directory you set is created if missing and never cleaned up |
| `PAPERLESS_MCP_UPLOAD_DIRS` | | none (uploads are disabled); separated by `:` on Unix and `;` on Windows. It must not overlap a `PAPERLESS_MCP_DOWNLOAD_DIR` you set |
| `PAPERLESS_MCP_HTTP_TIMEOUT` | | `30s` (each API call) |
| `PAPERLESS_MCP_EXEC_TIMEOUT` | | `30s` (each `execute`) |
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
| `op.onlyReads` | A read, or one of three POSTs that only read: `documents_selection_data_create`, `storage_paths_test` and `bulk_download` |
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

# Any write but the DELETE method (bulk operations that delete use POST)
PAPERLESS_MCP_POLICIES='no-delete|op.method != "DELETE"'

# Reads, plus bulk_edit that only adds or removes tags, on documents listed by id
PAPERLESS_MCP_POLICIES=$'reads|op.onlyReads || op.operationId == "bulk_edit"\ntagging|op.operationId != "bulk_edit" || body.method in ["add_tag", "remove_tag", "modify_tags"]\nids-only|!(type(body) == map && "all" in body && body.all == true)'
```

**Bulk "all" selections.** Some bulk operations take `all: true` with `filters` instead of a list of ids. Paperless ignores filter names it doesn't recognise, so a misspelled filter can select far more than you meant. When you allow writes, consider the `ids-only` rule above.

The details are in [PRD §5.4](docs/PRD.md).

## Privacy and security

- **Your data reaches the model.** Whatever a script returns or logs, and any error it fails with, goes to your MCP client and its model provider. That can include document text and personal data: an API error quotes Paperless's response body, and a script can put anything it read into an error.
- **API tokens: what is redacted.** The server never puts its token in the sandbox. Before a script sees a response, it replaces these with `[REDACTED]`:
  - your configured token, where a JSON string value or object key contains it, and in error messages and download metadata such as the file name;
  - `auth_token` from `profile_retrieve` and `profile_partial_update`;
  - `token` from `token_create`;
  - the whole result of `profile_generate_auth_token_create`.
- **That is all it redacts. It is not a secret filter.** Responses can hold other sensitive data, such as document contents, personal data, share links, mail and workflow settings, and other passwords, keys and tokens. Downloaded files are saved byte for byte, whatever they contain.
- **Redaction doesn't undo a write.** Writing back a redacted field stores the literal `[REDACTED]`. If a policy allows `profile_generate_auth_token_create`, calling it still replaces the token: the configured one stops working, and the script can't see the new one. Don't allow it.
- **Limit access at the source.** The token carries its user's permissions. A dedicated user with only the permissions you need is a stronger limit than a call policy.
- **Documents are untrusted input.** Text in a document can try to instruct your agent. Keep writes blocked unless you need them, and allow only the operations you need.
- **Use HTTPS** for any instance that isn't on the same machine or a network you trust.
- **No memory limit:** a script can use a lot of memory. Bound the server with your operating system's or container runtime's tools if that matters.

Report vulnerabilities privately, as [SECURITY.md](SECURITY.md) describes.

## Evaluation

`eval/` runs a task suite with real agents against an MCP server, each run on a fresh, seeded paperless-ngx, and scores each run by checking the library afterwards. It costs model tokens, so it isn't part of CI. Run it with `make eval`; see [eval/README.md](eval/README.md), and [eval/REPORT.md](eval/REPORT.md) for past results.

In those runs, paperless-ngx-mcp v0.9.3's 131 tool definitions took about 46k tokens of context, and this server's three about 840.

## Contributing

See [CONTRIBUTING.md](CONTRIBUTING.md) and the [code of conduct](CODE_OF_CONDUCT.md).

## License

MIT. See [LICENSE](LICENSE). The licenses of the code linked into the binaries are in [THIRD_PARTY_NOTICES.txt](THIRD_PARTY_NOTICES.txt). Some test data comes from paperless-ngx and is under the GPL-3.0, not the MIT License; see [testdata/NOTICE.md](testdata/NOTICE.md).
