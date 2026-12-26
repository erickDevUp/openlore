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
    `dfc4448f305edf941d36dd7e40739dbfa8691fa06ff6620423618fdb00093f7b`,
    `extracted/factconsolidation.jsonl`
    `2dd6abe188e48e63439da1d60471f969189d511132dbac2f37272531cf9bc89e`.
  - FactConsolidation ground-truth triple map: `princeton-nlp/MQuAKE`
    commit `fb43dadc2d8cd19d08ce81c63d957b59deb3f3cd`,
    `MQuAKE-CF.json` `fbf1ab9e5243e52da429f7636990096ae0b5f8fbf60f1d4d3a4bf0c9214cd6ea`
    and `MQuAKE-CF-3k-v2.json`
    `f82091cbb668cef8f2537f79f1768af1840184450b347ff8c344336090ddc71e`.

## Retrieval-only adaptation (non-official; caveats)

- **Protocol: retrieval-only adapted, non-official.** Official
  MemoryAgentBench protocols are QA with a reader LLM (LME(S*) judged by
  GPT-4o; FactConsolidation substring-exact-match accuracy with a reader
  LLM). None of the table numbers here is an official MemoryAgentBench score.
- **LME(S*)** — 5 shared dialogues (~355k tokens each), 300 questions:
  - Each `longmemeval_s*` row is one dialogue; its
    `metadata.haystack_sessions[question_index]` contains the question's gold
    sessions (verified against original LongMemEval answer sessions). Gold
    evidence = turns with `has_answer=true`; gold turn identity is
    `lme-r<row>-s<context-session>-t<turn>` carried in MCP record tags
    (`turn_id`), mapped back from `memory_search` item ids via `memory_read`
    tags.
  - Each dialogue's full shared `context` (all sessions, including
    distractors) is ingested once into a fresh bank via MCP
    `memory_remember` (`kind=turn`, tags `turn_id`/`session`/`role`);
    `haystack_sessions[question_index]` gold sessions are matched by exact
    role/content to the shared context sessions (gold turn id
    `lme-r<row>-s<session>-t<turn>`). Then all eligible questions query that
    bank with `memory_search limit=10` using the exact dataset question string
    (including its `Current Date` prefix).
  - Metrics: Recall@5, Recall@10, MRR over gold turns (plus R@1/R@3/nDCG@10).
  - Split rule: the approved spec marks full 5-dialogue ingest as the long
    pole (>30 min → `gate-only/split`). Granite fp32 measured on this host
    ingests ~0.2 turns/s on these long turns (observed probe), so the full
    6,440-turn corpus is projected at hours (>30 min threshold). The final
    LME table uses the documented split: the first 2 question groups per
    dialogue (10 questions) ingested with their gold sessions plus the first
    context session of each dialogue as a non-gold distractor (230 turns
    across 5 dialogues), once per dialogue; the projection from observed
    t/s to the full corpus is recorded. (A pre-run check corrected an initial
    harness draft that ingested only the 172 gold-session turns with no
    non-gold distractor context; the split now always includes the prefix
    distractor session.) LME(S*) verdict is capped at `gate-only`
    (non-official adaptation and no published baseline reproduced).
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

## Measurement surface and declared caps

- **FactConsolidation (Go API write path, MCP query path).** Supersession
  fixtures (`supersedes_id`, active/superseded status, validity) are written
  through the Go engine store API (`Store.InsertEvent`/`Store.InsertMemory`)
  because the MCP `memory_remember` tool cannot express supersession/status.
  Retrieval queries and the broken negative control run through the
  installed binary over MCP stdio (`memory_search limit=10`); no query-side
  `as_of` flag is needed because active/supersession filtering is implicit
  in the search path. Declared cap: fixture seeding is not MCP black-box;
  query scoring and the negative control are.
- **LME(S*) (MCP ingest and query).** Every turn is ingested with MCP
  `memory_remember` and queried with MCP `memory_search`/`memory_read`; no
  Go API shortcut is used for retrieval. The split is disclosed above.

## D3 published-baseline reproduction attempt and cost

The optional D3 reader-LLM reproduction was evaluated before final runs and
not attempted because the remaining provider budget cannot cover even one
official-protocol pass:

- OpenRouter key check (`GET https://openrouter.ai/api/v1/key`, 2026-12-26):
  key limit US$1.00, already spent US$0.030375, remaining **US$0.969625**.
- `openai/gpt-4o-mini` pricing returned by `/api/v1/models`: US$0.15 per
  million input tokens, US$0.60 per million output tokens.
- Lower-bound reader input for the official long-context protocol using the
  pinned parquet `context` fields (chars/4 token estimate, excluding prompts,
  answers and judge calls):
  - LME(S*) 300 questions x ~407k context tokens (~1.6M chars / 4) =
    **~122.1M input tokens** = **~US$18.32** at gpt-4o-mini input pricing.
  - FactConsolidation SH/MH x 6k/32k 400 questions x per-row context
    (6,539 or 34,141 tokens) = **~8.136M input tokens** = **~US$1.22** at
    gpt-4o-mini input pricing.
- Both official-protocol lower bounds exceed the remaining US$0.969625 key
  limit (and the RAG/reader and judge protocols add more). D3 spend for this
  audition is therefore **US$0** and no published MemoryAgentBench baseline
  was reproduced; all reported numbers are retrieval-only, non-official.

## Broken-build patches (scratch copies, never committed)

Scratch engine trees at `/tmp/opencode/memoryagentbench-broken/{lme-recency,fc-supersession}`
were created with `git archive HEAD` and built with
`CGO_ENABLED=0 GOMAXPROCS=2 GOPROXY=off go build -o /tmp/opencode/memoryagentbench-broken/<name>-bin/openlore ./cmd/openlore`.
No broken-build code is committed.

### FactConsolidation broken build — `as_of`/supersession/lifecycle filters off

`internal/infra/sqlite/memory_service.go`:

```diff
--- a/internal/infra/sqlite/memory_service.go
+++ b/internal/infra/sqlite/memory_service.go
@@ -226,6 +226,8 @@
 }
 
 func (f *memoryTimeFilter) allows(id, status string, validFromNS, validUntilNS sql.NullString) (bool, error) {
+	// memoryagentbench broken-build negative control: as_of/supersession/lifecycle filters disabled.
+	return true, nil
 	validFrom, err := timeFromNull(validFromNS)
 	if err != nil {
 		return false, err
```

Built binary SHA-256:
`c3d1f0d14261c9ef2c8e039f8a2643c323b135a565260dfdac8228bfaccca737`.

### LME(S*) broken build — retrieval disabled (D5)

`internal/infra/sqlite/memory_service.go` + `internal/infra/sqlite/embeddings_sqlite.go`:

```diff
--- a/internal/infra/sqlite/memory_service.go
+++ b/internal/infra/sqlite/memory_service.go
@@ -451,7 +451,9 @@
 // first floor(limit/2) slots are reserved for lexical full-query (AND) matches;
 // the rest preserves this ranking order.
 func (s *Store) Search(ctx context.Context, bankID string, input memory.SearchInput) (memory.SearchResult, error) {
+	// memoryagentbench broken-build negative control (D5): retrieval disabled.
 	empty := memory.SearchResult{Items: []memory.SearchItem{}}
+	return empty, nil
 	bank, err := s.GetBank(ctx, bankID)
 	if err != nil {
 		return empty, err
--- a/internal/infra/sqlite/embeddings_sqlite.go
+++ b/internal/infra/sqlite/embeddings_sqlite.go
@@ -111,6 +111,8 @@
 // embedMemoryTx embeds an active memory when its bank has an active embedding
 // model. Without an active model it is a no-op.
 func (s *Store) embedMemoryTx(ctx context.Context, q dbtx, bankID, memoryID, content string) error {
+	// memoryagentbench broken-build negative control (D5): embeddings disabled.
+	return nil
 	cfg, err := getBankConfig(ctx, q, bankID)
 	if err != nil {
 		return err
```

Built binary SHA-256:
`d5e4b9d364898bfd662e592aa9b386358f8127e18cb01be2f62aaefd7558a16e`.

