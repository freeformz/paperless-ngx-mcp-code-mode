# PRD: paperless-ngx-mcp-code-mode

Status: draft (exploratory, nothing here is final). Phases 0 to 5 are built; phase 6, the public release, is in progress.
Date: 2026-11-26

## 1. Problem

[paperless-ngx-mcp](https://github.com/freeformz/paperless-ngx-mcp) maps the Paperless-ngx REST API to more than 100 MCP tools. It also has a server instructions string of about 15KB. Every tool definition and that string are loaded into the agent's context on every session, whatever the task. As the API keeps growing, adding tools makes this worse for every user.

## 2. Goal

Build a **code mode** MCP server, after Cloudflare's [Code Mode](https://blog.cloudflare.com/code-mode) and [cloudflare/mcp](https://github.com/cloudflare/mcp), that exposes the **whole** Paperless-ngx API through three tools:

| Tool | Purpose |
|---|---|
| `search` | Find API operations, with fuzzy full-text search over the API docs. (Running JS against the spec for structural questions is deferred; see code mode in 5.2.) |
| `describe` | Gives full detail on one operation: its typed signature, parameters, and request/response shapes. |
| `execute` | Runs JS/TS in a sandbox against a typed `api` object and returns the result. |

The agent's context then holds three small tool definitions instead of more than 100 large ones. Multi-step work, such as "find all untagged invoices from 2025 and tag them", runs as one script. Intermediate results stay out of the model's context unless the script returns, logs or throws them.

### Non-goals (v1)

- Feature parity with the existing server's hand-made extras: CUE workflow validation, PDF page rendering, response trimming heuristics. Bring these back only if evaluation shows they are needed.
- HTTP/remote transport.
- Supporting several Paperless instances in one process.
- Merging into the existing repo. This project is standalone.

## 3. Users and usage

The users are LLM agents: Claude, OpenAI and Google models, running in MCP clients such as Claude Code and Claude Desktop. A typical flow:

1. `search({query: "bulk add tag documents"})` returns `bulk_edit` and a few related operations.
2. `describe({operation: "bulk_edit"})` returns the TS signature and body shape.
3. `execute({code: "const page = await api.documents_list({title__icontains: 'invoice', is_tagged: false}); ..."})` returns the result.

## 4. Decisions so far

| Area | Decision | Notes |
|---|---|---|
| Server language | Go (1.27, matching paperless-ngx-mcp) | |
| MCP SDK / transport | `github.com/mark3labs/mcp-go`, stdio | Same as the existing server. |
| Execute language | JavaScript, with TypeScript accepted (types stripped) | Models write it best. |
| Sandbox | [goja](https://github.com/dop251/goja), behind an engine-neutral `sandbox.Runtime` interface | Pure Go, exposes nothing beyond ECMAScript by default, interruptible, and the Go GC manages its values. No memory limit: users bound the server's memory with their OS's tools. fastschema/qjs was dropped; see section 8. |
| TS support | esbuild Go API (`api.Transform` with the TS loader) | Strips types only; no type checking. |
| API spec source | Fetched **live** from the instance's `/api/schema/` at startup, with the processed form **cached on disk** keyed by schema hash | See section 5.1. |
| API binding | **Typed per-operation functions**: `api.<operationId>(params?, body?)` | Generated at runtime from the spec. See 5.4.1. |
| Search engine | [bleve](https://github.com/blevesearch/bleve) index, plus an optional JS mode over the spec | See section 5.2. |
| Write safety | Call policies: [CEL](https://cel.dev) expressions in `PAPERLESS_MCP_POLICIES` that every `api.*` call must satisfy. The default, `read-only\|op.onlyReads`, blocks every non-GET/HEAD operation except an explicit allow-list of POSTs that only read | See 5.4. A client that can write should be an explicit choice, and can be narrowed to the writes it needs. |
| Binary I/O | Files on disk | Downloads go to `PAPERLESS_MCP_DOWNLOAD_DIR` and return a path. Uploads take a local path, which must be under `PAPERLESS_MCP_UPLOAD_DIRS`. |
| Configuration | All env handling goes through [caarlos0/env](https://github.com/caarlos0/env) | See 5.5. |
| Execute output | Both: the script's `return` value is the main result, and `console.log` output is attached | |
| Limits | Defaults: 30s wall time, 200 API calls, 24KiB result and 8KiB logs per execute. Configurable via env vars | No memory limit (see Sandbox). |
| Spec fetch failure | Fail fast: the server exits non-zero at startup | |
| Relationship to existing repo | Standalone. Patterns may be copied (auth headers, redirect handling, MCPB manifest, Makefile and CI) | |

## 5. Functional requirements

### 5.1 Spec loading and caching

1. At startup, the server GETs `{PAPERLESS_URL}/api/schema/?format=json`. The request sends `Authorization: Token …` and the same pinned `Accept: application/json; version=N` header the API calls will use, so the schema matches the API version the binding talks to.
2. If the fetch fails (network error, non-2xx, invalid OpenAPI), log a clear error and **exit non-zero**. The fetch doubles as a startup check: paperless answers a bad token with 401 even though the schema endpoint allows anonymous access, and an API version it doesn't support with 406, and the error says so. A redirect is also an error, naming where `PAPERLESS_URL` redirects, since the token never follows one. The response must be JSON (`application/json` or a `+json` type) with `openapi` 3.x, a `paths` object and an `info.version` ending in `(10)`; anything else is an error. The full parse comes with the operation model (5.1.6).
3. Compute `key = sha256(schema bytes) + ":" + processorVersion`. `processorVersion` (`spec.ProcessorVersion`) is an integer constant in the code. Bump it whenever the normalized model or generated types change (the search index isn't cached, so its mapping doesn't count); `TestProcessorVersion` pins the golden files' hashes to it, so a changed golden without a bump fails.
4. Cache directory: `<base>/<sha256(PAPERLESS_URL)[:12]>/`, where `<base>` is `PAPERLESS_MCP_CACHE_DIR` or, by default, `os.UserCacheDir()/paperless-ngx-mcp-code-mode`. One base can serve several instances. Each key gets its own entry folder, `<schema sha256[:16]>-v<processorVersion>/`, holding:
   - `manifest.json`: the key, schema hash and `info.version`, creation time, processor version, and the sha256 of every other file. It is written last.
   - `operations.json`: the normalized operation model (see 5.1.6).
   - `api.d.ts`: the generated TypeScript declarations, for the sandbox. `describe` renders from the model with `spec.Renderer`, at the depth it is asked for.
5. If the entry's `manifest.json` matches the key and every file matches its hash, load the cached artifacts and do no processing. Otherwise, process the spec, write it to a temporary folder (`.tmp-*`), and rename that folder into place atomically, then remove the instance's older entries of the same processor version (and `.tmp-*` folders over an hour old). Each processor version keeps its latest entry, so different builds of the server against the same instance don't evict each other. Publishing and pruning hold a per-version lock file (`.lock-v<N>`, `flock` on Unix and `LockFileEx` on Windows), waiting up to 10s for another server. A corrupt or unreadable entry is treated as a miss and replaced: it is moved aside in one rename, so readers see a whole entry or none; a failed write is logged as a warning. Neither is fatal. Normalization warnings are logged when the model is rebuilt, not on a cache hit. Files are written with mode 0600 and folders 0700.
6. **Normalized operation model** (one record per operation), built by `spec.Build` with [kin-openapi](https://github.com/getkin/kin-openapi), which also validates the document. Golden file: `testdata/golden/operations.json`.
   - `operationId`, method, path, tags, summary and description.
   - Parameters: path and query parameters, each with name, location, required, description, style, explode and schema (type, enum and so on). A header or cookie parameter is an error, since the binding can't send one.
   - Request body: whether it is required, its content types (json, multipart and form all take the same schema in paperless; different schemas are an error), and the schema.
   - Responses: every status code and content type, with the schema kept for 2xx.
   - **Schemas refer to components by name.** The model has a `schemas` map of the normalized `components/schemas`, and every schema in an operation names a component (`ref`) instead of inlining it. Cycles therefore can't recurse; consumers such as `describe` and the `.d.ts` inline to a depth limit. A single-element `allOf` around a reference, which is how drf-spectacular adds `nullable` or `readOnly` to one, becomes the reference with those keywords beside it. Properties are ordered by name (kin-openapi doesn't keep the schema's order).
   - Flags:
     - `isWrite`: every method but GET, HEAD and OPTIONS. The read-only POST allow-list is separate (5.4).
     - `isBinaryResponse`: a 2xx response whose content type isn't JSON, or whose schema is `{type: string, format: binary}`. The second rule catches `documents_download_retrieve`, `documents_preview_retrieve` and `documents_thumb_retrieve`, which declare `application/json`, without an overlay. At runtime, any 2xx response whose `Content-Type` is not JSON is also treated as binary.
     - `isPaginated`: the 2xx schema is a component with DRF's `count`, `next`, `previous` and `results` (an array).
   - Same-name path and query parameters are collapsed into one (see 5.4.1), with a warning.
   - **Schema fixes:** before validating, `Build` corrects known mistakes in the paperless schema (`internal/spec/fixes.go`). Each fix links its upstream report, only applies while the mistake is present, and has a test checking which supported schemas need it (5.7).
7. If drf-spectacular generates operationIds that collide or are missing, derive stable names from the method and path (`get_api_documents_id_notes`), and log a warning. This happens before validation, which rejects shared operationIds.
8. **TypeScript declarations** (`spec.DTS`, golden file `testdata/golden/api.d.ts`), generated from the model at every startup:
   - each component is declared once by name, as an `interface` for an object with properties or a `type` alias for anything else;
   - an `Api` interface has one method per operation, `op(params, body): Promise<Result>`, which refers to the components by name. JSDoc comes from the summary, the description, and `METHOD path`. `params` is required whenever a parameter or the body is;
   - properties and parameters carry their description, then the constraints TS can't express (`@format`, `@minimum`/`@maximum`, `@minLength`/`@maxLength`, `@pattern`, `@default`, `@deprecated`). The 64-bit integer bounds SQLite puts on every integer are left out;
   - a binary request field (`format: binary`, such as `PostDocumentRequest.document`) is a `string`, noted as a local path inside `PAPERLESS_MCP_UPLOAD_DIRS`; a binary operation returns `DownloadedFile` (see 5.4);
   - `spec.Renderer` renders one operation's signature or one schema with references inlined to a depth limit, named beyond it; `describe` uses it. `testdata/golden/signatures.txt` shows a few operations at depths 0 to 2.
   - A test parses the output with esbuild's TS loader. Nothing type-checks it.

The schema endpoint sends no `ETag` or `Last-Modified` header (checked on 3.5.1), so conditional requests aren't possible; every startup downloads the full schema (about 770KB on 3.6.3) and hashes the body.

The schema doesn't depend on the requesting user: an admin, a user with no permissions and an anonymous request all get byte-identical schemas (see `testdata/README.md`). It does depend on two instance settings:

- **Database engine:** integer bounds come from Django's database backend. Under SQLite every integer field gets the 64-bit range and `format: int64`; under PostgreSQL the bounds are the columns' real limits (for example 32767 for a smallint). Nothing else differs.
- **Sub-path:** paperless sets drf-spectacular's `SCHEMA_PATH_PREFIX_INSERT` to `FORCE_SCRIPT_NAME`, so on an instance served under a sub-path every schema path already carries that prefix. Request URLs must therefore join schema paths onto the scheme and host of `PAPERLESS_URL`, not onto its full path, or the prefix appears twice.

### 5.2 `search` tool

Input: `{ query: string, limit?: number }`. Code mode, below, is deferred; if it is built, the input gains `code`, and exactly one of `query` or `code` is required.

- **Query mode** (`internal/search`): a bleve index, built in memory at startup from the model rather than cached. With 3.6.3 it holds 409 documents and builds in about 20ms. A failure to build it fails startup.
  - **Operations** are indexed by: operationId, path segments, tags, parameter names, method verbs (GET as "get list retrieve", DELETE as "delete remove destroy", and so on), description, and, for the body and each 2xx response, the top-level field names (a paginated list unwrapped to its item type), the names of the components they are, and the string enum values of those fields and of the parameters, following one reference (so `bulk_edit` is found by `MethodEnum`'s `add_tag`). **Schemas** are indexed by name only, for `describe`'s suggestions.
  - Identifiers are split into words at `_`, `/`, punctuation, case changes and acronym ends (`AISuggestions` is "ai suggestions"). Each name field is indexed twice: stemmed with bleve's `en` analyzer for match queries, and lowercased only, with stop words kept, for fuzzy and prefix queries. Names weigh 3, parameters and verbs 2, the description 1.
  - Each query word is a disjunction of a match query, a fuzzy query (1 edit for 4 or 5 letters, 2 for 6 or more, first letter fixed, so a typo in the first letter or a transposition may miss) and a prefix query (3 letters or more). Operations matching every word come first, then those matching some. An exact operationId ranks first. Ties are broken by id.
  - Input: `{query, limit?}`. `limit` is 1 to 50, default 10. A query with no words, over 10 words or over 200 characters is an error; no hits is a normal result that suggests other words.
  - Output is plain text, one operation per line, best first: `operationId METHOD path — description`, the description's first line cut to about 100 characters (no operation in 3.6.3 has a summary), then `[write]`, `[blocked]` (some call policy refuses every call of it) and `[deprecated]` where they apply. There is no score.
  - `testdata/golden/search.txt` holds the top 5 of a set of typical queries, and the test asserts each finds its expected operation in the top 3 ("add tag" → `bulk_edit` in the top 5).
- **Code mode (deferred, #6 and #5):** to be built only if the evaluation shows agents need structural queries over the spec that query mode and `describe` can't answer. #5 decides between JS and CEL for it. As planned, JS runs in a sandbox using the *search* binding profile:
  - It gets a frozen, read-only `spec` global with the normalized model: `spec.operations` keyed by operationId, and `spec.schemas`.
  - It gets `fuzzy(q, limit?)`, backed by the bleve index.
  - It has no `api` object and no files.
  - It has the same limits and result handling as `execute`.
- The tool description documents the shape of `spec`, and must stay short and stable. Budget: under about 400 tokens for the whole tool definition.

### 5.3 `describe` tool

Input: `{ operation: string, depth?: integer }`.
- `operation` is an operationId or a schema name, bare (`Document`) or as a reference (`#/components/schemas/Document`). An exact operationId wins; no operationId in 3.6.3 equals a schema name, and a test checks that. `DownloadedFile`, what binary operations return, can be described too.
- `depth` (0 to 3, default 1) is how many levels of named types are inlined. For an operation it counts from the types of its params, body and result, so depth 0 names them all. For a schema it counts from its own properties, so depth 0 shows the properties and names their types.
- Unknown or malformed arguments are errors (mcp-go's input-schema validation, with `additionalProperties: false`).

Output is plain text:
- The TS signature of `api.<operationId>`, with JSDoc taken from the summary and description, rendered by `spec.Renderer` at the requested depth; for a schema, its declaration.
- `Notes:`, with the lines that apply:
  - write, and each call policy that blocks it or may refuse it;
  - binary response, with what the call returns (`DownloadedFile`);
  - paginated, with a hint to use `api.paginate`;
  - multipart upload, with the file-path convention;
  - deprecated.
- `Types by name:`, the types left as names, each of which `describe` can show.

Every failure is a tool result with `isError`, which the model sees, rather than a protocol error. A name that is neither an operation nor a schema is an error. The error suggests up to 5 close names from the search index (`server.Options.Suggest`): a fuzzy match of the whole name (2 edits) and of its words, over operationIds and schema names, so `documents_lst` suggests `documents_list` and `Documnet` suggests `Document`. What `search` and `describe` say of the policies comes from evaluating them at startup with `params` and `body` unknown (see "Call policies" in 5.4), so they agree with the binding. `describe` says why an allow-listed POST only reads: "Write method, but <reason> op.onlyReads is true for it, so the default policy allows it."

There is no size cap: the output is the API's real surface. With 3.6.3, the largest outputs are `documents_list` at depth 0 (about 5.2KB, 114 query parameters, which depth doesn't change) and `SearchResult` at depths 1 to 3 (about 9.4KB, 15KB and 16.3KB). `TestDescribeEverything` logs them. `testdata/golden/describe.txt` shows a few operations and schemas at the default depth.

### 5.4 `execute` tool

Input: `{ code: string }`. The code is the body of an async function: top-level `await` and `return` are allowed. TS syntax is accepted.

**Globals in the execute profile:**

- `api.<operationId>(params?, body?)`: see 5.4.1 for the full call shape.
- `api.paginate(operationId, params?, {max?})` is an async iterator over the items of every page. It sets `page_size: 100` unless `params` gives one (a `null` or `undefined` one counts as none), starts at `params.page` or 1, increments `page` until `next` is null, and counts one call per page. Overlapping `next()` calls run one after another. `max` stops after that many items; there is no default, since the call limit already bounds it. Invalid arguments, such as a non-paginated operation, throw a `ValidationError` (with suggestions) on the first `next()`, and count as a call like any other rejected one. `params` is required where the operation's are. It is written in JavaScript (`internal/binding/paginate.js`), run as the sandbox's `Config.Script`, and declared generically in the `.d.ts`.
- `api.request(method, path, params?, body?)`: **not in v1.** It is kept as an option if the typed functions turn out to be insufficient.
- `console.log/info/debug/warn/error` output is captured.
- `sleep(ms)` is bounded by the wall-time limit. It is useful for polling `tasks`. A negative, NaN or infinite `ms` throws `RangeError`.
- Shims for what goja lacks: `setTimeout`/`clearTimeout`, `structuredClone` (with Map, Set, Date and cycles), and an en-US `Number.prototype.toLocaleString` (goja's throws for a locale argument). `Intl`, `URL`, `TextEncoder` and `crypto` wait for a need; the evaluation showed none.

**Binary** (`internal/files`):
- **Downloads** (`internal/files`). Operations with `isBinaryResponse` stream the response body to disk and return `{path, contentType, bytes, filename}` (`DownloadedFile`). So does any other operation whose 2xx response has a body with a `Content-Type` that isn't JSON; the server also logs a warning, since the schema said JSON (report it upstream, 5.7).
  - Each download gets a new folder with a random name, so the layout is `<dir>/<random>/<filename>`: names never collide and nothing is overwritten. Folders are created 0700 and files 0600.
  - `filename` comes from `Content-Disposition` (`filename*` first). It is cut to a base name, without control characters, path separators, characters Windows forbids or leading dots, and to 255 bytes, keeping the extension. Paperless 3.5.1 names downloads and previews `<created> <title>.<ext>`, thumbnails `<id, 7 digits>.webp` and `bulk_download` `documents.zip`. Without a usable name, it is the operationId and the path parameters plus an extension for the content type, such as `documents_thumb_retrieve-42.webp`.
  - `PAPERLESS_MCP_DOWNLOAD_DIR` is created (0700) at startup if it doesn't exist; startup fails if it can't be. The server never deletes anything from it, so cleaning it up is the user's job. Without it, downloads go to a temporary directory that is removed on shutdown.
  - There is no size cap. The body streams straight to disk, bounded only by `PAPERLESS_MCP_HTTP_TIMEOUT` and the execute wall time. A download that fails partway, including one cut off when the script ends, is removed with its folder, so a returned path always holds a whole file.
- **Uploads.** A binary body field (`format: binary`) takes a local path, for example `api.documents_post_document_create({}, {document: "/path/to/file.pdf", title: "…"})`. The host opens the file and streams it.
  - The body is sent as `multipart/form-data` when a binary field has a non-null value, or when the operation takes nothing else (`documents_post_document_create`, `documents_update_version`); otherwise as JSON, so `{app_logo: null}` still clears the logo. The request carries its exact `Content-Length`, not chunked encoding.
  - Each file part has the local file's base name, which paperless uses (it recovers broken PDFs only when the name ends in `.pdf`), and the type `application/octet-stream`: paperless sniffs the real type itself.
  - Other fields follow their schema: an array of scalars repeats its key (`tags=1&tags=2`, which DRF's `many=True` fields read); a scalar is sent as text, booleans as `true`/`false`; anything else, such as an object, an array of objects or a field of any type (`custom_fields`, a DRF `JSONField`), as one JSON string, which DRF parses; `null` is left out. A binary field must be a top-level body field.
  - **Containment.** The path must be absolute. With its symlinks resolved, it must name a regular file inside a root of `PAPERLESS_MCP_UPLOAD_DIRS`. A path that is inside a root by its text must stay in that root, so a symlink from one root into another is refused; a path outside every root by its text (through a symlinked directory, say) may resolve into any root. The resolved path is opened through that root's `os.Root`, so a symlink swapped in after the check still can't lead out, and opened non-blocking, so a FIFO can't hang the call. Directories, FIFOs, devices and sockets are refused.
  - Files inside the download directory are always refused, so a script can't upload what it downloaded. Startup also fails when `PAPERLESS_MCP_DOWNLOAD_DIR` is set and it and an upload root contain one another; the default temporary download directory may sit inside a root such as `$TMPDIR`, and is only refused file by file.
  - The policies run before any file is touched. A path that is refused is a `ValidationError` naming the field, with one of a fixed set of reasons, never the operating system's error text: uploads are disabled (the variable is unset), must be an absolute path, is not inside `PAPERLESS_MCP_UPLOAD_DIRS`, is inside the download directory, not found, is not a regular file, or can't be read.
  - There is no size cap.
- `NotSupportedError` (`operationId`, `reason`) remains for a binary field on an operation that doesn't take `multipart/form-data`, which paperless 3.6.3 has none of.

#### 5.4.1 Call shape

Every operation is called as `api.<operationId>(params?, body?)` and returns a Promise.

- **`params`** holds the path and query parameters, merged into one flat object and named exactly as in the spec. Parameter names are used as they are, so `tags__id__all` is written `tags__id__all`, not camelCased. No key in this object is reserved. This matters because paperless has real query parameters named `query`, `fields` and `ordering`, which an envelope such as `{query: {...}}` would clash with.
- **`body`** is the request body. It is only accepted by operations that have one; passing it to any other operation is an error.
- **Path versus query:** the host checks the spec to see whether each key is a path or a query parameter. It substitutes path parameters into the URL with `url.PathEscape`, on PAPERLESS_URL's origin (schema paths already carry any `FORCE_SCRIPT_NAME`), and serializes query parameters following the spec's `style` and `explode`: arrays with `explode: false` (the `__in`, `__all` and `__none` filters) are joined with commas, and arrays with `explode: true` (the task filters) repeat the key. `fields` is declared with repeated keys but read as one comma-joined value, so `internal/spec/fixes.go` makes it comma-joined (see 5.7). Booleans are sent as `true`/`false`, and dates as the strings the script passes. A `null` parameter is left out, like an undefined one.
- **Bodies** are sent as `application/json` to every operation that accepts it, except uploads, which are `multipart/form-data` (see **Binary** above).
- **Same name in path and query:** drf-spectacular sometimes emits a parameter with the same name in both. For example, `documents_notes_list` has `id` as both a path and a query parameter. When this happens, the path parameter wins and the query duplicate is dropped at normalization time, with a warning logged.
- **Validation before sending** (`internal/binding`): parameters and the body are checked recursively against the model for unknown keys, missing required fields, types, enums and `null` where it isn't allowed; `oneOf`/`anyOf` pass if any branch does. Types are strict, with no coercion: `"42"` is not an integer, and every item of an integer array is checked. That matters because paperless's `ObjectFilter` ignores a whole `tags__id__all` (and similar) filter with a non-integer in it, so a typo would otherwise match every document (see 5.7). Formats, patterns, lengths and ranges are left to paperless. A body passed to an operation without one is an error, as is a missing required body. No request is sent when validation fails.
- **Did you mean:** suggestions are up to 3 names within 2 edits, closest first (only for names of 3 letters or more), or, when none is, names sharing a prefix of 4 letters or more. Reading an operation `api` doesn't have throws a `TypeError` with suggestions (`api.documnets_list is not an operation; did you mean api.documents_list?`): `api` is a frozen `Proxy`, whose message comes from the sandbox's synchronous `Config.Missing` hook. `then` and `toJSON` are let through, so awaiting or serializing `api` works.
- **Return values:**
  - JSON responses are returned parsed, with the token redactions described under Isolation.
  - Paginated list operations return paperless's envelope `{count, next, previous, results}` with the same redactions.
  - Binary responses return `{path, contentType, bytes, filename}` (see **Binary** above).
  - `204 No Content` and an empty 200 return `null`.
  - Responses aren't checked against their schemas: one that disagrees with the spec isn't something the script can fix.
- **Errors** (scripts can `try/catch` any of these, and test them with `instanceof`):
  - A non-2xx response throws an `ApiError` with `status`, `operationId`, `method`, `path` and `body` (parsed if JSON, else text cut to 4KiB), and a message such as `documents_retrieve: 404 Not Found: {"detail":"…"}`. A failure to get a response at all (connection refused, timeout, DNS) is an `ApiError` with `status: 0`. Nothing is retried. The token is removed from every message and body.
  - A validation failure throws one `ValidationError` with `operationId` and `problems`, each `{path, message, suggestions?}`, such as `{path: "params.tags__id__all[1]", message: "must be an integer, got the string \"x\""}`.
  - A call that a call policy refuses throws one `RefusedError` with `operationId`, `refusals` (each `{policy, message}`) and, when the arguments are also invalid, `problems` as in `ValidationError`.
  - What binary I/O doesn't support throws a `NotSupportedError` with `operationId` and `reason`, after validation and the call policies, so a refused or invalid call reports that first.

The examples below use real operationIds from the paperless-ngx 3.5.1 and 3.6.3 schemas.

```js
// GET /api/documents/?title__icontains=invoice&tags__id__all=3,7&page_size=25
const page = await api.documents_list({ title__icontains: "invoice", tags__id__all: [3, 7], page_size: 25 });
// page => { count: 112, next: "...", previous: null, results: [ {id, title, ...}, ... ] }

// Path parameter plus query parameter: GET /api/documents/42/?fields=id,title,tags
const doc = await api.documents_retrieve({ id: 42, fields: ["id", "title", "tags"] });

// Path parameter plus body: PATCH /api/documents/42/
await api.documents_partial_update({ id: 42 }, { title: "ACME invoice 2025-03", tags: [3, 7, 9] });

// Body only: POST /api/tags/
const tag = await api.tags_create({}, { name: "needs-review", color: "#ff0000" });

// An action endpoint: POST /api/documents/bulk_edit/
await api.bulk_edit({}, { documents: [1, 2, 3], method: "add_tag", parameters: { tag: tag.id } });

// Every page, with a safety cap; yields the items in results
const untagged = [];
for await (const d of api.paginate("documents_list", { is_tagged: false }, { max: 500 })) {
  untagged.push({ id: d.id, title: d.title });
}

// Binary response: the file is written to PAPERLESS_MCP_DOWNLOAD_DIR
const file = await api.documents_download_retrieve({ id: 42, original: true });
// file => { path: "/tmp/.../ACME invoice.pdf", contentType: "application/pdf", bytes: 183422, filename: "ACME invoice.pdf" }

// Multipart upload: a binary field takes a local path, which must be inside PAPERLESS_MCP_UPLOAD_DIRS
const taskId = await api.documents_post_document_create({}, { document: "/Users/me/scans/receipt.pdf", title: "Receipt", tags: [3] });

// Errors
try {
  await api.documents_retrieve({ id: 999999 });
} catch (e) {
  if (e instanceof ApiError && e.status === 404) console.log("missing");
  else throw e;
}
await api.documents_list({ titel__icontains: "x" });
// throws ValidationError: documents_list: params.titel__icontains unknown parameter (did you mean title__icontains?)

return { untagged: untagged.length, downloaded: file.path, taskId };
```

`describe` renders each operation's signature in this same shape, for example:

```ts
/** Partially update a document. PATCH /api/documents/{id}/ */
api.documents_partial_update(params: { id: number }, body: PatchedDocumentRequest): Promise<Document>
```

**The tool** (`internal/server`):
- Its input is `{code: string}`. Its description gives the configured limits and the error classes a script can catch with `instanceof`.
- Annotations: `openWorldHint: true` and `idempotentHint: false`. When the call policies refuse every operation that isn't `op.onlyReads`, whatever its arguments (as the default does), it also has `readOnlyHint: true` and `destructiveHint: false`; otherwise `destructiveHint: true`.
- `server.Options.Runtime` is the sandbox with the binding installed. `main` builds it from `cfg.Exec` and gives the binding `cfg.Policies`. The MCP request's context is the run's parent, so cancelling the request stops the script.
- Each execute logs one info line (`msg=execute`) with its outcome, call count, `truncated` and duration. It never logs the code, the result or the logs, which can hold document contents.

**Isolation:**
- There is no `fetch`, no network, no filesystem and no environment access in the sandbox.
- The server never puts its token in the sandbox. The host adds it to requests, and replaces the following with `[REDACTED]` before a script sees a response, since paperless returns tokens from some operations:
  - the configured token, where a JSON string value or object key contains it, and in error bodies, error messages and download metadata;
  - `auth_token` from `profile_retrieve` and `profile_partial_update`;
  - `token` from `token_create`;
  - the whole result of `profile_generate_auth_token_create`.

  This is not a secret filter: responses can hold other sensitive data (document contents, personal data, other credentials), and a downloaded file's bytes are saved unchanged. A script that copies a redacted field back to Paperless will write the literal `[REDACTED]`. Redaction doesn't undo a write: an allowed `profile_generate_auth_token_create` still replaces the token, so the configured one stops working.
- A fresh goja VM is created for every call; no state persists between executions. At most 4 executes run at once; one waiting for a slot spends its own wall time waiting.
- A script reaches only the ECMAScript built-ins, goja's `GoError`, and what the prelude defines. `testdata/golden/sandbox-globals.txt` lists every reachable global with the members of each and of its prototype, and a test fails when the list changes. Host function paths and error classes can't reuse any of those names.
- `clearTimeout` cancels the pending timer, so a cleared timer doesn't keep a stuck script waiting.
- Source maps are only loaded by our own loader; goja's default follows `//# sourceMappingURL=` to the filesystem.

**Pipeline** (`internal/sandbox`):
- esbuild strips TypeScript (target ES2022, async generators compiled down since goja lacks them). The code is wrapped as the body of an async function expression *before* the transform, so top-level `await` and `return` work.
- A JavaScript prelude defines `console`, `sleep`, the shims, the error classes and the host functions, and keeps the host object in a closure the script can't reach.
- Host functions return promises. Each call runs on a goroutine and is settled on the VM's goroutine by a small event loop of our own (goja_nodejs's installs a filesystem `require`). At most 4 calls are in flight per execute, so `Promise.all` over many items can't flood paperless. Arguments and results cross as JSON strings, so no engine values reach Go.
- An error from a host call is rethrown with the stack of the call site, captured before the `await`.
- `Config.Script` is JavaScript run after the host functions are installed and before the user's code, for helpers written in JavaScript such as `api.paginate`. The namespaces (`api`) are then frozen, and, with `Config.Missing`, put behind a `Proxy` that throws a `TypeError` for a member they lack.

**Call policies:**
- `PAPERLESS_MCP_POLICIES` holds the call policies: one `NAME|EXPRESSION` per line, split at the first `|` and trimmed. Names are `[a-z0-9_-]+` and unique. Blank lines and lines starting with `#` are skipped. `NONE` alone means no policies, so every call is allowed; `NONE` with other lines is an error, and so is a list with no policies. The parse reports every bad line at once.
- Each expression is [CEL](https://cel.dev) (`cel.dev/cel-go`), compiled and type-checked at startup, and must be a bool. It sees:
  - `op`: the operation, `{operationId, method, path, tags, isWrite, onlyReads}`. `onlyReads` is true for reads and for the allow-listed POSTs below.
  - `params`: the call's path and query parameters, a `map(string, dyn)`, after validation, as the request carries them: a null parameter is left out, and the string items of an `explode=false` array (sent comma-joined, such as `fields`) are split at their commas. Numbers are ints or doubles.
  - `body`: the request body, `dyn`, `null` when the call has none.
- Unset, the list is the built-in `read-only|op.onlyReads`, so the server is read-only by default. Setting the variable replaces it.
- Every policy runs on every call, before anything is sent, and the call needs all of them to allow it. The refusals and any validation problems come back together in one `RefusedError`. An evaluation error (such as `body.method` on a body without `method`) or going over the cost limit refuses the call. When the arguments fail validation, a policy that needs `params` or `body` is skipped: only a policy that can decide from `op` refuses.
- A refusal says `refused by policy NAME: <expression, cut to about 300 characters>`. The built-in policy's says "X is a write, and the server is read-only by default. To allow writes, set PAPERLESS_MCP_POLICIES (see the README)."
- At startup every policy is evaluated for every operation with `params` and `body` unknown (CEL partial evaluation), giving each a verdict: allows, may refuse, or refuses. `search` marks `[blocked]` where some policy always refuses; `describe` notes "Blocked by policy NAME" or "May be refused by policy NAME, depending on params or body"; `execute`'s annotations come from the same verdicts; and `mcp` logs one line per policy with its counts, and a warning for `NONE`.
- `isWrite` stays method-based, so allowed operations keep `[write]`.
- `internal/policy` holds the parser, the evaluation and the allow-list. It imports nothing of this module's, so `config` can use `policy.Set` as a field type.
- The `op.onlyReads` allow-list is compiled into `internal/policy` by operationId, each with its reason, and can't be configured. Each entry was checked against the view code in paperless-ngx 3.5.1 and 3.6.3, and all three in an integration test that calls them under the default policy and sees nothing change:
  - `documents_selection_data_create`: counts tags, correspondents, document types, storage paths and custom fields across the selected documents.
  - `storage_paths_test`: renders a storage-path template against a document.
  - `bulk_download`: builds a ZIP of the selected documents (in a temporary file it deletes), which the server saves to the download directory.
- Considered and left out:
  - `documents_chat_create` changes no data, but costs money and calls an outside AI service.
  - `mail_account_test` makes paperless connect to a mail server that the script chooses.
  - `token_create` handles credentials.
- At startup, `mcp` logs a warning for each allow-listed operationId that the fetched schema lacks, and keeps serving.

**Limits:**
- Each limit is enforced by the host and configurable by env var:

| Limit | Env var | Default |
|---|---|---|
| Wall time | `PAPERLESS_MCP_EXEC_TIMEOUT` | `30s` |
| API calls | `PAPERLESS_MCP_EXEC_MAX_CALLS` | `200` |
| Result size | `PAPERLESS_MCP_EXEC_RESULT_MAX_BYTES` | `24KiB`, roughly 6k tokens; at least `8KiB` |
| Log size | `PAPERLESS_MCP_EXEC_LOG_MAX_BYTES` | `8KiB`; at least `8KiB` |

- Every `api.*` call counts against the call limit, including those rejected by validation or a call policy; `api.paginate` counts one per page.
- If a limit is breached, execution stops and the tool returns a structured error, along with any logs captured so far.
- The wall time is one deadline over the whole execute. It interrupts running JavaScript, cancels in-flight host calls and `sleep`, and the runtime waits for every goroutine before returning. The timeout and the call limit are recorded in Go and checked before the script's own outcome, so a script can't catch them, not even with `finally { return }`.
- A script waiting on a promise that nothing can settle (no host call or timer in flight) fails at once.
- Fixed limits, not configurable: a regular expression match times out after 1s with a catchable error (goja can't interrupt a match; this sets `regexp2.DefaultMatchTimeout`, process-wide), and the call stack is capped at 10,000 frames (`RangeError`).
- A Go panic in a host function ends the execute with an error.

**Result:**
- The result is `{result, logs, calls: n, truncated: bool, hint?}`.
- `execute` returns it as one text content block holding that JSON, with `result` inline rather than as a string. Empty `logs` and a false `truncated` are left out to save tokens. A failure (a script error or a broken limit) is an `isError` result holding `{error, logs?, calls}`. `error` is the error's name, message and stack, mapped to the user's lines, or the limit with its value. It leaves out the error's own fields (`status`, `body`, `problems`), since its message already carries them. A bad tool argument, such as a missing `code`, is a plain error result.
- `result` is the return value serialized as JSON by the prelude: `undefined`, `NaN` and `Infinity` become `null`, a `BigInt` a decimal string, a `Map` an object, a `Set` an array, a `Date` its ISO string, an `Error` its name, message and fields, and a cycle `"[Circular]"`.
- If the result is over the size cap, it is truncated in a way that keeps the JSON valid (`sandbox.Truncate`). It finds the largest level L at which keeping L items of every array (at least 1) and 16·L characters of every string, at every depth, fits. Cut arrays end with a `{"…": "N more items"}` marker and cut strings with `…`; objects keep every key. `hint` then says to filter or aggregate in code. If even one item per array and empty strings don't fit, the execute fails with that advice instead.
- Logs keep the first lines that fit, then `… N more lines`. `warn` and `error` lines get a `[warn]` or `[error]` prefix; arguments are formatted like Node (strings as they are, the rest as JSON).
- A script error returns its name, message and stack, mapped back to the user's own lines through esbuild's source map, with prelude frames dropped and at most 20 frames. A syntax error that esbuild finds gives the line, column and line text; esbuild parses the code before goja does, so goja's own parser has nothing left to reject in practice, and its message is passed on as is.

### 5.5 Configuration

All configuration comes from environment variables. [caarlos0/env](https://github.com/caarlos0/env) (v11) parses them into a single `Config` struct in `internal/config`, and nothing else reads the environment.

**No separate validation step.** Each field has its own small type that checks the value in `UnmarshalText`. env calls that method for set values and for `envDefault` values alike. As a result, an invalid configuration fails inside `env.ParseAs[config.Config]()`, which the `loadConfig` hook (the cobra `PreRunE` of each command that needs the config) calls once, storing the result in the command's context, and every bad field is reported together.

A variable that is set but empty counts as unset.

| Env var | Required | Type: rule | Default |
|---|---|---|---|
| `PAPERLESS_URL` | yes | `BaseURL`: absolute `http`/`https` URL with a host. No credentials, query or fragment. A trailing `/` is dropped. | |
| `PAPERLESS_TOKEN` | yes | `Token`: not blank. Redacted in every `fmt`, `slog` and JSON output; only `Reveal()` returns it. The variable is removed from the process environment after it is read. | |
| `PAPERLESS_MCP_POLICIES` | | `policy.Set`: one `NAME\|EXPRESSION` per line, or `NONE` alone. Every expression must compile and be a bool; see "Call policies" in 5.4 | `read-only\|op.onlyReads` |
| `PAPERLESS_MCP_CACHE_DIR` | | `AbsPath`: absolute; need not exist. Each instance gets a folder under it | user cache dir (see 5.1) |
| `PAPERLESS_MCP_DOWNLOAD_DIR` | | `AbsPath` | temporary directory |
| `PAPERLESS_MCP_UPLOAD_DIRS` | | `UploadDirs`: list split by the platform list separator (`:` on Unix, `;` on Windows). Every entry must be an absolute, existing directory, stored with symlinks resolved. If any entry is bad, startup fails. | none (uploads disabled) |
| `PAPERLESS_MCP_HTTP_TIMEOUT` | | `PositiveDuration` | `30s` (per API call) |
| `PAPERLESS_MCP_EXEC_TIMEOUT` | | `PositiveDuration` | `30s` |
| `PAPERLESS_MCP_EXEC_MAX_CALLS` | | `PositiveInt` | `200` |
| `PAPERLESS_MCP_EXEC_RESULT_MAX_BYTES` | | `OutputSize`: a `ByteSize` (bytes, or IEC units only: `KiB`, `MiB`, `GiB`) of at least `8KiB`; a smaller value fails startup | `24KiB` |
| `PAPERLESS_MCP_EXEC_LOG_MAX_BYTES` | | `OutputSize` | `8KiB` |

**Unknown keys.** At startup, any variable that starts with `PAPERLESS_MCP_` but is not in this table is logged as a warning, since it is probably a typo. `config.UnknownKeys` finds them.

**Rules that span fields** are enforced where they are used, not in the config package:
- the cache directory, which depends on the URL, is chosen by `spec.OpenCache` (5.1.4);
- the download directory is created by `files.OpenDownloads` at startup (5.4);
- the download directory is never an upload root: an explicit `PAPERLESS_MCP_DOWNLOAD_DIR` that overlaps a root fails startup, and every upload path is resolved and checked for containment, and against the download directory, when the upload happens, not only at startup (5.4).

### 5.6 Server instructions

The server instructions string should be short, under about 300 tokens. It covers:
- the workflow: search, then describe, then execute;
- the conventions: return the value you want, filter and aggregate in code, return excerpts of long text (results are capped), and use paginate;
- a few paperless gotchas that the spec doesn't express, such as `custom_field_query` syntax and the fact that bulk operations return task IDs.

The instructions are `server.Instructions`, about 1,100 bytes; `TestBudget` fails them over 1,200. For now they include the `custom_field_query` syntax, checked against `CustomFieldQueryParser` in the 3.5.1 image, though only `documents_list` takes it.

The ~15KB of instructions in the existing server is the anti-pattern to avoid. Gotchas that apply to a single operation belong in that operation's `describe` notes. They can come from a small curated overlay file embedded in the binary.

### 5.7 Upstream schema fixes

The live schema is the source of truth. Wherever the schema disagrees with how paperless-ngx actually behaves, we **report it upstream** to [paperless-ngx](https://github.com/paperless-ngx/paperless-ngx): an issue, and a PR where the fix is clear (usually `extend_schema` or serializer annotations in `src/documents/schema.py` or the views).

- Before filing, reproduce the mismatch against the current `dev` branch, and search for existing issues.
- Any workaround in the curated overlay, or any special case in the code, must have a comment linking the upstream issue or PR. Remove it once no supported release needs it.
- Each mismatch is tracked in this repo's project with the **Upstream** phase.
- paperless-ngx limits new issues to collaborators. When filing isn't possible, the report is drafted in a tracking issue here, written to their bug template, and the workaround links that issue until an upstream one exists.

Integration and golden tests use 3.6.3 (API 10). We still support 3.5.1 (also API 10). `TestSchemaFixes` checks the raw and normalized schemas for both releases, using `testdata/schema-3.5.1.json` for the older cases. Operation names and types follow the live schema, not the pinned fixture: for example, 3.6.3 calls the social account provider operation `profile_social_account_providers_list` rather than `profile_social_account_providers_retrieve` and restricts `retrieve_log.id` to an enum.

Known issues:
- `documents_download_retrieve`, `documents_preview_retrieve` and `documents_thumb_retrieve` declare an `application/json` 2xx response, although they return file bytes. Their schema is `{type: string, format: binary}`, so `isBinaryResponse` is still right without a workaround.
- The `documents_notes_*` operations declare `id` as both a path parameter and a query parameter.
- In 3.5.1 several views' docstrings describe their implementation, not the operation, and drf-spectacular publishes them as the description of every operation of the view: "Mixin to add document count to queryset…" (28 operations), "Pass a user object to serializer" (22), "Prefetch Django-Guardian permissions…" (13) and "Build a children map once…" (`tags_list`). `internalDocstrings` in `internal/spec/fixes.go` drops them at `Build`, so they neither show in `describe` nor skew search; 3.6.3 no longer publishes them. Upstream: [paperless-ngx#14973](https://github.com/paperless-ngx/paperless-ngx/issues/14973).
- `fields` on `documents_list` and `documents_retrieve` is declared as an array with the default `explode: true` (repeated keys), but the view reads one comma-joined value: `?fields=id&fields=title` returns only `title`. `internal/spec/fixes.go` sets `explode: false`; `TestSchemaFixes` checks that both versions still need it. Tracked in [#1](https://github.com/freeformz/paperless-ngx-mcp-code-mode/issues/1), to file upstream.
- Not a schema mismatch, but reported the same way: `tags__id__all`, `tags__id__in` and `tags__id__none` (paperless's `ObjectFilter`) ignore a value list with a non-integer in it and return every document, where the other id filters return 400. The binding's strict integer checks stop this before sending. Tracked in [#2](https://github.com/freeformz/paperless-ngx-mcp-code-mode/issues/2), to file upstream.
- In 3.5.1 `trash_list` and `trash_create` declare no response body, but `GET /api/trash/` returns a paginated list of documents and `POST` returns `{result, doc_ids}`, so `api.paginate("trash_list")` was refused and both returned `Promise<void>`. `internal/spec/fixes.go` gives them those responses. In 3.6.3 we use the declared `PaginatedDocumentList` and `TrashActionResult` instead: [paperless-ngx#14916](https://github.com/paperless-ngx/paperless-ngx/pull/14916).
- In 3.5.1 `MailRuleRequest.action_parameter` and `PatchedMailRuleRequest.action_parameter` have `minLength: 1` and `default: ""`, which makes the document invalid. The serializer lacks `allow_blank=True`, so the API rejects `""` although it returns `""` for a rule created without the field (reproduced on `dev`). `internal/spec/fixes.go` drops the `minLength`. The 3.6.3 schema already omits it. Upstream: [paperless-ngx#14961](https://github.com/paperless-ngx/paperless-ngx/issues/14961).

## 6. Non-functional requirements

- **Context cost:** the three tool definitions together with the instructions should total under about 2k tokens. Measure this against the existing server and record both numbers. With call policies, `describe`'s definition is 793 bytes, `search`'s 632 bytes, `execute`'s 893 bytes (with the default limits) and the instructions 967 bytes: 3,285 bytes, about 820 tokens. `TestBudget` logs them and caps each one. The eval harness measures every server's definitions on each run, from `tools/list` and the instructions: paperless-ngx-mcp v0.9.3 has 131 tools in 183,334 bytes (about 46k tokens), against code mode's 3,372 bytes (about 840).
- **Startup:** a warm cache starts in under about 1s, excluding the schema fetch. A cold cache starts in under about 5s.
- **Build:** pure Go with `CGO_ENABLED=0`. Cross-compiles for darwin, linux and windows on amd64 and arm64, like the existing goreleaser setup.
- **Security:** follows the isolation rules in 5.4. Redirects are never followed: a 3xx is an error that names where `PAPERLESS_URL` redirects. The client refuses any request outside `PAPERLESS_URL`'s origin, and ignores `HTTP_PROXY`, `HTTPS_PROXY` and `NO_PROXY`, so the token goes nowhere else. A caller's own `Accept` header gets the pinned `version` added to each media range that lacks one. The token is redacted from logs and errors, and tokens from responses as 5.4 describes.
- **Tests:** `go test -race`. Unit and golden tests use `testdata/schema.json`, generated from the pinned paperless-ngx release image. Golden tests cover the normalized model, the generated `.d.ts`, `describe`'s output, and the search ranking for a set of canonical queries. Anything that depends on how paperless actually behaves (requests, validation against real responses, binary I/O, auth) runs against that image, started with testcontainers-go by `internal/paperlesstest`, rather than a hand-written mock. These tests need a Docker-compatible runtime and skip without one or under `-short`; CI always runs them.

## 7. Phased plan

**Phase 0: Scaffold**
- Go module (`cmd/paperless-ngx-mcp-code-mode`, `internal/*`), Makefile (build, install, test, test-coverage, vet, staticcheck, lint) and CI. Copy these from the existing repo. Go and staticcheck versions are pinned in `.mise.toml`.
- `AGENTS.md`.
- The `Config` struct in `internal/config`, parsed with caarlos0/env, with field types that validate themselves.
- A `testdata/schema.json` fixture generated from the pinned release image (3.6.3, API version 10) with `make schema-fixture`, and `internal/paperlesstest`, which runs that image for integration tests.

**Phase 1: Spec, cache and `describe`**
- Fetch the schema at startup and fail fast if that fails.
- Normalized model, `$ref` resolution and the flags.
- Generate the `.d.ts`.
- Hash-keyed disk cache with atomic writes.
- The `describe` tool and the MCP stdio server skeleton.

Exit: `describe` works for every operation in the fixture, and a second startup is served from the cache.

**Phase 2: `search` (query mode)**
- The bleve mapping and index, built in memory at startup.
- Query composition: match, fuzzy and prefix, with boosts.
- Golden ranking tests, for example "add tag" ranks the bulk edit operation in the top 3, "trash" ranks trash, and a typo such as "corespondent" still matches.

**Phase 3: Sandbox and `execute` (JSON operations)**
- The goja runtime, with one fresh VM per call.
- esbuild TS stripping and the async-function wrapper.
- The typed `api` binding, host-side validation, `ApiError` and `paginate`.
- Read-only mode, all limits, result capture and truncation that keeps the JSON valid.

Exit: end-to-end scripts against the real image, plus a manual smoke test against a real instance.

**Phase 4: Binary I/O**
- Download operations save to the download directory.
- Multipart uploads read from allowed paths.
- Temporary directory cleanup on shutdown.

**Phase 5: Evaluation and packaging**
- Run a task suite against both servers, for example: find documents by date and tag, retag in bulk, set a custom field, create a workflow, download a PDF. Compare success rate, tokens per task and tool-call count. The harness is `eval/` (see `eval/README.md`): each run gets a fresh paperless-ngx with a fixed seed and an agent CLI (`claude -p`, `codex exec` or Hermes Agent's `hermes chat`) confined to one MCP server, and is scored only by CEL checks over the API state afterwards. The `process-*` tasks exercise a document-processing workflow under a restrictive call policy. Tasks, agents and servers are data, so the suite outlives the comparison: it is this server's end-to-end smoke and regression suite, compared against a baseline run. The paperless-ngx-mcp comparison is opt-in.
- Decide from the results whether to build `search` code mode, add `api.request`, or add curated overlays. The first full run (2026-12-08, `eval/REPORT.md`) settled these: 216 runs, every one passing on both servers; code mode, `api.request`, overlay notes and new globals all wait for evidence; `(params, body)` stays.
- goreleaser and an MCPB manifest. Pushing a `v*` tag runs `.github/workflows/release.yml`, which runs `scripts/package.sh`: goreleaser (with vet and the whole test suite, including the Docker tests, as its hooks) builds `CGO_ENABLED=0` binaries for darwin, linux and windows on amd64 and arm64 and their archives, `scripts/mcpb.sh` packs one unsigned MCPB bundle per platform from `manifest.json`, `checksums.txt` covers archives and bundles, and `scripts/verify-release.sh` checks them all. CI and release builds use the pinned `freeformz/bloody-mcpb` action only to provide `bmcpb` for packing and validation. The release workflow publishes exactly those files. The bundle exposes the URL, token, policies, download directory and a single upload directory. MCPB expands a multi-select only into `args`, not `env`, so more than one upload directory needs `PAPERLESS_MCP_UPLOAD_DIRS`. An optional setting left blank arrives as `""`, which the config treats as unset; an empty policy list means the default. goreleaser's version is pinned in `.mise.toml`.

**Phase 6: Public release**
- Public repository, with a read-only getting-started guide, a migration guide from paperless-ngx-mcp (`docs/migration.md`), `CONTRIBUTING.md`, `SECURITY.md` (private vulnerability reporting through GitHub), `CODE_OF_CONDUCT.md`, and issue and pull request templates.
- The first public release is 0.1.0. The project stays exploratory: before 1.0, tools, configuration and defaults may change in any release.
- A Docker image, `ghcr.io/freeformz/paperless-ngx-mcp-code-mode`, runs as a non-root user and serves MCP over stdio with the `mcp` argument. A stable tag `vX.Y.Z` publishes the image tag `X.Y.Z`, and `X.Y` and `latest` follow the highest final version; a release candidate `vX.Y.Z-rc.N` publishes only `X.Y.Z-rc.N`. The image is `linux/amd64` and `linux/arm64`, and keeps its schema cache in `/cache`.

**Later (deferred): `search` code mode**
- #5: choose JS or CEL for it.
- #6: the search binding profile, with the `spec` global and `fuzzy()`, and the `spec` shape documented in the tool description.

## 8. Risks and open questions

| Risk or question | Mitigation or next step |
|---|---|
| The sandbox engine | Settled on goja, after probing fastschema/qjs, modernc.org/quickjs and goja, and surveying Lua, Starlark, Risor v3 and others. fastschema/qjs v0.0.6 (no release since 2025-10) has no working interrupt ([fastschema/qjs#27](https://github.com/fastschema/qjs/issues/27)) and panics on cancellation, exposes the WASI filesystem and `std`/`os` with no way to turn them off ([#31](https://github.com/fastschema/qjs/issues/31), [#45](https://github.com/fastschema/qjs/issues/45)), leaks on `Close` ([PR #51](https://github.com/fastschema/qjs/pull/51)), breaks with wazero v1.12 ([PR #50](https://github.com/fastschema/qjs/pull/50)), and races when a promise is resolved from another goroutine. goja beat modernc.org/quickjs on GC-managed values (quickjs needs manual `Dup`/`Free`, and one missed `Free` leaks the VM's heap), async stack traces, native source maps and speed under `-race`. Its gaps are covered: the regex timeout, the stack cap, async generators compiled down by esbuild, and the `toLocaleString` shim. modernc.org/quickjs stays the fallback behind the same `sandbox.Runtime` interface. |
| The drf-spectacular schema is incomplete for the document filter query parameters | Measure against the fixture. Add a curated overlay to fill gaps. Host-side unknown-parameter rejection depends on the spec being accurate. |
| The schema may differ by user or permissions | Checked on 3.5.1: it doesn't (admin, no-permission user and anonymous are byte-identical). The cache is keyed by schema hash anyway. |
| Size of binary and dependencies (bleve, esbuild, goja) | Not a priority. Check for surprises only when the dependencies land. |
| Models may not know paperless semantics, even with the spec | Short per-operation notes from the overlay. The phase 5 evaluation (`eval/REPORT.md`) found no failure that needed one; the nearest candidate is the workflow trigger types. |
| How large typical `describe` output is for big serializers (Document, Workflow) | Depth-limited inlining, default depth 1, no cap (see 5.3). `testdata/golden/signatures.txt` shows depths 0 to 2: depth 1 inlines `Document` (about 2.5KB for `documents_partial_update`). The largest outputs are `documents_list` (5.2KB at any depth) and `SearchResult` (9.4KB at depth 1). The whole `api.d.ts` is about 145KB for 3.6.3, and is never sent whole. Revisit with usage data. |
| POST operations that only read | Settled: an explicit allow-list by operationId (5.4). |
| The spec misdeclares some response content types (for example downloads declared as JSON) | Their schemas say `format: binary`, which `isBinaryResponse` uses; also detect binary responses from the `Content-Type` at runtime. Report upstream (5.7). |
| Ergonomics of the positional `(params, body)` call shape for models | Kept: in the phase 5 evaluation no run confused `params` and `body` (`eval/REPORT.md`). The alternative was a single object with a reserved `body` key. |
