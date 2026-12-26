# MemoryAgentBench audition (item 118) — LME(S*) + FactConsolidation SH/MH

Status: audition in progress (pre-registered rules committed before final runs).
Owner decisions: Missy | AI Evals D1–D7 (2026-12-26); see
`docs/design/evals/contract.md` (parallel worker branch) and
`docs/design/evals/canonical-table.md`.

## Dataset source, pin and license

- Source: Hugging Face `ai-hyz/MemoryAgentBench` (ICLR 2026), revision
  `7ea066982b140a19337e17e60d45d4076e042faf`, license MIT.
- Files pinned by SHA-256 in `internal/bench/memoryagentbench/dataset.go`
  and verified on every load; raw files and extracted stdlib caches live in
  `/tmp/opencode/openlore-bench/memoryagentbench/` (never committed):
  - `data/Accurate_Retrieval-00000-of-00001.parquet`:
    `56c3cd80fb6731a3e53cd1a6be3148f54df60ff2d290ee50e28f8acebf9655c1`
    (20,024,386 bytes) — contains the 5 `longmemeval_s*` rows.
  - `data/Conflict_Resolution-00000-of-00001.parquet`:
    `24d5c3f09ce0ce15625cb9f8a98f44f0d864ca6c94d7b4ad04eb697ca3a5ff45`
    (1,491,588 bytes) — contains the 8 FactConsolidation rows (SH/MH ×
    6k/32k/64k/262k; this audition uses 6k and 32k).
  - Extracted JSONL caches (one-time pyarrow extraction command in
    `dataset.go:ExtractCommand`): `extracted/lme_s_star.jsonl`
    `3f8216182490f7974705c324ce42e5240baa3b9e8cfdb193991fd9f0ccc7b89f`,
    `extracted/factconsolidation.jsonl`
    `2dd6abe188e48e63439da1d60471f969189d511132dbac2f37272531cf9bc89e`.
  - FactConsolidation ground-truth triple map: `princeton-nlp/MQuAKE`
    commit `fb43dadc2d8cd19d08ce81c63d957b59deb3f3cd`,
    `MQuAKE-CF.json` `fbf1ab9e5243e52da429f7636990096ae0b5f8fbf60f1d4d3a4bf0c9214cd6ea`
    and `MQuAKE-CF-3k-v2.json`
    `f82091cbb668cef8f2537f79f1768af1840184450b347ff8c344336090ddc71e`.

## Retrieval-only adaptation (non-official; caveats)

- **Protocolo: retrieval-only adapted, non-official.** Official
  MemoryAgentBench protocols are QA with a reader LLM (LME(S*) judged by
  GPT-4o; FactConsolidation substring-exact-match accuracy with a reader
  LLM). None of the table numbers here is an official MemoryAgentBench score.
- **LME(S*)** — 5 shared dialogues (~355k tokens each), 300 questions:
  - Each `longmemeval_s*` row is one dialogue; its
    `metadata.haystack_sessions[question_index]` contains the question's gold
    sessions (verified against original LongMemEval answer sessions). Gold
    evidence = turns with `has_answer=true`; turn identity is
    `lme-r<row>-g<group>-s<session>-t<turn>` carried in MCP record tags
    (`turn_id`), mapped back from `memory_search` item ids via `memory_read`
    tags.
  - Each dialogue is ingested once into a fresh bank via MCP
    `memory_remember` (`kind=turn`, tags `turn_id`/`session`/`role`), then all
    60 questions query that bank with `memory_search limit=10` using the
    exact dataset question string (including its `Current Date` prefix).
  - Metrics: Recall@5, Recall@10, MRR over gold turns (plus R@1/R@3/nDCG@10).
  - Split rule: the approved spec marks full 5-dialogue ingest as the long
    pole (>30 min → `gate-only/split`). Granite fp32 measured on this host
    ingests ~0.2 turns/s on these long turns (observed probe), so the full
    6,484-turn corpus is projected at hours (>30 min threshold). The final
    LME table uses the documented split: the first 2 question groups per
    dialogue (10 questions, 172 turns) ingested once per dialogue; the
    projection from observed t/s to the full corpus is recorded. LME(S*)
    verdict is capped at `gate-only` (non-official adaptation and no
    published baseline reproduced).
- **FactConsolidation SH/MH × 6k/32k**:
  - Ground truth ported from MemoryAgentBench
    `utils/audit_factconsolidation.py` over the pinned MQuAKE triple map:
    per (subject, relation) edge the largest serial is current (expected);
    all older serials are superseded (forbidden); `missing_edge` questions
    are excluded (count reported); gold-mismatch ("different") questions use
    the current-fact serial rule and are counted.
  - Fixture seeding: every fact sentence becomes one active/superseded
    memory with `supersedes_id` links along its serial chain; source events
    carry neutral provenance text so raw events cannot leak superseded
    facts through FTS. This uses the engine's `InsertEvent`/`InsertMemory`
    store path because MCP `memory_remember` has no `supersedes_id`/`status`
    write path; queries and the broken negative control run through the
    installed binary over MCP stdio (`memory_search limit=10`).
  - SH and MH rows at the same depth share one identical seeded bank per
    repeat (contexts verified byte-identical).
  - Metrics per SH/MH × 6k/32k: hit@5/hit@10 (all expected current facts in
    top-k), recall@5/@10, MRR, leak@10 (any forbidden superseded fact in
    top-10), zero-leak@10. Gate: leak@10 = 0.
- **Systems**:
  1. `main-hybrid`: main binary, fresh bank default hybrid with granite fp32
     (`ibm-granite/granite-embedding-97m-multilingual-r2`, `onnx/model.onnx`,
     dim 384), FTS5 + RRF.
  2. `lexical-only`: main binary with bank embedding cleared (`--clear`), no
     model loaded.
  3. `broken`: scratch engine build under
     `/tmp/opencode/memoryagentbench-broken/` (patch documented below, never
     committed):
     - LME(S*): retrieval disabled (empty `Store.Search`; embeddings skipped
       at ingest) per D5.
     - FactConsolidation: `memoryTimeFilter.allows` returns true, ignoring
       `as_of`/supersession/lifecycle filters so superseded facts leak.
- **Repeats**: 2 independent repeats per system on the same commit and
  dataset (fresh DB per repeat; FactConsolidation broken reuses a byte copy
  of the repeat's fresh main seed).
- **Cost**: US$0 retrieval-only. No reader LLM or judge. D3 spend is reported
  separately in the outcome section.
- **Metrics independence**: all headline numbers are deterministic and
  independent of any reader LLM.

## Pre-registered decision rules (committed before final measured runs)

- **LME(S*)**: verdict `gate-only` by default. `enter` requires both
  (a) reproduction of a published MemoryAgentBench baseline with its
  official QA protocol/reader under D3 and (b) main hybrid > lexical-only
  above the measured noise floor on Recall@5/@10/MRR and separation from
  the broken build. Otherwise `gate-only` (or `discard` if unusable).
- **FactConsolidation SH/MH 6k/32k**: `enter` if (a) main hybrid > lexical-only
  on current-fact hit/recall metrics above the measured noise floor and
  (b) the broken supersession-off build leaks superseded facts (leak@10 > 0)
  while main satisfies zero-leak@10 = 0; `gate-only` if one condition holds
  or the contract's no-baseline cap applies; `discard` if main does not
  separate and cannot gate.
- Noise floor: two repeats on same commit/dataset; deterministic quality
  metrics expected identical (0 pp); any observed difference is reported.

## Broken-build patches (scratch copies, never committed)

(to be filled with exact diff after final runs)
