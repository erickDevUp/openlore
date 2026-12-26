# Audition — LoCoMo-Conv (OpenLore item 118)

> **Status:** pre-registration committed before the first measured run; results
> and verdict are appended below after the measured runs complete.

## Pre-registration (committed before measured runs)

### Question and scope

LoCoMo-Conv (MiuLab, arXiv 2609.03467, "When Users Don't Ask: Benchmarking
Context-Driven Memory Retrieval in Conversational Agents") recasts the LoCoMo QA
pool into four conversational query styles over fixed LoCoMo memories and fixed
gold evidence `dia_ids`: `dialog`, `implicit`, `counterfactual`, and `composed`
(1,069 two-memory clusters). The audition asks whether OpenLore's hybrid
retrieval beats lexical-only by at least the measured minimum detectable effect
(MDE) on retrieval metrics, whether a broken retrieval control scores ≈0, and
whether at least one published paper baseline can be reproduced with matching
protocol. Scope is **retrieval-only adaptation** (no reader LLM, no LLM judge,
$0).

### Dataset pin (never committed)

- Source: [`MiuLab/LoCoMo-Conv`](https://github.com/MiuLab/LoCoMo-Conv) @ commit
  `1925e924c36e632283ea91f2212157829f4e0e45`.
- `data/locomo10_dialog.json`:
  `https://raw.githubusercontent.com/MiuLab/LoCoMo-Conv/1925e924c36e632283ea91f2212157829f4e0e45/data/locomo10_dialog.json`,
  SHA-256 `d23f955e103d7cc670bda28795bfc8a08968010f7962d643d8c3380bd2511dbc`,
  6,928,601 bytes.
- `data/locomo10_multimem_full.json`:
  `https://raw.githubusercontent.com/MiuLab/LoCoMo-Conv/1925e924c36e632283ea91f2212157829f4e0e45/data/locomo10_multimem_full.json`,
  SHA-256 `4e9f1771d7a916fa7f55fb56fc4aeae6e2f4afc196de22ff5170f147f3531e95`,
  1,983,103 bytes.
- License: no `LICENSE` file exists in the pinned repo; the underlying
  conversations and QA annotations come from `snap-research/locomo` under
  CC BY-NC 4.0; cite both papers. The files live in an ignored cache outside the
  repo and the adapter fails on any SHA-256 mismatch.
- `data/supportive_memory.json` in the repo matches the `supportive_memory`
  arrays embedded in `locomo10_dialog.json`; the adapter parses and counts those
  annotations (11,878 entries over 1,477 QA rows) but does not use them as gold.

### Retrieval-only adaptation and metric definitions

- Ingestion reuses the LoCoMo harness semantics: fresh temp SQLite DB per
  conversation, `memory_remember` with `kind="turn"` and tags `{turn_id:
  dia_id, session, speaker, session_date}`, turn content only; black-box
  `openlore mcp` stdio.
- Query sets follow the upstream evaluation script: every non-empty
  `dialog_query` (1,986 queries, includes category 5 adversarial QA), every
  non-empty `implicit_query` (1,986), every non-empty `counterfactual_query`
  (1,540; category 5 has none), and every `composed_query` cluster (1,069).
- Gold `dia_ids`: `qa.evidence` for dialog/implicit/counterfactual and
  `gold_dia_ids` for composed. Evidence tokens are split on `;`/whitespace and
  canonicalized with `locomo.ResolveEvidence` (LoCoMo v1-compatible; e.g.
  `D30:05` -> `D30:5`); queries with zero resolved refs are excluded (the four
  empty-evidence QA rows in dialog/implicit/counterfactual); unresolved tokens
  on otherwise scored queries are reported.
- One `memory_search {query, limit: 100}` per query. Returned items map to turn
  identities only through `memory_read` `tags.turn_id` (never content),
  deduplicating repeated turn ids keeping first; a non-turn result occupies a
  rank slot matching nothing.
- **Primary metrics:** Recall@10 and MRR overall and per style, using the
  top 10 returned turn identities and `internal/evals.ComputeRanking`
  (v1-compatible ranking definitions; Recall@k = fraction of expected refs
  matched within rank k; MRR = 1/rank of first matching item). Secondary:
  Recall@1/@3, nDCG@10, and the anchor LoCoMo v2 complete-evidence cutoffs
  (`five` = first 5 results, `short` = first 400 tokens, `long` = first 1,200
  tokens, exact Qwen3-0.6B tokenizer, newline-joined result contents) using
  resolved evidence turn texts.
- Metrics are deterministic retrieval metrics independent of any reader LLM.
  Resource measurements: `memory_search` p50/p95 latency, ingest t/s, peak RSS
  (VmHWM), per-conversation temp DB disk bytes, wall runtime, cost $0.
- Anchor scope for comparability: LoCoMo v2 + granite fp32 anchor numbers are
  538/723/907 = 35.14/47.22/59.24% complete-evidence five/short/long, R@1
  .1857, MRR .3000, p50 132.3 ms.

### Systems and repeats

1. **main-hybrid:** `openlore` built from base commit `eee41a5` with
   `--model ibm-granite/granite-embedding-97m-multilingual-r2` (granite fp32
   `onnx/model.onnx`) on fresh banks.
2. **lexical-only:** same binary with `--lexical-only` (`bank set-embedding
   --clear` on each fresh bank; no embedder loaded).
3. **broken-retrieval-disabled:** same commit built in a scratch copy outside
   the repo with `internal/infra/sqlite/memory_service.go` `Store.Search`
   patched to return an empty item list for any non-empty query (D5: no
   `as_of`/scope surface here, so the broken control disables retrieval; patch
   is never committed). Same granite fp32 hybrid engine configuration as main.

Each system runs **2 repeats** (same commit, same dataset, fresh temp DBs) to
measure the noise floor. A published baseline is reproduced only if the
observed numbers match the paper under the same protocol.

### Pre-registered decision rule

Let `noise_floor` be the maximum observed repeat spread (max minus min, absolute
proportion) across both repeats for a metric/scope, and let

`MDE = max(0.02, noise_floor)` (2 percentage points, the same minimum effect
size used by the evals@v3 pre-registered rule), provided `noise_floor < 0.02`;
if `noise_floor >= 0.02`, the benchmark cannot demonstrate separation above its
own noise floor and the verdict is capped at `gate-only`.

The verdict is:

- **`enter`** when all of:
  1. `main-hybrid` beats `lexical-only` by at least `MDE` on **overall
     Recall@10** and **overall MRR**;
  2. no style has `lexical-only` above `main-hybrid` beyond the noise floor on
     Recall@10 or MRR (per-style reporting is mandatory; counterfactual and
     composed styles can test reasoning beyond retrieval);
  3. the broken retrieval control scores ≈0 (`overall Recall@10 <= 0.01` and
     `overall MRR <= 0.01`);
  4. at least one published paper baseline is reproduced with matching
     protocol (candidate: Table 4 Naive RAG / all-MiniLM-L6-v2 raw-turn dense
     retrieval, top-10: dialog .533, implicit .312, counterfactual .573,
     composed .266).
- **`gate-only`** when the benchmark runs and shows separation but one
  `enter` condition fails without making the benchmark useless (for example the
  published baseline cannot be reproduced with matching protocol, or the noise
  floor blocks the MDE), or when baseline reproduction is impossible while the
  other conditions pass.
- **`discard`** when the adapter cannot be completed, main does not beat
  lexical-only, the broken control does not score ≈0, or cost/time makes the
  benchmark impractical.

The rule above is recorded in git history before the first measured run.

## Measured results

_Pending measured runs._

## Verdict

_Pending._
