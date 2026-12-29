# Migrating from paperless-ngx-mcp

How to move from [paperless-ngx-mcp](https://github.com/freeformz/paperless-ngx-mcp) (the "old server") to paperless-ngx-mcp-code-mode (the "new server"), and back. The comparison is with old server v0.9.3.

The new server is exploratory and is not a drop-in replacement: it has no one-to-one tool mapping. Nothing in Paperless-ngx needs migrating, and both servers can stay installed while you try it.

## Before you switch

Check that you don't depend on something under [Features that differ](#features-that-differ).

## Switch

1. [Install](../README.md#install) the new server.
2. In your MCP client, save a copy of the old entry, then replace it (or disable it and add the new one). Running both at once gives the agent two ways to do everything.

   | | Old | New |
   |---|---|---|
   | Binary | `paperless-ngx-mcp mcp` | `paperless-ngx-mcp-code-mode mcp` |
   | Docker image | `ghcr.io/freeformz/paperless-ngx-mcp` | `ghcr.io/freeformz/paperless-ngx-mcp-code-mode` |
   | Claude Desktop | "Paperless-ngx MCP" extension | "Paperless-ngx (code mode)" extension |

3. Start read-only, and check a few of your usual questions.
4. Allow the writes you need with [call policies](../README.md#call-policies).
5. Update anything that names the old tools: prompts, skills, agent instructions and your client's tool permissions. The tools are now `search`, `describe` and `execute`.

**Approving `execute` approves every operation your call policies allow.** Your client can no longer ask separately for reads and writes, so the policies are where you draw that line.

## Configuration

| Old setting | New server |
|---|---|
| `PAPERLESS_URL`, `PAPERLESS_TOKEN` | Unchanged. |
| `PAPERLESS_MCP_DOWNLOAD_DIR` | Same name. Each download goes in a new, randomly named folder under it, and the server never deletes anything from it. It must not overlap an upload directory. |
| `PAPERLESS_MCP_AI_TIMEOUT` | Removed (the server warns about it). For slow calls, raise both `PAPERLESS_MCP_HTTP_TIMEOUT` and `PAPERLESS_MCP_EXEC_TIMEOUT` (default `30s` each). |
| `--download-concurrency` | Removed. Remove the flag from your configuration, or the server won't start. |
| | `PAPERLESS_MCP_POLICIES`: **writes are blocked by default.** The old server allowed them all; `NONE` does the same. |
| | `PAPERLESS_MCP_UPLOAD_DIRS`: **uploads are disabled until you set it.** The old server uploaded any local file it could read. |
| | `PAPERLESS_MCP_CACHE_DIR` and the `PAPERLESS_MCP_EXEC_*` limits: see [Configuration](../README.md#configuration). |

Also:

- `HTTP_PROXY`, `HTTPS_PROXY` and `NO_PROXY` are ignored, and redirects are not followed. `PAPERLESS_URL` must be the address that answers.
- The new Docker image runs as a non-root user. A download directory you mounted for the old image may need different ownership or `--user`; see [Docker](../README.md#docker).

## Features that differ

| Old server | New server |
|---|---|
| One tool per operation | A script calls `api.<operationId>(params, body)`, using the API's own names. |
| `document_page_image` renders a PDF page as an image | No rendering. Download the preview, thumbnail or file, and view it with your client's own tools, if it has any. |
| `document_download` with `content: true` returns content inline | Downloads are files only; the script gets a path. Your client needs access to it. |
| `dest_dir`, `cleanup_downloads` | None. The default temporary directory is removed on shutdown; you clean a directory you set. |
| `document_upload`'s `file_path` | `api.documents_post_document_create({}, {document: path, …})`, inside an upload directory. |
| `wait: true`, `task_wait` | Poll `api.tasks_list({task_id})` with `sleep`, within the `execute` time limit, or check again in a later call. |
| `document_chat`, `document_ai_suggestions` | `documents_chat_create` is a POST, so a policy must allow it; its streamed answer isn't JSON, so it is saved to a file. `documents_ai_suggestions_retrieve` is a read. Both may need longer timeouts. |
| Results are trimmed: content snippets, note counts, tracebacks | Responses are as Paperless sends them. Ask for `fields`, and filter in the script; results over the size cap are cut. |
| `null` and `""` mean "not given"; `clear` empties fields | Values are sent as written. A `null` body field is sent as `null` (which clears fields that allow it), and `[]` or `""` can replace a value with nothing. |
| Unknown bulk `filters` are refused | They are passed to Paperless, which ignores names it doesn't know. With `all: true`, that can select the whole library. Pass ids, or add the `ids-only` [policy](../README.md#call-policies). |
| Workflow parameters are validated against a CUE schema, and trigger types have names | Calls are checked against the API schema only: unknown fields are still refused, but type-specific required fields are not checked, and types are numbers. |
| Note tools map a version id to its root document | Use the root document's id yourself. |
| `saved_view_rule_types` | No equivalent; the rule codes are not in the API schema. |
| Metadata lists are cached | No response caching. |
| `profile_get` redacts the API token | The configured token and the token fields of the profile and token operations are redacted. Do not write `[REDACTED]` back into a field. Other sensitive data is not; see exactly what is covered under [Privacy and security](../README.md#privacy-and-security). |

## Roll back

1. Restore the old entry in your MCP client (or re-enable the old extension and disable the new one). Pin the version you used, for example the v0.9.3 release or image tag `0.9.3`.
2. Restore any prompts and tool permissions you changed.

There is no data to convert back: the new server keeps only its schema cache and your downloads on disk. **Rolling back doesn't undo changes** that scripts made in Paperless-ngx. Deleted documents may still be in Paperless's trash; other changes, and deleted tags or other metadata, can't be undone that way.
