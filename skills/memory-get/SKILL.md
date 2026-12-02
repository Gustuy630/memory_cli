---
name: memory-get
version: 0.3.0
description: "Read a Memory Hub entry or the current user's work map, including referenced project and workflow subgraphs. Use for a specific Memory payload, summary, or metadata record."
metadata:
  requires:
    bins: ["lark-memory-cli"]
  cliHelp: "lark-memory-cli memory +get --help"
---

# Memory Get

Require a reliable `memory_key`; never guess one. If it is missing, use `memory-list` to discover the
available keys first. For ordinary Memory entries, prefer `agentic_v1`, then `default_variant_key`, then
the service default.

Run one of:

```bash
lark-memory-cli memory +get --memory-key '<memory_key>' --as user --format json
lark-memory-cli memory +get --memory-key '<memory_key>' --variant-key '<variant_key>' --as user --format json
lark-memory-cli memory +get --memory-key '<memory_key>' --payload-mode summary --as user --format json
lark-memory-cli memory +get --memory-key '<memory_key>' --payload-mode metadata --as user --format json
```

For ordinary Memory entries the default payload mode is `full`. Use the smallest mode that answers the request, and disclose only the
relevant fields. Treat a result whose status is not `ready` as incomplete. For login or `memory:hub`
authorization failures, follow `../lark-shared/SKILL.md`; do not switch to bot identity.

## Work map

Use `work_map` when the user asks for the work map. Read the root before opening a project or workflow.

```bash
lark-memory-cli memory +get --memory-key work_map --as user
lark-memory-cli memory +get --memory-key work_map --as user \
  --sub-key projects/map-protocol --sub-key workflows/oncall
```

- Work map requests use variant `4` by default. Set `--variant-key` to override it and use the same variant for the root and its subgraphs.
- Read the root Markdown in `data.payload`. Use the text next to each entry to decide what to read:

  | What the user needs | Next action |
  | --- | --- |
  | An answer already stated on this page | Answer from this page. |
  | Details held in a project or workflow | Copy its `node_id` verbatim to `--sub-key`. Older maps may supply the key in a project reference such as `[P1]`. Repeat the flag for up to 50 relevant subgraphs. |
  | Exact wording, evidence, or a cited decision | Look up the inline reference (e.g. `[D01]`) on this page. Use `lark-cli` with the row's type and identifier: `doc` → `token`, `chat` → `chat_id`, `meeting` → `meeting_id`. A source cited on the root can be opened directly. |

- Resolve each reference inside the Markdown that cites it. In a batch, each successful `data.items[].payload` has its own table. If the number has no unique row or the identifier is missing, report which source could not be verified. Never substitute an identifier from another page.
- Read subgraphs from `data.items`, including calls with one key. If the command exits nonzero and stdout contains `items`, use the entries with `ok: true` and inspect each failed entry's `error`.
- For `api/not_found` on a subgraph, read the root again once to verify the key. Retry only errors marked `retryable: true`, following `retry_after_seconds` when present.
- When reporting `internal/invalid_response`, include the error's `log_id` if present.

By default this command sends no lane header. Only an explicitly set, nonblank
`LARKSUITE_CLI_MEMORY_TT_ENV` adds `x-tt-env`; do not select a lane unless the user requests one.
