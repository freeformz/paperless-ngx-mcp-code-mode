---
name: smoke-test
description: Build the server and smoke-test search, describe and execute against a live Paperless-ngx instance, in read-only mode
disable-model-invocation: true
---

# Smoke test against a live instance

This builds the server, drives it over stdio with the JSON-RPC requests in `requests.jsonl` (next to this file), and reports a pass/fail table. It always runs with the default call policy (`read-only|op.onlyReads`), so it can't change the library; it unsets `PAPERLESS_MCP_POLICIES` to make sure.

## Before you start

The instance comes from `PAPERLESS_URL` and `PAPERLESS_TOKEN` in the environment. Never ask for the token in the chat, never have it typed or exported there, never pass it as a command argument, and never print it. Check that both are set without showing them:

```sh
test -n "$PAPERLESS_URL" && test -n "$PAPERLESS_TOKEN" && echo set || echo missing
```

If either is missing, stop and ask the user to set both in the environment the agent is started from (their own shell or a secret manager, outside the chat), then restart the agent and start again.

The instance holds personal documents, and a chat can be saved, exported or shared. Keep instance data out of it: don't print or quote the responses or the log, and don't repeat document contents or metadata, names, ids, counts or the instance's URL. Write the responses and the log only outside the repository.

## Steps

1. **Build:** `make build`. This writes `./paperless-ngx-mcp-code-mode`.

2. **Run** the requests, writing the responses and the server's log to the session's scratchpad (shown as SCRATCH below). The `sleep` keeps stdin open until the slow calls (the 3s timeout) have answered:

   ```sh
   (cat .omp/skills/smoke-test/requests.jsonl; sleep 8) | env -u PAPERLESS_MCP_POLICIES PAPERLESS_MCP_EXEC_TIMEOUT=3s PAPERLESS_MCP_EXEC_RESULT_MAX_BYTES=8KiB ./paperless-ngx-mcp-code-mode mcp > SCRATCH/responses.jsonl 2> SCRATCH/server.log
   ```

3. **Check** each response, matched by `id` (they can arrive out of order), with `jq` filters that print only booleans, type names and sizes, never a whole response or a value read from the instance. For a tool call, `result.content[0].text` is the tool's output, and for `execute` it is JSON: `{result, logs?, calls, truncated?, hint?}` on success, or `{error, logs?, calls}` with `result.isError: true`.

   | id | what | passes when |
   |---|---|---|
   | 1 | initialize | `result.serverInfo.name` is `paperless-ngx-mcp-code-mode`; note the protocol version |
   | 2 | tools/list | exactly `describe`, `execute` and `search`; report each definition's size in bytes (`jq -c` of the tool) and the total with the instructions (`result.instructions` of id 1); `execute` has `readOnlyHint: true` and its description gives the 3s timeout |
   | 10 | search | not an error, and a line starts `bulk_edit POST` |
   | 11 | describe | not an error, and contains `documents_list(params?: {` |
   | 20 | execute: count | `result.documents` is a number (don't report it) |
   | 21 | execute: paginate | `result.tags` is a number, and `calls` is the number of pages (at least 1) |
   | 22 | execute: ValidationError | `result` is `["ValidationError", "params.tags__id__al", [...]]` and the suggestions include `tags__id__all` |
   | 23 | execute: read-only | `result` is `"RefusedError"` |
   | 24 | execute: allow-listed POST | `result` is a list of `selected_*` keys, or `"no documents to select"` (pass, but say so) |
   | 25 | execute: timeout | `isError`, and `error` is `the script ran out of time (limit 3s)` |
   | 26 | execute: truncation | `truncated` is true, `hint` is set, and the text is about 8KiB |
   | 27 | execute: uncaught error | `isError`, `error` starts `ApiError: documents_retrieve: 404` with a `script.ts` frame, and `logs` is `before the call` |

4. **Check the log:** `SCRATCH/server.log` has one `msg=execute` line per execute (8), with outcomes `ok`, `timeout` and `ApiError` among them. Check that it doesn't contain the token with `printenv PAPERLESS_TOKEN | grep -cFf - SCRATCH/server.log`, which prints a count (it must be 0). `grep` reads the token from stdin, so it never appears in a command's arguments, where other processes could see it.

5. **Report** a table of every id with pass or fail and a few words each, then the definition sizes. For a failure, say which condition didn't hold and give the error class and HTTP status if there are any; don't quote the response, the error message or the log, which can hold document data.

6. **Clean up:** delete `SCRATCH/responses.jsonl` and `SCRATCH/server.log`.
