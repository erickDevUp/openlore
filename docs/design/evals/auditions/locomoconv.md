# Audition — LoCoMo-Conv (OpenLore item 118)

> **Status:** pre-registration committed at `c885f66` before the first measured
> run; measured results and the `gate-only` verdict are appended below.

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

### Measurement surface

LoCoMo-Conv retrieval-only scoring needs only turn ingestion (`memory_remember`),
retrieval (`memory_search`) and tag readback (`memory_read`); it does not need
`as_of`, `status`/supersession, or `scope` filters. The audition therefore uses
the MCP stdio black-box surface, exactly like the anchor LoCoMo harness, and
does not reach into the engine Go API. This is the deliberate measurement
surface, not a limitation of the adaptation.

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

Measured on 2026-12-26 (UTC) on branch `erickdevup/audit-locomoconv` at commit
`c885f66`. All three systems used the pinned dataset files and tokenizer above
(SHA-256 verified at load), `memory_search` `limit=100`, ranking top 10, and
2 repeats with fresh per-conversation temp SQLite DBs.

- `main-hybrid`: `openlore` built with `CGO_ENABLED=0 GOMAXPROCS=2 GOPROXY=off`
  from `c885f66` (sha256 `5eaaefeac795db287dda231b823e578d07db500ed5c6f323ff01dc2f94d55075`),
  `--model ibm-granite/granite-embedding-97m-multilingual-r2`, ONNX
  `onnx/model.onnx` fp32 (390,004,608 bytes, sha256
  `68e592b160673d30250824c1116bc6ab33f70efb22b97c9e1d7ce1e69c1c9d70`).
- `lexical-only`: same binary with `--lexical-only` (bank embedding cleared on
  each fresh DB; no embedder).
- `broken-retrieval-disabled`: scratch build of the same commit (never
  committed; binary sha256
  `b962e68a5af3ac9d6d09a11714a10a1ef85037f70c837f186ea09ae7067b34ce`) with the
  D5 patch below, same granite fp32 hybrid bank configuration as `main-hybrid`.

Reports: `internal/bench/locomoconv/reports/locomoconv-{main,lexical,broken}.{json,md}`.

**Host-load caveat:** the runs shared the 4-core host with other concurrent
Orca workloads (load average ~5–25 and memory swapping); `main-hybrid` and the
broken control ran concurrently for most of their wall time. Retrieval metrics
are deterministic (identical across repeats, spread `0.0000`), but wall time,
ingest t/s, latency, RSS and disk were measured under that contention and
should be read as observed upper bounds, not isolated-host baselines.

### Summary across 2 repeats (mean/spread; every retrieval spread is 0.0000)

`main-hybrid`:

| Scope | Questions | R@1 | R@3 | R@10 | MRR | nDCG@10 | Five% | Short% | Long% | p50 ms | p95 ms |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| Overall | 6569 | 0.1839/0.0000 | 0.3056/0.0000 | 0.4477/0.0000 | 0.3281/0.0000 | 0.3288/0.0000 | 30.60/0.00 | 38.26/0.00 | 52.23/0.00 | 495.2 | 1831.2 |
| style dialog | 1982 | 0.2605/0.0000 | 0.4199/0.0000 | 0.5776/0.0000 | 0.3938/0.0000 | 0.4237/0.0000 | 45.31/0.00 | 54.19/0.00 | 68.82/0.00 | 343.8 | 1311.0 |
| style implicit | 1982 | 0.0801/0.0000 | 0.1524/0.0000 | 0.2807/0.0000 | 0.1525/0.0000 | 0.1745/0.0000 | 18.06/0.00 | 26.03/0.00 | 40.62/0.00 | 460.5 | 1551.2 |
| style counterfactual | 1536 | 0.2982/0.0000 | 0.4678/0.0000 | 0.6129/0.0000 | 0.4514/0.0000 | 0.4699/0.0000 | 47.20/0.00 | 55.73/0.00 | 69.92/0.00 | 555.2 | 1846.8 |
| style composed | 1069 | 0.0698/0.0000 | 0.1444/0.0000 | 0.2793/0.0000 | 0.3548/0.0000 | 0.2363/0.0000 | 2.71/0.00 | 6.27/0.00 | 17.59/0.00 | 898.6 | 2561.0 |

`lexical-only`:

| Scope | Questions | R@1 | R@3 | R@10 | MRR | nDCG@10 | Five% | Short% | Long% | p50 ms | p95 ms |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| Overall | 6569 | 0.1437/0.0000 | 0.2227/0.0000 | 0.3291/0.0000 | 0.2410/0.0000 | 0.2413/0.0000 | 22.64/0.00 | 28.16/0.00 | 38.10/0.00 | 39.3 | 102.9 |
| style dialog | 1982 | 0.2301/0.0000 | 0.3439/0.0000 | 0.4666/0.0000 | 0.3293/0.0000 | 0.3497/0.0000 | 36.88/0.00 | 44.40/0.00 | 56.05/0.00 | 28.4 | 63.4 |
| style implicit | 1982 | 0.0362/0.0000 | 0.0759/0.0000 | 0.1603/0.0000 | 0.0789/0.0000 | 0.0925/0.0000 | 9.03/0.00 | 13.93/0.00 | 24.52/0.00 | 38.9 | 83.3 |
| style counterfactual | 1536 | 0.2438/0.0000 | 0.3526/0.0000 | 0.4896/0.0000 | 0.3533/0.0000 | 0.3686/0.0000 | 36.85/0.00 | 44.01/0.00 | 54.75/0.00 | 42.9 | 91.3 |
| style composed | 1069 | 0.0388/0.0000 | 0.0838/0.0000 | 0.1565/0.0000 | 0.2164/0.0000 | 0.1336/0.0000 | 1.03/0.00 | 1.68/0.00 | 6.08/0.00 | 67.3 | 166.0 |

`broken-retrieval-disabled`:

| Scope | Questions | R@1 | R@3 | R@10 | MRR | nDCG@10 | Five% | Short% | Long% | p50 ms | p95 ms |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| Overall | 6569 | 0.0000 | 0.0000 | 0.0000 | 0.0000 | 0.0000 | 0.00 | 0.00 | 0.00 | 0.1 | 0.7 |
| style dialog | 1982 | 0.0000 | 0.0000 | 0.0000 | 0.0000 | 0.0000 | 0.00 | 0.00 | 0.00 | 0.1 | 0.7 |
| style implicit | 1982 | 0.0000 | 0.0000 | 0.0000 | 0.0000 | 0.0000 | 0.00 | 0.00 | 0.00 | 0.1 | 0.7 |
| style counterfactual | 1536 | 0.0000 | 0.0000 | 0.0000 | 0.0000 | 0.0000 | 0.00 | 0.00 | 0.00 | 0.1 | 0.8 |
| style composed | 1069 | 0.0000 | 0.0000 | 0.0000 | 0.0000 | 0.0000 | 0.00 | 0.00 | 0.00 | 0.1 | 0.6 |

### Resource measurements per repeat

| System | Repeat | Runtime s | Ingest s | Ingest turns/s | Peak RSS MiB | Disk peak conv bytes | Disk sum conversations bytes |
| --- | --- | --- | --- | --- | --- | --- | --- |
| main-hybrid | 1 | 12955.95 | 5511.33 | 1.07 | 1414.28 | 7684512 | 72387280 |
| main-hybrid | 2 | 3393.32 | 1565.26 | 3.76 | 1691.84 | 7750240 | 72461872 |
| lexical-only | 1 | 317.59 | 52.62 | 111.78 | 36.38 | 6275584 | 60079208 |
| lexical-only | 2 | 446.46 | 52.90 | 111.19 | 36.52 | 6271392 | 59992256 |
| broken-retrieval-disabled | 1 | 6731.35 | 6550.98 | 0.90 | 1414.73 | 7705016 | 72552488 |
| broken-retrieval-disabled | 2 | 2771.97 | 2719.90 | 2.16 | 1524.29 | 7709112 | 72400408 |

Per-repeat `main-hybrid` latency was p50 778.8 / p95 3093.8 ms (repeat 1) and
p50 211.6 / p95 568.5 ms (repeat 2); per-repeat search latency tables and
per-conversation breakdowns are in the committed JSON/Markdown reports. Cost:
USD 0 for all systems (local retrieval only; no LLM answerer or judge).

### Broken-retrieval control patch (scratch build, never committed)

Scratch copy of `c885f66` outside the repo (`git archive HEAD | tar -x -C
/tmp/opencode/locomoconv-broken/src`), patched only in
`internal/infra/sqlite/memory_service.go`:

```diff
 func (s *Store) Search(ctx context.Context, bankID string, input memory.SearchInput) (memory.SearchResult, error) {
   empty := memory.SearchResult{Items: []memory.SearchItem{}}
+  if strings.TrimSpace(input.Query) != "" {
+    return empty, nil
+  }
```

Built with `CGO_ENABLED=0 GOMAXPROCS=2 GOPROXY=off go build -o
/tmp/opencode/locomoconv-bin/openlore-broken ./cmd/openlore` and run through the
same harness with `--openlore /tmp/opencode/locomoconv-bin/openlore-broken
--model ibm-granite/granite-embedding-97m-multilingual-r2 --system
broken-retrieval-disabled --repeats 2`. The patch exists only in the scratch
tree and is never committed.

### Baseline reproduction outcome

Not reproduced; declared impossible with matching protocol for the audition
systems. The pre-registered candidate is the upstream Naive RAG /
all-MiniLM-L6-v2 raw-turn dense baseline (top-10: dialog .533, implicit .312,
counterfactual .573, composed .266). Upstream
`retrieval/run_dense.py` at the pinned commit (`1925e924...`) is a pure dense
baseline using `sentence-transformers/all-MiniLM-L6-v2` that (a) ingests only
turns from sessions referenced by some QA evidence, (b) formats each document as
`DATE: {date}\n{speaker} said, "{text}"` (plus `blip_caption` when present),
(c) ranks documents by cosine similarity top-k, and (d) computes recall@10 by
substring-matching each returned document text against turn text to recover
`dia_id`s (`recompute_recall_atK.py`). This audition's adapter is deliberately
the anchor-LoCoMo black-box protocol: it ingests all 5,882 turns as raw turn
text, uses `memory_search` top-10 mapped by `memory_read` `tags.turn_id`, and
its systems are OpenLore configurations only. OpenLore's model registry at this
commit supports granite fp32 and multilingual-e5-small, not
all-MiniLM-L6-v2, and `main-hybrid` is FTS5+RRF hybrid rather than pure dense,
so neither the model nor the ingestion/formatting/scoring protocol matches the
published baseline. Adding a non-OpenLore MiniLM dense baseline or a new model
would be a new system outside the pre-registered scope; per the pre-registered
rule this caps the verdict at `gate-only`.

### Pre-registered rule evaluation

- **Noise floor / MDE:** max retrieval-metric spread across repeats for every
  system/scope is `0.0000` (< 0.02), so `MDE = max(0.02, 0.0000) = 0.02`.
- **Condition 1 (separation): PASS.** `main-hybrid` minus `lexical-only`:
  overall Recall@10 `0.4477 - 0.3291 = +0.1186` and overall MRR
  `0.3281 - 0.2410 = +0.0871`, both ≥ 0.02.
- **Condition 2 (no style regression beyond noise): PASS.** `lexical-only`
  never exceeds `main-hybrid` in any style on Recall@10 or MRR; the smallest
  `main-hybrid` margins are dialog Recall@10 `+0.1110` and dialog MRR `+0.0644`
  (all styles positive on both metrics).
- **Condition 3 (broken control ≈0): PASS.** overall Recall@10 `0.0000` and
  overall MRR `0.0000` (both ≤ 0.01).
- **Condition 4 (published baseline reproduced): FAIL.** No published baseline
  was reproduced with matching protocol (see above).
- **Time/cost note:** the benchmark completed at $0 and deterministic metrics,
  but `main-hybrid` took ~4.5 h for 2 repeats on this shared/contended host
  (repeat 1 3.6 h, repeat 2 0.94 h), driven by granite fp32 ONNX embedding of
  every ingested turn and query; practical cost should be considered when
  scheduling repeated evaluation.

## Verdict

**`gate-only`.** The adapter ran end-to-end, `main-hybrid` beats `lexical-only`
by well above the measured MDE on overall Recall@10 and MRR and on every style,
and the broken-retrieval control scores exactly 0, satisfying conditions 1–3.
Condition 4 cannot be met because the published baseline's model and
ingestion/formatting/scoring protocol cannot be reproduced with the audition
systems; per the pre-registered rule, baseline reproduction being impossible
while the other conditions pass caps the verdict at `gate-only`. This benchmark
is useful as an internal retrieval regression gate (hybrid vs lexical separation
is large and deterministic), but it is not calibrated against a published
protocol baseline and cannot support an `enter` recommendation.
