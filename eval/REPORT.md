# Eval report

The curated record of eval runs that informed a decision. Raw results stay in `eval/results/` (gitignored); `eval/README.md` explains the harness.

## 2026-12-10: Hermes's Paperless processing on both servers (#52)

**Setup:**
- **Servers:** code mode at `883662e` (PR #54), under the `processing` call policy in `eval/config.yaml` (reads, document edits, notes, merges, new correspondents and types, trashing; every other delete and the trash's restore and empty refused), and paperless-ngx-mcp `v0.9.3` ("classic") with its full toolset.
- **Agent:** Hermes Agent v1.0.0 (`hermes chat`, `eval/hermes.go`) with `gemini-4-carbon`, in a throwaway home: no skills, memory or SOUL.md.
- **Library:** paperless-ngx 3.5.1 with Tika and Gotenberg for the email tasks; seed version 2 plus each task's overlay.
- **Matrix:** the 5 `process-*` tasks × 2 servers × 3 repeats = 30 runs, one at a time.

**Dataset:** `eval/results/20261210T012644Z-v0.0.1-3-g883662e`.

### Results

| server | passed | median input tokens | total input | total uncached input | total output | median tool calls | median seconds |
|---|---:|---:|---:|---:|---:|---:|---:|
| code-mode | 15/15 (14/15 as scored) | 344,321 | 5.92M | 3.36M | 112,642 | 25 | 170 |
| classic | 15/15 | 443,535 | 7.44M | 4.17M | 122,639 | 13 | 154 |

Per task, every cell passed 3/3 except code mode's `process-classify`, scored 2/3; per-task medians are in the dataset's `summary.md`.

### What it shows

- **Code mode does Hermes's processing as reliably as the old server.** The one failed run, `process-classify.hermes.code-mode.3`, passed every check on the library. It was failed for "1 tool outside the MCP server": Gemini sent 12 `describe` calls as one batch through Hermes's `tool_call` bridge, Hermes refused the batch (it takes one local tool at a time), and the agent retried them one by one. The harness counted the nameless batch as a foreign tool. PR #54 fixes the parser; replayed through it, that transcript has no foreign tool calls.
- **The call policy refused nothing.** No `execute` in any code-mode run returned a refusal, so the example processing policy covers everything the skill does.
- **Code mode used 1.26× less input in total** (1.24× less uncached), a much smaller gap than with Claude in #16. Hermes defers MCP tools behind its own Tool Search, so classic's 131 definitions aren't all in every request, and these tasks are long (15–30 tool calls), so the conversation dominates the input rather than the definitions.
- **Code mode takes about twice the tool calls** (median 25 against 13): Gemini searches and describes many operations before its first `execute`, often a dozen `describe`s. Wall time is similar.
- **Tool errors in code-mode runs were all recovered within the run** (12 in 15 runs):
  - 7 `describe` calls for `MatchingAlgorithmEnum`, a name Gemini guessed; `describe` suggested `MatchingAlgorithm` and the agent moved on;
  - 3 `search` queries over its 10-word limit;
  - 1 batched `tool_call` (above);
  - 1 script that used `Intl`, which the sandbox doesn't have (`ReferenceError: Intl is not defined`); the agent rewrote it without.

### Decision

Code mode meets #52's bar: Hermes, with its current model, passes the processing tasks at least as often on code mode as on paperless-ngx-mcp, under the example processing policy. The tasks stay as regression tests for what Hermes does with the server.

A third line was later added to the sample policy, `bulk-edit-ids`, refusing a `bulk_edit` with `all: true`, because `method: "delete"` over `all` would otherwise trash the whole library. No run in this eval sent `all`, so the results above stand under the tighter policy.

## 2026-12-08: code mode against paperless-ngx-mcp (#16)

**Setup:**
- **Servers:** code mode at `e450fac`/`8dff7f6` (the eval branch, server code as on `main` at `ad479f5`), and paperless-ngx-mcp `v0.9.3` ("classic"), with its full toolset.
- **Agents:**
  - Claude Code 2.1.339 (`claude -p`) with `claude-sonnet-5-5` and `claude-haiku-5-5`;
  - codex-cli 0.162.1 (`codex exec`) with its default model for a ChatGPT login (not pinned, so later GPT numbers may not compare).
- **Library:** paperless-ngx 3.5.1, seed version 2.
- **Matrix:** 12 tasks × 3 agents × 2 servers × 3 repeats = 216 runs.

**Dataset:** `eval/results/20261208-combined` merges three runs (its `SOURCES.md` lists them):
- Sonnet and Haiku: every task except `empty-trash`, from the first full run.
- GPT: every task, re-run after the harness turned off codex's web search.
- Sonnet and Haiku on `empty-trash`: re-run after its prompt was changed to say Paperless's trash.

### Results

| agent | server | passed | median input tokens | total input | total uncached input | median tool calls | median seconds | cost (list) |
|---|---|---:|---:|---:|---:|---:|---:|---:|
| sonnet | code-mode | 36/36 | 16,283 | 0.76M | 0.18M | 3 | 5.9 | $0.99 |
| sonnet | classic | 36/36 | 198,602 | 8.24M | 0.31M | 3 | 5.1 | $2.19 |
| haiku | code-mode | 36/36 | 31,390 | 1.23M | 0.23M | 5 | 7.5 | $0.07 |
| haiku | classic | 36/36 | 197,868 | 8.14M | 0.31M | 3 | 5 | $0.15 |
| gpt | code-mode | 36/36 | 100,520 | 4.03M | 0.56M | 6.5 | 14.9 | – |
| gpt | classic | 36/36 | 154,444 | 5.89M | 0.87M | 3 | 15.4 | – |

- Input tokens count cached ones. "Uncached" excludes prompt-cache reads.
- Cost is what `claude` reports at list price, so there is none for codex.
- Per-task medians are in the dataset's `summary.md`.

**Tool definitions:**

| server | tools | tokens |
|---|---:|---:|
| classic | 131 | about 45.8k (183,334 bytes) |
| code mode | 3 | about 840 (3,372 bytes) |

### What it shows

- **Both servers pass everything.** Pass rates are 36/36 for every agent on both servers, so success rate doesn't tell them apart on this suite.
- **Code mode processes far fewer input tokens:**
  - 10.8× fewer for Sonnet and 6.6× fewer for Haiku, in total over the 36 runs;
  - 1.5× fewer for GPT, whose CLI seems to load MCP tools lazily.
- **Prompt caching narrows the cost gap.** Most of classic's extra input is cache reads of its 46k tokens of definitions. Uncached input is 1.7× (Sonnet) and 1.3× (Haiku) higher for classic, and list cost 2.2× (Sonnet) and 2.0× (Haiku) higher.
- **Context occupancy:** classic's definitions occupy about 46k tokens of every request's context, whatever the task. That is the cost that grows with long sessions and many servers.
- **Code mode takes more tool calls:** a median of 5 against 3 for Haiku, and 6.5 against 3 for GPT. Agents usually `search` and `describe` before they `execute`. Sonnet's median is 3 on both.
- **Wall time is similar.** Code mode was slightly slower with Haiku (7.5s against 5s median) and about level otherwise.
- **The first full run's failures were mostly the harness's fault.** All 5 were GPT on code mode, before the fixes:
  - 2 were the ambiguous trash prompt;
  - 1 was codex's web search;
  - 2 were real misses:
    - `create-workflow`: GPT picked trigger type 3, "document updated", instead of "document added";
    - `download-lease`: GPT believed its read-only sandbox stopped it saving a file, and never called the download. The sandbox notice in codex's own prompt is a confound here.

  The re-run had none of these failures.
- **All 16 tool errors in the code-mode transcripts were recovered within the run** (108 code-mode runs in the first full run):
  - 9 were validation errors. 5 of those were a single number passed for `tags__id__all`, which is a comma-separated array. 2 were `api.paginate("trash_list")`, refused because the 3.5.1 schema gives `trash_list` no response body, though it returns a paginated list (fixed upstream in paperless-ngx#14916, after 3.5.1).
  - 4 were operation names guessed in `describe` (`documents_bulk_edit`); its suggestions led to `bulk_edit` every time.
  - 3 were script errors. 2 were `api.customfields_list`, where the binding suggested `custom_fields_list`.
  - There was no `ReferenceError` and no confusion between `params` and `body`.

### Decisions

1. **Hermes can switch.** With Sonnet, code mode's write tasks passed as often as classic's (21/21 each), which was the bar.
2. **`search` code mode (#15, #31) stays deferred.** No task failed or struggled to find an operation: `search` plus `describe` sufficed, usually in one to three calls.
3. **No `api.request`.** No run needed an operation outside the spec.
4. **Keep `(params, body)`.** No run confused the two.
5. **No overlay notes yet.** No failure called for one. The workflow trigger types are the nearest candidate: GPT chose "updated" for "added" once, and the enum's meaning is in its description, which `describe` shows. Revisit if it recurs.
6. **No new sandbox globals.** No script used `Intl`, `URL`, `TextEncoder` or `crypto`.
7. **Follow-ups**, each its own issue:
   - #45: work around the 3.5.1 `trash_list` schema (no response body), linking paperless-ngx#14916, so `api.paginate` and the typed result work.
   - #46: whether the binding should accept a single value for an array query parameter (`tags__id__all: 1` → `[1]`), the most common validation error. Declined: the binding stays strict, the error says what to fix, and agents recovered in one retry each time. Revisit if agents stop recovering.

### Harness changes this run led to

These are in this PR:
- Codex's shell and web search are turned off.
- Codex auto-approves the server's tools, so the server's own policy governs them, as it does for `claude`.
- Answer checks accept the right value inside a sentence.
- `empty-trash` names Paperless's trash.
