---
name: openlore
description: Protocol for using OpenLore via MCP (episodic memory, derived memories, feedback and curated KB).
---

# OpenLore

OpenLore is a local-first engine (SQLite + FTS5; new banks default to hybrid
retrieval with embeddings) for episodic memory, derived memories with
provenance, and a curated knowledge base. Every operation is isolated per
bank.

## Connection (MCP stdio)

Configure the MCP client to launch the local binary:

```json
{
  "command": "openlore",
  "args": ["mcp"],
  "env": {
    "OPENLORE_DB": "./openlore.db",
    "OPENLORE_BANK": "default"
  }
}
```

- `openlore mcp` speaks JSON-RPC 2.0 over stdio (one JSON object per line).
- `OPENLORE_DB` selects the SQLite file (default `./openlore.db`); the server applies migrations on startup.
- `OPENLORE_BANK` selects the bank by name or id (default `"default"`); it is created if missing.
- The bank is resolved by the server from the environment, never from tool arguments. Do not send `bank_id`: another bank's data is neither visible nor overwritable.
- New banks default to hybrid retrieval (FTS5 + `ibm-granite/granite-embedding-97m-multilingual-r2`, fp32 `onnx/model.onnx`, dim 384). Existing/legacy banks keep their stored config; a bank with
  nil/absent embedding stays lexical-only until `openlore bank set-embedding`
  is run once. `openlore bank set-embedding --clear` is the explicit opt-out:
  lexical-only (no model). A lexical-only bank never loads the model.
- Existing e5 banks (`intfloat/multilingual-e5-small`, dim 384) keep loading
  and querying with e5: the bank guard matches model id and dim and the
  embedder is resolved from the bank's stored config, so their stored vectors
  stay consistent (no e5-to-granite mismatch or retrieval degradation by
  itself). To switch an existing bank to the new granite fp32 default, run
  `openlore bank set-embedding --db <path> --bank <name>` without `--model`
  (uses the new default and re-embeds); opt out to lexical-only with
  `--clear`; there is no automatic migration or database rewrite.

## Hybrid retrieval and `bank set-embedding` (operator CLI)

Embeddings are configured per bank from the CLI, not from MCP tools:

```sh
openlore bank set-embedding [--db <path>] [--bank <name|id>] [--model <id>]
openlore bank set-embedding [--db <path>] [--bank <name|id>] --clear
openlore model pull [--model <id>]
openlore --version
```

- New banks created by `mcp`, `kb import` or `bank set-embedding` default to
  hybrid retrieval. `bank set-embedding` is for existing/legacy banks or to
  re-enable after `--clear`; `--clear` is the explicit lexical-only (no model)
  opt-out.
- `--db` / `--bank` override `OPENLORE_DB` / `OPENLORE_BANK` (defaults:
  `./openlore.db` and bank `"default"`). The command applies migrations and
  resolves the bank like `mcp` (existing id/name, else creates it).
- Supported models come from the descriptor registry; the default is
  `ibm-granite/granite-embedding-97m-multilingual-r2` fp32
  (`onnx/model.onnx` first candidate, dim 384, CLS pooling, no prefixes).
  `intfloat/multilingual-e5-small` remains selectable via `--model`
  (dim 384, fp32 `onnx/model.onnx`, mean pooling, query/passage prefixes),
  and `OPENLORE_MODEL_FILE` forces a registered ONNX
  candidate such as e5 qint8 `onnx/model_qint8_avx512_vnni.onnx` or granite
  qint8 `onnx/model_quint8_avx2.onnx`. A bank declaring an unregistered model
  or a mismatched dim fails at startup with a clear error.
- Enabling loads the embedder first, activates the config, then reindexes
  active and superseded memories and KB chunks (retracted/expired memories
  excluded; all-or-nothing: if reindexing fails, the previous embedding config
  is restored and the command exits non-zero). On
  success it prints
  `openlore: bank "X": embeddings enabled (ibm-granite/granite-embedding-97m-multilingual-r2, 384); indexed N memories, M chunks`.
- `--clear` sets the embedding config to nil and prints
  `openlore: bank "X": embeddings disabled; search is lexical-only (no model)`.
  Existing embedding rows are ignored until re-enabled; re-enabling reindexes
  the bank.
- `openlore model pull` forces download+load of the model into the configured
  cache (`OPENLORE_MODEL_CACHE` or `~/.cache/openlore/models`; never the
  repository), touches no database, and prints
  `openlore: model ibm-granite/granite-embedding-97m-multilingual-r2 ready in <dir>` (non-zero
  with a clear error on failure). It prefetches the ~390 MB fp32 model/tokenizer
  files used by pure-Go in-process inference so the first MCP connection does
  not wait for the download. Under hugot v0.9.1 granite fp32 falls back from
  dynamic axes to concrete shapes with a warning; `6c1796e` keeps `openlore
  mcp` stdout exclusive to JSON-RPC so the warning does not corrupt it.
- If a bank has active embeddings and the model cannot be loaded/downloaded at
  startup, the error mentions the opt-out `openlore bank set-embedding --clear`.
- `openlore --version` prints one line: `openlore <version>` (`dev` by
  default; release builds inject the version).
- Build/install: `scripts/build-release.sh <version>` and `scripts/install.sh`
  (`--from-dist dist` for local/offline, or the release mode that downloads
  from GitHub Releases; the `curl | sh` path assumes a public repo).
  Behavior is deterministic. By default, and with
  `--local-embedding` (recommended), the installer runs the installed
  `openlore model pull` and prints before the pull that local embeddings are
  the recommended install: the model (~390 MB, one-time download to the cache)
  enables hybrid semantic + lexical retrieval, and `--no-local-embedding`
  skips it. `--no-local-embedding` (not recommended) installs the binary only
  and prints a clear notice that skipping the recommended local embeddings
  means the model will download on first use (unless a bank is opted out with
  `openlore bank set-embedding --clear`) and that `openlore model pull` can be
  run anytime. If the prefetch pull fails (e.g. offline), the binary stays
  installed, the installer prints a clear error with the retry hint
  `openlore model pull` and mentions `--no-local-embedding` skips the download,
  and exits non-zero. Quickstart: install (recommended local embeddings
  prefetched by default; `--no-local-embedding` skips it) -> `migrate` ->
  `kb import` (hybrid by default) -> `mcp`. See `docs/install.md` and
  `docs/cli.md`.

## V1 tools (8)

V1 does not include an LLM extractor, reranker, ANN index, HTTP server, or tools outside this list. Do not promise capabilities outside V1.

- `memory_get_context` (`query`, `tokens?`, `as_of?`): before answering anything that depends on history or preferences; returns `{context, used_ids, lineage?}` with lines `- <content> (fuente: <id>)`. Uses the bank's `retrieval.context_tokens` (default 800); if you send `tokens`, it overrides the default and has no upper cap (it only needs to be >0). Filters validity/status by default; `as_of` RFC3339 queries historical validity. `lineage` (when there are memories) brings `sources` and `supersedes_chain` per included memory.
- `memory_search` (`query`, `tags?`, `limit?`, `as_of?`): point lookup of memories and events by relevant keywords; pass 2-3 distinctive keywords in the language of the memories (translate the question if needed), not the full question; results can be partial and it is worth searching again with other keywords if something is missing. Returns `{items}` with `id`, `kind` (`"memory"` or `"event"`, record type, NOT the memory kind), `memory_kind` (memory kind or `null` for events), `content`, `sources` (provenance `memory_sources` in memories; always `[]` in events) and `score` (higher-is-better: lexical `-bm25` or fused RRF score if the bank has embeddings). By default only `active` memories valid now; `as_of` RFC3339 queries historical validity (superseded ones replaced by then excluded; retracted/expired always excluded).
- `memory_read` (`id`): returns a flat discriminated envelope `{record_type: "memory"|"event", ...full object..., tags, sources, supersedes_chain}`. If `record_type` is `memory`, it includes the full memory fields, `tags`, `sources` with source event detail and `supersedes_chain` (ancestors with their sources); if it is `event`, it includes the full event fields and `tags`. Does not filter validity/status: useful to audit historical memories. Use it to drill into a `memory_search` result.
- `memory_remember` (`content`, `kind?`, `tags?`): stores the fact. Raw content (messages, results) goes without `kind` (event only). A relevant fact/decision/preference goes with `kind` (for example `fact`, `decision`, `preference`, `episode`) to also create the derived memory with provenance.
- `memory_record_feedback` (`target_type`, `target_id`, `rating`, `comment?`): records confirmations or corrections on a memory/event (`target_type` = `memory` or `event`).
- `kb_search` (`query`, `tags?`, `limit?`): queries the curated knowledge base; returns `{items}` of chunks with `document_id`, `source`, `title` (nullable), `heading_path` (nullable), `text`, `score`.
- `kb_add` (`source`, `title?`, `content`, `tags?`): loads or replaces a KB document (markdown by headings, text by paragraphs).
- `kb_remove` (`source` or `id`): removes a KB document; returns `{removed}`.

## Usage protocol

1. Before answering anything that depends on history or preferences: `memory_get_context`.
2. To look up a point fact: `memory_search` with 2-3 distinctive keywords in the language of the memories (not the full question; results can be partial, retry with other keywords if something is missing); to see full tags/sources of a result: `memory_read`.
3. To query curated knowledge: `kb_search`.
4. After a relevant fact, decision or preference: `memory_remember` with `kind`.
5. Raw content (messages, tool results, notes) goes with `memory_remember` without `kind`.
6. If the user corrects or confirms something: `memory_record_feedback` with the matching `target_id`.
7. Do not store secrets, credentials or tokens.
8. Tag with `tags` when it helps filtering (by project, user or session), remembering that the bank already isolates data.
