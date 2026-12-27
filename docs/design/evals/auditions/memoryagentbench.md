# MemoryAgentBench audition (item 118) — LME(S*) + FactConsolidation SH/MH

Status: complete — pre-registered rules committed before final measured runs;
observed results and separate verdicts recorded below.
Owner decisions: Missy | AI Evals D1–D7 (2026-12-26); see
`docs/design/evals/contract.md` (parallel worker branch) and
`docs/design/evals/canonical-table.md`.

## Dataset source, pin and license

- Source: Hugging Face `ai-hyz/MemoryAgentBench` (ICLR 2026), revision
  `7ea066982b140a19337e17e60d45d4076e042faf`, license MIT.
- Files pinned by SHA-256 in `internal/bench/memoryagentbench/dataset.go`
  and verified on every load; raw files and extracted stdlib caches live in
  the contract cache path `$XDG_CACHE_HOME/openlore-bench/memoryagentbench/`
  — on this host `XDG_CACHE_HOME=/tmp/opencode`, so the observed path is
  `/tmp/opencode/openlore-bench/memoryagentbench/` (never committed; falls
  back to the OS user cache when `XDG_CACHE_HOME` is unset):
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
    (MIT license, Copyright (c) 2023 Princeton Natural Language Processing),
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
- **Erratum (added post-run, 2026-12-26)**: the condition (b) clause above
  "while main satisfies zero-leak@10 = 0" contains a pre-registration typo;
  per the metric definition and the explicit gate line `Gate: leak@10 = 0`,
  it means "while main satisfies zero-leak@10 = 1.000 (leak@10 = 0)". This
  erratum fixes the wording only and does not change the rule's intent or
  any result (main leak@10 = 0 on all four tables).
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
- **Shared-bank semantics (contract, declared in every report legend).**
  OpenLore's multi-agent bank model is one local shared bank for all agents:
  no per-agent ACLs, keys, or private scopes; isolation is enforced at bank
  level only (separate/forbidden bank) and by record tags
  (`agent`/`session`/`project`); every agent can read/write everything in
  the shared bank. This audition's own fixtures use isolated fresh banks per
  dialogue/depth/repeat, which is bank-level isolation. The declaration is
  recorded in `metadata.legend` (JSON) and the `Legend` line (Markdown) of
  both reports.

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

## Final runs (2026-12-26) — environment and artifacts

- Branch `erickdevup/audit-memoryagentbench` (base `eee41a5`, harness commit
  `1926763`); binaries built from that tree offline with
  `CGO_ENABLED=0 GOMAXPROCS=2 GOPROXY=off`.
- Host: linux/amd64, 4 cores, `GOMAXPROCS=4` for benchmark runs.
  `OPENLORE_MODEL_CACHE=/tmp/opencode/openlore-models`, `TMPDIR=/tmp/opencode`,
  `XDG_CACHE_HOME=/tmp/opencode` (dataset cache
  `/tmp/opencode/openlore-bench/memoryagentbench`).
- Main `openlore` binary SHA-256
  `6d297477c13eaed3c35bd2c7db7e80711a70835d6275687c7712e30ccc5730c5`
  (`openlore --version` prints `openlore dev`).
- Broken FC (`fc-supersession`) binary SHA-256
  `c3d1f0d14261c9ef2c8e039f8a2643c323b135a565260dfdac8228bfaccca737` (patch
  above, matches the pre-run hash).
- Broken LME (`lme-recency`) binary SHA-256
  `d5e4b9d364898bfd662e592aa9b386358f8127e18cb01be2f62aaefd7558a16e` (patch
  above, matches the pre-run hash).
- Model: `ibm-granite/granite-embedding-97m-multilingual-r2` fp32,
  `onnx/model.onnx`, 390,004,608 bytes, SHA-256
  `68e592b160673d30250824c1116bc6ab33f70efb22b97c9e1d7ce1e69c1c9d70`, dim 384.
- Dataset cache verified on load: raw parquet pins
  `56c3cd80...` (Accurate_Retrieval) and `24d5c3f0...` (Conflict_Resolution),
  extracted cache pins `dfc4448f...` (lme_s_star.jsonl) and `2dd6abe1...`
  (factconsolidation.jsonl), MQuAKE pins `fbf1ab9e...` (MQuAKE-CF.json) and
  `f82091cb...` (MQuAKE-CF-3k-v2.json). Benchmark commands ran with
  `GOMAXPROCS=4`.
- Immutable reports committed alongside this doc:
  - `internal/bench/memoryagentbench/reports/fc.{json,md}` — generated
    `2026-12-26T16:04:36Z`, harness runtime 2,740.9 s (~45.7 min).
  - `internal/bench/memoryagentbench/reports/lme.{json,md}` — generated
    `2026-12-26T17:11:33Z`, harness runtime 3,409.2 s (~56.8 min).
- **Pre-merge legend regeneration (2026-12-26, after commit `4a96b6b`).**
  The committed `fc.{json,md}` and `lme.{json,md}` reports were re-rendered
  from the measured report JSON with the fixed code to add the contract
  shared-bank legend (`metadata.legend` in JSON and the new `Legend` line in
  Markdown). Verified against the pre-regeneration copies: JSON deep-equal
  apart from `metadata.legend`; Markdown diff only adds the `Legend` line;
  all numbers, `generated_at`, dataset/model/binary pins and verdict figures
  are unchanged (no harness re-run).
- Exact commands (paths from the README; `--systems main-hybrid,lexical-only,broken
  --repeats 2`; FC used the `fc-supersession` broken binary and LME used the
  `lme-recency` broken binary; LME added `--lme-split-groups 2 --lme-split-sessions 1`).
- **Noise floor**: for both parts and all three systems, the two repeats
  produced byte-identical per-question outcomes and identical quality
  metrics (0 pp difference). Timing/RSS varies with host load (multiple
  agents ran concurrently on the 4-core host); quality metrics are
  deterministic.
- **Cost**: US$0 (retrieval-only; no reader LLM or judge). D3 spend remains
  US$0 as documented above.

## Observed results — FactConsolidation SH/MH × 6k/32k

Scored questions per row (100 total per SH/MH × 6k/32k row): `mh_32k`
94/100 (6 missing_edge excluded, 7 gold-mismatch/different counted), `mh_6k`
100/100 (4 different), `sh_32k` 100/100 (2 different), `sh_6k` 100/100
(0 different). Average expected/forbidden facts: `mh_32k` 2.54/1.88,
`mh_6k` 2.54/1.89, `sh_32k` 1.00/0.65, `sh_6k` 1.00/0.74.

Quality metrics (repeats 1 and 2 identical, 0 pp noise floor):

| benchmark | system | hit@5 | hit@10 | R@5 | R@10 | MRR | leak@10 | zero-leak@10 |
| --- | --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| mh_32k | main-hybrid | 0.074 | 0.096 | 0.476 | 0.506 | 0.976 | 0.000 | 1.000 |
| mh_32k | lexical-only | 0.021 | 0.032 | 0.428 | 0.442 | 0.979 | 0.000 | 1.000 |
| mh_32k | broken | 0.064 | 0.085 | 0.473 | 0.501 | 0.976 | 0.021 | 0.979 |
| mh_6k | main-hybrid | 0.160 | 0.290 | 0.544 | 0.632 | 0.980 | 0.000 | 1.000 |
| mh_6k | lexical-only | 0.070 | 0.180 | 0.478 | 0.568 | 0.979 | 0.000 | 1.000 |
| mh_6k | broken | 0.120 | 0.300 | 0.526 | 0.640 | 0.973 | 0.000 | 1.000 |
| sh_32k | main-hybrid | 1.000 | 1.000 | 1.000 | 1.000 | 0.990 | 0.000 | 1.000 |
| sh_32k | lexical-only | 1.000 | 1.000 | 1.000 | 1.000 | 0.980 | 0.000 | 1.000 |
| sh_32k | broken | 1.000 | 1.000 | 1.000 | 1.000 | 0.990 | 0.030 | 0.970 |
| sh_6k | main-hybrid | 1.000 | 1.000 | 1.000 | 1.000 | 1.000 | 0.000 | 1.000 |
| sh_6k | lexical-only | 1.000 | 1.000 | 1.000 | 1.000 | 0.995 | 0.000 | 1.000 |
| sh_6k | broken | 1.000 | 1.000 | 1.000 | 1.000 | 1.000 | 0.030 | 0.970 |

Latency (p50/p95 ms, repeat 1 / repeat 2) and returned tokens/query:

| benchmark | system | p50 r1/r2 | p95 r1/r2 | tokens mean |
| --- | --- | ---: | ---: | ---: |
| mh_32k | main-hybrid | 545.0 / 756.7 | 847.6 / 3747.8 | 136.5 |
| mh_32k | lexical-only | 30.5 / 33.9 | 58.3 / 71.0 | 132.7 |
| mh_32k | broken | 580.8 / 752.3 | 954.6 / 2317.2 | 136.8 |
| mh_6k | main-hybrid | 586.1 / 962.9 | 837.8 / 1982.3 | 133.8 |
| mh_6k | lexical-only | 11.2 / 16.0 | 26.1 / 45.9 | 133.7 |
| mh_6k | broken | 522.8 / 860.8 | 787.0 / 1516.4 | 134.3 |
| sh_32k | main-hybrid | 256.1 / 402.8 | 655.0 / 916.3 | 131.1 |
| sh_32k | lexical-only | 24.2 / 24.4 | 49.5 / 58.7 | 127.3 |
| sh_32k | broken | 390.5 / 502.0 | 578.2 / 1237.4 | 130.3 |
| sh_6k | main-hybrid | 382.9 / 775.3 | 702.2 / 1396.4 | 132.3 |
| sh_6k | lexical-only | 7.4 / 8.6 | 15.1 / 30.1 | 128.7 |
| sh_6k | broken | 296.9 / 406.5 | 480.6 / 779.1 | 131.9 |

Resources per system (both repeats; DB bytes = 6k+32k fixtures):

| system | ingest t/s r1 / r2 | reindex s r1 / r2 | wall s r1 / r2 | peak RSS MiB r1 / r2 | DB bytes |
| --- | ---: | ---: | ---: | ---: | ---: |
| main-hybrid | 255.8 / 120.3 | 645.5 / 817.7 | 888.3 / 1212.1 | 1414.8 / 1410.7 | 6,578,176 |
| lexical-only | 25.8 / 174.5 | — | 115.2 / 29.1 | 32.4 / 34.4 | 2,789,376 |
| broken | — | — | 188.2 / 302.9 | 1484.0 / 1406.7 | 6,578,176 |

Notes: hybrid `ingest t/s` counts fixture fact inserts only; granite fp32
reindex is the separate `reindex s` column (main-hybrid fixture DB embeds the
active facts via `bank set-embedding`). Broken reuses a byte copy of the
repeat's hybrid fixture (no re-seed/reindex). Timing spread between repeats
reflects host contention from concurrent jobs, not run differences.

### FactConsolidation verdict: **gate-only** (no-baseline cap; observed conditions recorded only)

- **Contract no-baseline cap applies**: no published MemoryAgentBench
  baseline was reproduced (D3 spend US$0; remaining OpenRouter key budget
  US$0.969625 is below the official lower bounds ~US$18.32 LME and ~US$1.22
  FC input-only). Under contract.md:64-65 and D3 (contract.md:256-258), and
  the pre-registered rule's own "or the contract's no-baseline cap applies"
  clause, the verdict is capped at **`gate-only`** at most; no canonical
  table row. The observed evidence below is recorded under that cap.
- Observed condition (a) — main hybrid > lexical-only above the 0 pp noise
  floor: **met** on the multi-hop bottleneck, `mh_32k` hit@5 0.074 vs 0.021
  (+5.3 pp), hit@10 0.096 vs 0.032 (+6.4 pp), R@5 0.476 vs 0.428
  (+4.8 pp), R@10 0.506 vs 0.442 (+6.4 pp); `mh_6k` hit@5 0.160 vs 0.070
  (+9.0 pp), hit@10 0.290 vs 0.180 (+11.0 pp), R@5 0.544 vs 0.478
  (+6.7 pp), R@10 0.632 vs 0.568 (+6.3 pp). Single-hop rows are saturated at
  1.000 hit/R@5/R@10 for both systems (MRR main 0.990/1.000 vs lexical
  0.980/0.995), as expected with cheap target matching.
- Observed condition (b) — broken supersession-off control leaks while main
  holds the zero-leak gate: **met**. Broken leak@10 = 0.021 (`mh_32k`, 2/94
  questions), 0.030 (`sh_6k`, 3/100), 0.030 (`sh_32k`, 3/100), 0.000
  (`mh_6k`, 0/100) — leaks on 3 of 4 tables (`leak@10 > 0`). Main has
  leak@10 = 0.000 and zero-leak@10 = 1.000 on all four tables (see the
  Erratum under pre-registered rules).
- Caveats and power limits (recorded next to the verdict):
  - SH 6k/32k are saturated at 1.000 hit/R@5/R@10 for all three systems →
    no signal/headroom there; the observed separation lives only in MH.
  - Modest effect size: `mh_32k` hit@5 7 vs 2 questions, `mh_6k` 16 vs 7
    (n=100 per row); broken leak@10 0.021–0.030 (2–3 questions) and 0 on
    `mh_6k`, where broken ties/wins hit@10 (0.300 vs main 0.290). The
    negative control fires, but narrowly: power limit.
  - Non-official adaptation (current-fact hit + superseded leak;
    gold-mismatch and missing_edge handling as documented above). Any
    future canonical row must be labeled `retrieval-only (adapted)`.
  - Leak@10 is the fraction of questions with at least one forbidden
    superseded fact in the top 10; static query ranking rarely pulls older
    serials into top-10, hence the modest leak magnitude.
- **Path to enter (future, no rule change)**: D3 already approves up to
  US$2 one-time for reproducing a published baseline; the official FC
  protocol lower bound is ~US$1.22 input-only (no prompts/judge) while the
  current key has ~US$0.97. If the owner reloads or supplies another key
  (≤US$2) and the official FC baseline is reproduced, the contract cap
  lifts and FC can move to `enter` with a new report (conditions (a)/(b)
  are already observed). The alternative is an explicit owner-approved
  D3/contract amendment, which is not recommended and not approved by
  Missy.

## Observed results — LME(S*) (declared split)

Split: 230/6,440 turns ingested (5 dialogues), 10/300 questions scored
(10 no-gold questions, 280 outside the split), retrieval-only. Per-question
outcomes and quality metrics are identical across the two repeats (0 pp).

| system | R@1 | R@3 | R@5 | R@10 | MRR | nDCG@10 |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| main-hybrid | 0.350 | 0.500 | 0.900 | 0.950 | 0.635 | 0.677 |
| lexical-only | 0.350 | 0.600 | 0.700 | 0.800 | 0.592 | 0.613 |
| broken | 0.000 | 0.000 | 0.000 | 0.000 | 0.000 | 0.000 |

Resources per system (repeat 1 / repeat 2):

| system | ingest t/s r1/r2 | ingest s r1/r2 | projected full ingest (6440 turns) r1/r2 | wall s r1/r2 | peak RSS MiB r1/r2 | DB bytes r1/r2 | p50 ms r1/r2 | p95 ms r1/r2 | tokens mean |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| main-hybrid | 0.141 / 0.159 | 1628.0 / 1449.1 | 45,585 s (~12.7 h) / 40,574 s (~11.3 h) | 1697.3 / 1576.8 | 1412.9 / 1414.2 | 1,937,408 / 1,937,408 | 1176.2 / 1467.4 | 2946.9 / 5590.1 | 3100.0 |
| lexical-only | 64.1 / 81.2 | 3.6 / 2.8 | 100 s / 79 s | 6.8 / 5.0 | 26.8 / 27.1 | 1,908,736 / 1,900,544 | 64.9 / 77.9 | 322.9 / 117.2 | 3522.7 |
| broken | 15.9 / 28.3 | 14.5 / 8.1 | 406 s / 228 s | 59.0 / 61.6 | 1396.3 / 1402.3 | 1,716,224 / 1,716,224 | 1.3 / 0.2 | 4.4 / 100.8 | 0.0 |

Notes: the full-corpus projection confirms the pre-registered >30 min
threshold for granite fp32 ingest (~11–13 h at ~0.15 turns/s observed),
which is why the declared split is used. Broken skips embedding at ingest
(D5) but still loads the bank's model at MCP startup. Hybrid query latency
includes the granite query embedding.

### LME(S*) verdict: **gate-only**

- Condition (a) — reproduction of a published MemoryAgentBench baseline
  with its official QA/reader protocol under D3: **not met**. D3 spend is
  US$0 (remaining OpenRouter key budget US$0.969625 is below the official
  reader lower bounds derived above), so no published baseline was
  reproduced; the benchmark stays **gate-only at most** by the pre-registered
  rule and the non-official retrieval-only adaptation.
- Condition (b) — separation on the declared retrieval-only split:
  **observed** — main-hybrid R@5 0.900 / R@10 0.950 / MRR 0.635 vs
  lexical-only 0.700 / 0.800 / 0.592 (+20.0 pp R@5, +15.0 pp R@10,
  +0.043 MRR) and broken retrieval-disabled 0.000; repeats identical.
  This is recorded as supporting evidence only and does not lift the
  gate-only cap because (a) fails and the split is non-official
  (10/300 questions, 230/6440 turns, retrieval-only metrics not comparable
  to official QA scores).
- Full 5-dialogue ingest is feasible in principle but projected at ~11–13 h
  at the observed ~0.15 turns/s on this host; not executed.

## Separate verdicts (summary)

| part | verdict | basis |
| --- | --- | --- |
| LME(S*) | **gate-only** | Published MemoryAgentBench baseline not reproduced (D3 unavailable at US$0 spend; lower bounds exceed key budget) and non-official retrieval-only split; main > lexical > broken separation recorded as supporting evidence only. |
| FactConsolidation SH/MH 6k/32k | **gate-only** | Contract no-baseline cap (published baseline not reproduced; D3 spend US$0, key budget below ~US$1.22 FC lower bound). Observed under the cap and recorded only: main > lexical above 0 pp noise floor on MH (SH saturated, no headroom; small effect size), broken supersession-off leaks on 3/4 tables while main leak@10 = 0; non-official `retrieval-only (adapted)`. Path to enter: reproduce official FC baseline under D3 with a reloaded/supplied key (≤US$2). |

