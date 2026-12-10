# paperless-ngx-mcp-code-mode

This is a "code mode" MCP server for Paperless-ngx, written in Go. It has three tools (`search`, `describe` and `execute`) in place of one tool per endpoint. The project is exploratory: **no decision is final**, and the PRD is expected to change.

## Source of truth

- `docs/PRD.md` holds the design, the decisions and the phased plan. Read it before starting any work.
- If a change alters behaviour, configuration or tool contracts, update `docs/PRD.md` and `README.md` in the same change.
- Work items are tracked in the GitHub project "paperless-ngx-mcp-code-mode" (owner `freeformz`). Each item has a **Phase** field matching the PRD phases, and items are worked in **Order**.
- **Schema mismatches go upstream.** When the paperless-ngx OpenAPI schema disagrees with how the API actually behaves, open an issue (and a PR if the fix is clear) on paperless-ngx/paperless-ngx, after checking against `dev` and searching for duplicates. Every workaround in this repo must link to that upstream issue or PR. paperless-ngx limits new issues to collaborators, so when filing isn't possible, draft the report in a tracking issue here and link that until an upstream one exists. See PRD section 5.7.

## Key design constraints

These are from the PRD. Don't drift from them without updating it.

- **Go**, built with `CGO_ENABLED=0`. MCP uses `github.com/mark3labs/mcp-go` over stdio.
- **Configuration:** all environment handling goes through `github.com/caarlos0/env` (v11), into `internal/config.Config`. Each command that needs the config sets `PreRunE: loadConfig`, which parses it once from the environment with `env.ParseAs` and stores it in the command's context; `RunE` reads it with `configFrom(cmd.Context())`. Nothing else may call `os.Getenv`.
  - Each field's type validates the value in its own `UnmarshalText`. Don't add a `Validate()` function.
  - Config field types must not be structs with exported fields, and must not be slices of structs: env recurses into those as nested config.
  - Test the types themselves. Don't test env, for example by setting variables and calling `env.ParseAs`.
- **API spec:** fetched live from `{PAPERLESS_URL}/api/schema/` at startup. If the fetch fails, the server exits non-zero. The processed artifacts (operation model and `.d.ts`) are cached on disk; the bleve index is built in memory at startup, keyed by `sha256(schema) + processorVersion`. Bump `spec.ProcessorVersion` whenever their format changes; `TestProcessorVersion` fails when a golden file changes without a bump.
- **Sandbox:** JS/TS runs on `goja`, behind the engine-neutral `sandbox.Runtime` interface, and TypeScript types are stripped with esbuild. Each call gets a fresh VM. There is no network, filesystem or env access, and the API token never enters the sandbox. There is no memory limit: users bound the server's memory with OS tools. `testdata/golden/sandbox-globals.txt` lists every global a script can reach; review any change to it.
- **Typed binding:** `api.<operationId>(params?, body?)`. `params` is a flat object of path and query parameters, named exactly as in the spec; `body` is the request body. The host validates every call against the spec before sending it, and unknown parameters are errors.
- **Call policies:** `PAPERLESS_MCP_POLICIES` holds CEL expressions (`internal/policy`) that every `api.*` call must satisfy, all of them run on every call, and an evaluation error refuses. The default, `read-only|op.onlyReads`, blocks every write except an explicit allow-list of read-only POSTs; `NONE` allows every call.
- **Uploads:** an upload's local path must be inside `PAPERLESS_MCP_UPLOAD_DIRS`.

## Build and test

Run `mise install` to get the pinned Go and staticcheck versions. `.mise.toml` is the only place tool versions are pinned; CI installs the same versions with `jdx/mise-action`. Builds use `CGO_ENABLED=0`, so a dependency that needs cgo breaks the build. Tests run with `-race`, which needs cgo, so `CGO_ENABLED` is not set for them.

```sh
make build          # CGO_ENABLED=0 build of ./cmd/paperless-ngx-mcp-code-mode
make install        # install to ~/.local/bin with the version stamped from git describe
make test           # go test -race ./...
make test-coverage  # coverage report (CI requires at least 70%)
make lint           # vet + staticcheck + test
make schema-fixture # regenerate testdata/schema.json from the pinned image (see testdata/README.md)
make eval EVAL_ARGS='-agents haiku -repeat 1'   # the eval suite with real agents: costs model tokens, so only when the user asks (see eval/README.md)
go test ./internal/spec -run 'TestModelGolden|TestDTSGolden' -update   # regenerate the goldens in testdata/golden; review the diff
go test ./internal/server -run TestDescribeGolden -update               # regenerate testdata/golden/describe.txt
go test ./internal/search -run TestSearchGolden -update                 # regenerate testdata/golden/search.txt
go test ./internal/sandbox -run TestRunGlobalsGolden -update          # regenerate testdata/golden/sandbox-globals.txt after reviewing the new globals
go test ./internal/spec -run TestName   # run a single test
```

The `smoke-test` skill (`.claude/skills/smoke-test`, started only by the user) builds the server and checks `search`, `describe` and `execute` against a live instance, under the default read-only policy.

## Layout

- `cmd/paperless-ngx-mcp-code-mode/` holds the cobra CLI. `mcp` parses the config, fetches the schema, then loads the operation model and TypeScript declarations from the cache or builds and caches them, and serves MCP on stdio until stdin closes or a signal arrives. `stdio_test.go` runs the real command against `paperlesstest.Start` by re-executing the test binary.
- `internal/` holds the packages below. Each one is created by the issue that needs it, so there are no empty placeholders:
  - `config`: the env config, built on caarlos0/env, with self-validating field types
  - `policy`: the call policies of `PAPERLESS_MCP_POLICIES`: parsing, CEL compilation, per-call `Check`, startup `Classify` by partial evaluation, and the `op.onlyReads` allow-list. It imports nothing internal, so `config` can use `policy.Set` (#32)
  - `paperless`: the HTTP client: token and pinned API version on every request, requests only to `PAPERLESS_URL`'s origin, no redirects followed, no proxy, no token in errors (#4)
  - `spec`: schema fetch, the normalized model (`Build`, on kin-openapi, with `fixes.go` for known schema mistakes), `.d.ts` generation the disk cache (#4–#7), and `internalDocstrings`, the Django docstrings dropped from descriptions (#9)
  - `server`: the MCP server, its instructions and its tools: `describe` (#8), `search` (#9) and `execute` (#13), which runs code in the sandbox that `main` builds with the binding and passes as `Options.Runtime`. Tool failures are tool results (`isError`), never protocol errors
  - `search`: the in-memory bleve index over operations and schema names, behind the `search` tool and `describe`'s suggestions (#9)
  - `sandbox`: the goja runtime (`Runtime`, the JS prelude in `prelude.js`, limits, `Truncate`, the `Script` and `Missing` hooks) (#10)
  - `files`: binary I/O on local disk: the download directory, its per-download folders and safe filenames, and the upload roots, which open files through `os.Root` (#14)
  - `binding`: the typed `api` object: one host function per operation, strict validation against the model, request building, the error classes, and `api.paginate` in `paginate.js` (#11)
  - `paperlesstest`: runs the pinned paperless-ngx image for tests (`Start`) and for the eval harness (`Run`, with `WithTika` for email and office documents), and uploads documents into it (#3)
- `eval/` is the eval harness (#16): `go run ./eval` runs the tasks in `eval/tasks/` with the agents and servers in `eval/config.yaml`, each against a fresh, seeded paperless-ngx, and scores runs with CEL checks over the API afterwards. Keep it server-agnostic: the old server is one config entry and will be removed, leaving the suite as this server's smoke and regression test. A new task needs `cases.json` (see `eval/README.md`).

## Conventions

- Unit and golden tests use `testdata/schema.json`, which is generated from the pinned paperless-ngx image (`paperlesstest.Image`). Golden files cover the normalized model, the generated `.d.ts`, `describe`'s output and the search ranking (`search.txt`; not hashed, since the index isn't cached).
- Don't mock paperless behaviour. Where a test depends on how paperless responds, start the real image with `paperlesstest.Start(t)` (testcontainers-go). Those tests need a Docker-compatible API (Docker, Colima, Podman, or Apple's container through socktainer with `DOCKER_HOST=unix://$HOME/.socktainer/container.sock`), and skip without one or under `-short`; CI runs them. See `testdata/README.md`.
- No code except `main` panics. Return errors instead, including for "can't happen" cases. In tests, call `t.Fatal` before using a value a failed check left nil.
- Keep the MCP tool descriptions and server instructions small; the token budgets are in the PRD (section 6). Context cost is the main reason this project exists.
- esbuild strips TypeScript in the sandbox, and a test uses it to check that the generated `.d.ts` parses.
- Releases: pushing a `v*` tag runs `.github/workflows/release.yml`, which runs goreleaser (`.goreleaser.yaml`; its hooks run the whole test suite), then `scripts/mcpb.sh` to pack the MCPB bundles from `manifest.json`. A change to the config's environment variables may need `manifest.json`'s `user_config` updated too.

## Agent skills

### Issue tracker

Issues live in GitHub Issues (`gh`), and are worked in Phase and Order from the GitHub project. See `docs/agents/issue-tracker.md`.

### Triage labels

The five default labels: `needs-triage`, `needs-info`, `ready-for-agent`, `ready-for-human`, `wontfix`. See `docs/agents/triage-labels.md`.

### Domain docs

Single-context: `GLOSSARY.md` and `docs/adr/` at the repo root, with `docs/PRD.md` as the source of truth. See `docs/agents/domain.md`.
