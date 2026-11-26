# paperless-ngx-mcp-code-mode

This is a "code mode" MCP server for Paperless-ngx, written in Go. It has three tools (`search`, `describe` and `execute`) in place of one tool per endpoint. The project is exploratory: **no decision is final**, and the PRD is expected to change.

## Source of truth

- `docs/PRD.md` holds the design, the decisions and the phased plan. Read it before starting any work.
- If a change alters behaviour, configuration or tool contracts, update `docs/PRD.md` and `README.md` in the same change.
- Work items are tracked in the GitHub project "paperless-ngx-mcp-code-mode" (owner `freeformz`). Each item has a **Phase** field matching the PRD phases, and items are worked in **Order**.
- **Schema mismatches go upstream.** When the paperless-ngx OpenAPI schema disagrees with how the API actually behaves, open an issue (and a PR if the fix is clear) on paperless-ngx/paperless-ngx, after checking against `dev` and searching for duplicates. Every workaround in this repo must link to that upstream issue or PR. See PRD section 5.7.

## Key design constraints

These are from the PRD. Don't drift from them without updating it.

- **Go**, built with `CGO_ENABLED=0`. MCP uses `github.com/mark3labs/mcp-go` over stdio.
- **Configuration:** all environment handling goes through `github.com/caarlos0/env` (v11), into a single `Config` struct parsed in `main`. Nothing else may call `os.Getenv`.
- **API spec:** fetched live from `{PAPERLESS_URL}/api/schema/` at startup. If the fetch fails, the server exits non-zero. The processed artifacts (operation model, `.d.ts`, bleve index) are cached on disk, keyed by `sha256(schema) + processorVersion`. Bump `processorVersion` whenever their format changes.
- **Sandbox:** JS/TS runs on `fastschema/qjs` (QuickJS on wazero), and TypeScript types are stripped with esbuild. Each call gets a fresh runtime. There is no network, filesystem or env access, and the API token never enters the sandbox.
- **Typed binding:** `api.<operationId>(params?, body?)`. `params` is a flat object of path and query parameters, named exactly as in the spec; `body` is the request body. The host validates every call against the spec before sending it, and unknown parameters are errors.
- **Read-only mode:** `PAPERLESS_MCP_READ_ONLY` blocks write operations, except those on an explicit allow-list of read-only POSTs.
- **Uploads:** an upload's local path must be inside `PAPERLESS_MCP_UPLOAD_DIRS`.

## Build and test

These commands don't work until Phase 0 is done; the target layout mirrors `../paperless-ngx-mcp`.

```sh
make build        # build the binary
make test         # go test -race ./...
make lint         # vet + staticcheck + test
go test ./... -run TestName   # run a single test
```

## Conventions

- Tests run against a mock paperless server that serves a recorded schema fixture (`testdata/schema.json`). Golden files cover the normalized model, the generated `.d.ts` and the search ranking.
- Keep the MCP tool descriptions and server instructions small; the token budgets are in the PRD (section 6). Context cost is the main reason this project exists.
- Release tooling (goreleaser, MCPB) follows `../paperless-ngx-mcp`.
