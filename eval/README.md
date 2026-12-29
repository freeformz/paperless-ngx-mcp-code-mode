# Eval harness

`go run ./eval` (or `make eval`) runs a task suite against MCP servers with real agents, and scores each run by checking paperless-ngx's state afterwards. It is this server's end-to-end smoke and regression test, with `-baseline` comparing a run against an earlier one. It can also compare servers: the comparison with [paperless-ngx-mcp](https://github.com/freeformz/paperless-ngx-mcp) is [opt-in](#comparing-with-paperless-ngx-mcp).

Stop a run with Ctrl-C (SIGINT) or SIGTERM: the containers of runs in progress are then removed. A SIGKILL leaves them behind, and with Ryuk off (as on socktainer) nothing reaps them.

It costs model tokens, and it needs the agent CLIs logged in (`claude`, `codex`; for `hermes`, the provider's API key in the environment, see below) and a Docker-compatible API (see `testdata/README.md`). CI never runs it. CI runs only the tests in this directory, which load the config, the seed and every task, and check every task's checks against its `cases.json`.

## A run

The suite is a matrix of task × agent × server × repeat. Each cell:

1. starts a fresh paperless-ngx (`paperlesstest.Run`, the pinned image) and loads `seed/` into it through the API;
2. creates an upload directory (holding the task's `files/`), a download directory and an empty working directory for the agent;
3. starts the server once to measure its tool definitions (`tools/list` plus instructions);
4. runs the agent's CLI on the task's prompt, with that server as its only MCP server, called `paperless` whatever it is, and nothing else: no built-in tools, settings, CLAUDE.md, memory or saved session;
5. runs the task's queries against the API and its checks over the results.

A run passes when every check is true, the agent ended on its own (no timeout, turn cap or CLI error), and it used no tool outside the MCP server. What the agent says it did doesn't count, except where the answer is the deliverable (`answer`).

## Results

Each eval run writes `eval/results/<UTC time>-<git describe>/`, which is gitignored:

- `runs.jsonl`: one record per cell: pass, reasons, error, answer, metrics (input tokens with cached ones counted, cached input tokens, output tokens, cost where the CLI reports it, MCP tool calls, other tool calls, turns, seconds), the tool-definition cost and the seed version.
- `transcripts/<id>.jsonl`: the CLI's raw events, for working out why a run failed.
- `summary.md`: the tool-definition cost per server, the medians per (task, agent, server), the pass rate per (agent, server), and the failures. With `-baseline <dir>`, each row also shows the baseline's pass count and the change in input tokens.

`-summary <dir>` rewrites a directory's `summary.md`, with `-baseline` if given. `eval/REPORT.md` is the curated record of runs that informed a decision.

## Flags

| flag | default | |
|---|---|---|
| `-tasks`, `-tags`, `-agents`, `-servers` | all | comma-separated names; `-tags` keeps tasks with any of them |
| `-repeat` | 3 | runs per cell |
| `-parallel` | 2 | cells at once, each with its own paperless-ngx |
| `-baseline` | | an earlier results directory to compare with |
| `-list` | | print the cells, and exit |
| `-keep` | | keep each cell's working directories |
| `-v` | | show testcontainers' logs |
| `-config`, `-tasks-dir`, `-seed`, `-out` | `eval/...` | paths, relative to the repository root, where the harness runs |

## Adding a task

A task is a directory under `tasks/`:

- `task.yaml`:
  - `prompt`: what to achieve. Name no tools or server, so it reads the same to every server. It's a Go template; `{{.UploadDir}}` is where `files/` was copied.
  - `tags`: for `-tags`, such as `read`, `write`, `binary`, `bulk`, `aggregate`.
  - `writes`: `true` runs the server with its `write_env` (for code mode, `PAPERLESS_MCP_POLICIES=NONE`). Otherwise it runs with its defaults, which for code mode is read-only.
  - `timeout` (default 5m) and `max_turns` (default 30).
  - `queries`: API paths to GET after the run, each bound to a CEL variable by its key.
  - `preamble` (optional): a file, relative to the task's directory, whose text goes before the prompt, for rules several tasks share (such as `tasks/processing-rules.md`).
  - `services` (optional): `tika` runs Tika and Gotenberg beside paperless (`paperlesstest.WithTika`), so it can consume `.eml` files and archive them as PDFs. It adds two containers to each run's startup.
- `check.cel`: one or more CEL expressions, separated by blank lines, that must all be true. A leading `// comment` names a check in failure reasons. Besides the queries, checks can use `answer` (the agent's final message), `downloads` (each file in the download directory as `{name, size, sha256}`) and `files` (the seed's and the task's files by name, as `{size, sha256}`). cel-go's strings, lists and sets extensions are available.
- `cases.json`: inputs the checks must accept (`"pass": true`) and reject, at least one of each; `{{file.pdf}}` stands for a seed file's sha256. Include the untouched seed as a failing case for a write task.
- `files/` (optional): copied into the upload directory.
- `seed.yaml` (optional): an overlay loaded on top of the base seed for this task only, in the same format without `version`. It can add tags, correspondents, document types, custom fields and documents, and its documents can use the base seed's names. Its files are relative to the task's directory.

The seed is deterministic, so checks can name documents by title. If a task relies on a fact about the seed, add it to the header of `seed/seed.yaml`, and to `TestSeedApplies` if it's a count.

## Adding an agent or server

`config.yaml` lists both:

- **Agents** have a `name`, a `kind` (`claude`, `codex` or `hermes`), an optional `model`, and extra `args`. Another CLI needs an adapter in `agent.go`: its command line, and a parser for its JSON events into the common metrics.
- **Hermes** agents (`hermes.go`) take either a `profile`, whose `model:` section is read from `~/.hermes` when the eval starts (so the eval follows whatever model that profile runs), or a `model` with its `provider`. Each run gets a throwaway `HERMES_HOME` whose only MCP server is the one under test, run with `-t mcp-paperless --ignore-rules`, so none of the user's profiles, memory, skills or SOUL.md are read or changed. That home doesn't see `~/.hermes/auth.json`, so the provider's key must be exported, such as `GOOGLE_API_KEY` for `gemini`. Each one-shot chat starts a gateway for its home; the run ends with `hermes gateway stop`, removes the launchd entry Hermes leaves behind, and deletes the home (several hundred MB). Run Hermes cells with `-parallel 1` on socktainer, where parallel starts can fail to create the container network.
- **Servers** have a `name`, a `command` and `env`, plus `write_env` for tasks that write, and `tag_env` for tasks with a given tag (code mode runs the `processing` tasks under the call policy Hermes would use, not `NONE`). An optional `build` runs once per eval run; with `repo` and `ref`, the ref is exported with `git archive` and built there, so a pinned release is compared rather than whatever is checked out. Templates can use `{{.Root}}`, `{{.BinDir}}`, `{{.SrcDir}}`, `{{.UploadDir}}` and `{{.DownloadDir}}`. The harness sets `PAPERLESS_URL` and `PAPERLESS_TOKEN`, and no other `PAPERLESS_` variable reaches the server.

## Comparing with paperless-ngx-mcp

The default `config.yaml` runs only this server. The earlier comparison (`REPORT.md`) used [paperless-ngx-mcp](https://github.com/freeformz/paperless-ngx-mcp) v0.9.3. To run it again, clone that repository, copy `config.yaml` to a file of your own, add this entry under `servers`, and pass `-config`:

```yaml
  - name: classic
    repo: ../paperless-ngx-mcp # your clone; relative paths start at this repository's root
    ref: v0.9.3
    build: [go, build, -o, "{{.BinDir}}/paperless-ngx-mcp", .]
    command: ["{{.BinDir}}/paperless-ngx-mcp", mcp]
    env:
      PAPERLESS_MCP_DOWNLOAD_DIR: "{{.DownloadDir}}"
```

```sh
make eval EVAL_ARGS='-config my-eval.yaml'
```

That server has no read-only mode or upload roots, so every task runs with all of its tools. The harness points it only at the throwaway paperless-ngx it starts.

## Seed

`seed/seed.yaml` holds tags, correspondents, document types, custom fields and documents (inline text, or a file in `seed/`), with fixed dates and metadata. A document can also have `notes`, and a text document a `filename` (its original file name; by default its title, slugged). Bump its `version` whenever it changes: records carry it, so runs on different seeds aren't compared as if they were alike. A cell takes about a minute to start a container and load the seed before the agent runs.


## Document processing tasks

The `process-*` tasks (tag `processing`) exercise an automated document-processing workflow, one step each. Every one has the same prompt, `tasks/processing-rules.md` (the workflow's rules, for a made-up household), and its own queue in its `seed.yaml`:

| task | queue | checked |
|---|---|---|
| `process-classify` | a bank statement scan and a letter from an unknown sender | titles, the existing correspondent reused, one new correspondent, types, dates, no new types, queue empty |
| `process-noise` | an emailed receipt (`.eml`) and its inline logo as an image document | the logo in the trash without the queue tag, the receipt classified, nothing else trashed |
| `process-review` | a scan with no sender, an unclear form and an ambiguous date | Review with a note, no correspondent guessed |
| `process-finish-merge` | a merge result with two entries in Merge Notes | each entry its own note, Merge Notes cleared, the suffix removed |
| `process-merge` | an emailed invoice (`.eml`) and its PDF attachment, with a note | one merged document, still queued, with the note in Merge Notes; both originals in the trash; the earlier Contoso notice not merged |

Paperless lists trashed documents with no notes, so the note on a trashed logo can't be checked.
