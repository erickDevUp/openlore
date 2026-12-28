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

## Attribution and license (post-run documentation)

- **LoCoMo:** Maharana et al., 2024, "Evaluating Very Long-Term
  Conversational Memory of LLM Agents" (ACL 2024); underlying conversations and
  QA annotations are licensed CC BY-NC 4.0
  (https://creativecommons.org/licenses/by-nc/4.0/). Cite LoCoMo and the
  LoCoMo-Conv paper when using this benchmark.
- **MiuLab/LoCoMo-Conv derivative:** the pinned repo @`1925e924` has no
  `LICENSE` file; the owner should confirm use of this unlicensed derivative.
- Dataset files live only in the ignored cache outside the repo:
  `$XDG_CACHE_HOME/openlore-bench/locomoconv/`
  (`XDG_CACHE_HOME=${XDG_CACHE_HOME:-$HOME/.cache}`); on this host
  `XDG_CACHE_HOME=/tmp/opencode`, so the path resolves to
  `/tmp/opencode/openlore-bench/locomoconv/`.

## Contract legend, gates, and shared-bank semantics

- **Fixed legend (reports):** protocol `retrieval-only (adapted)`;
  embedder `ibm-granite/granite-embedding-97m-multilingual-r2` fp32
  `onnx/model.onnx` (hybrid FTS5+RRF) for `main-hybrid`, `none (lexical-only;
  no embedding model loaded)` for `lexical-only`, and the same granite fp32
  hybrid bank with retrieval disabled in the scratch D5 build for
  `broken-retrieval-disabled`.
- **Shared bank semantics:** one local shared bank for all agents: no per-agent
  ACLs, keys or private scopes; isolation is enforced at bank level
  (separate/forbidden bank) and by record tags `agent`/`session`/`project`;
  every agent may read and write everything in the shared bank.
- **Tokens returned per query:** `Tokens returned per query estimated as
  chars/4 (ceil(total returned runes / 4)) over the contents of the top-10
  returned memory_search results; reported mean / p50 / p95.` Reported overall
  and per style in every report.
- **Gates (explicit N/A with reasons in every report):**
  - `leaks=n/a`: no cross-bank leak scenario — each conversation runs in an
    isolated fresh temp SQLite DB with one bank; `leaks=0` is not measured by a
    cross-bank test.
  - `abstention=n/a`: LoCoMo-Conv queries all expect gold evidence; there are
    no unanswerable/abstention cases (empty-evidence rows are excluded queries,
    not abstention tests).
  - `as_of=n/a`: no `as_of`/time-filter query in LoCoMo-Conv; the adapter never
    passes `as_of`.
  - `lineage=n/a`: no derived or superseded memories are created; only
    `kind=turn` turns are remembered, so there is no lineage/supersession
    expectation.

## Measured results

### Measurement surface (documented post-run in `e9b0c63`; not part of the pre-registered rule)

LoCoMo-Conv retrieval-only scoring needs only turn ingestion (`memory_remember`),
retrieval (`memory_search`) and tag readback (`memory_read`); it does not need
`as_of`, `status`/supersession, or `scope` filters. The audition therefore uses
the MCP stdio black-box surface, exactly like the anchor LoCoMo harness, and
does not reach into the engine Go API. This is the deliberate measurement
surface, not a limitation of the adaptation.

Measured in two batches: `main-hybrid` and `lexical-only` on 2026-12-27 (UTC), `broken-retrieval-disabled` on 2026-12-28 (UTC), on branch `erickdevup/audit-locomoconv` at harness commit `d38541c` (engine code unchanged from `eee41a5`). All three systems used the pinned dataset files above (SHA-256 enforced at load) and the Qwen3-0.6B tokenizer (validated structurally at load; SHA-256 recorded in report metadata), `memory_search` `limit=100`, ranking top 10, and 2 repeats with fresh per-conversation temp SQLite DBs.

- `main-hybrid`: `openlore` built with `CGO_ENABLED=0 GOMAXPROCS=2 GOPROXY=off` from `d38541c` (sha256 `a783a5a2d3c883cbe03ecae4f8f3bcf824107d94b371220206d13b33342ed11f`), `--model ibm-granite/granite-embedding-97m-multilingual-r2`, ONNX `onnx/model.onnx` fp32 (390,004,608 bytes, sha256 `68e592b160673d30250824c1116bc6ab33f70efb22b97c9e1d7ce1e69c1c9d70`).
- `lexical-only`: same binary with `--lexical-only` (bank embedding cleared on each fresh DB; no embedder loaded).
- `broken-retrieval-disabled`: scratch build of `d38541c` (never committed; binary sha256 `3c68cf8b670065359279270ae47f18173cb6a9b90b75f5d16eb24fb2c6d3c50e`) with the D5 patch below, same granite fp32 hybrid bank configuration as `main-hybrid`.

New immutable run-id reports (contract format `<suite>@<version>-<YYYYMMDDThhmmZ>-<sha7>`, generated by `d38541c`; no-overwrite guard refuses existing targets):

- `internal/bench/locomoconv/reports/locomoconv-main@v1-20261227T0048Z-d38541c.json` and `.md`
- `internal/bench/locomoconv/reports/locomoconv-lexical@v1-20261227T0042Z-d38541c.json` and `.md`
- `internal/bench/locomoconv/reports/locomoconv-broken@v1-20261228T1401Z-d38541c.json` and `.md`

The earlier fixed-name reports `locomoconv-{main,lexical,broken}.{json,md}` from `e9b0c63` are left untouched as superseded history; they lack the contract legend, gates, tokens/query metrics, run-id naming, and the corrected lexical-only wording. Every new report embeds the fixed legend (`protocol=retrieval-only (adapted)`, embedder, tokens/query estimate, shared-bank semantics) and explicit N/A gate statements; exact wording is in the contract legend section above.

**Host-load caveat:** the runs shared the 4-core host with other concurrent Orca workloads and memory/swap pressure. Retrieval metrics, tokens/query and gates are deterministic (identical across repeats, spread `0.0000`), but wall time, ingest t/s, latency, RSS and disk were measured under that contention and should be read as observed upper bounds, not isolated-host baselines.

### Summary across 2 repeats (mean/spread; every retrieval spread is 0.0000)

`main-hybrid`:

| Scope | Questions | R@1 | R@3 | R@10 | MRR | nDCG@10 | Five% | Short% | Long% | p50 ms | p95 ms |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| Overall | 6569 | 0.1839/0.0000 | 0.3056/0.0000 | 0.4477/0.0000 | 0.3281/0.0000 | 0.3288/0.0000 | 30.60/0.00 | 38.26/0.00 | 52.23/0.00 | 291.9/150.6 | 722.6/336.9 |
| style dialog | 1982 | 0.2605/0.0000 | 0.4199/0.0000 | 0.5776/0.0000 | 0.3938/0.0000 | 0.4237/0.0000 | 45.31/0.00 | 54.19/0.00 | 68.82/0.00 | 202.3/87.1 | 380.3/217.9 |
| style implicit | 1982 | 0.0801/0.0000 | 0.1524/0.0000 | 0.2807/0.0000 | 0.1525/0.0000 | 0.1745/0.0000 | 18.06/0.00 | 26.03/0.00 | 40.62/0.00 | 286.1/150.7 | 524.0/296.9 |
| style counterfactual | 1536 | 0.2982/0.0000 | 0.4678/0.0000 | 0.6129/0.0000 | 0.4514/0.0000 | 0.4699/0.0000 | 47.20/0.00 | 55.73/0.00 | 69.92/0.00 | 356.8/146.9 | 613.0/336.5 |
| style composed | 1069 | 0.0698/0.0000 | 0.1444/0.0000 | 0.2793/0.0000 | 0.3548/0.0000 | 0.2363/0.0000 | 2.71/0.00 | 6.27/0.00 | 17.59/0.00 | 507.7/223.6 | 1040.2/661.7 |

`lexical-only`:

| Scope | Questions | R@1 | R@3 | R@10 | MRR | nDCG@10 | Five% | Short% | Long% | p50 ms | p95 ms |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| Overall | 6569 | 0.1437/0.0000 | 0.2227/0.0000 | 0.3291/0.0000 | 0.2410/0.0000 | 0.2413/0.0000 | 22.64/0.00 | 28.16/0.00 | 38.10/0.00 | 17.5/1.5 | 46.6/1.0 |
| style dialog | 1982 | 0.2301/0.0000 | 0.3439/0.0000 | 0.4666/0.0000 | 0.3293/0.0000 | 0.3497/0.0000 | 36.88/0.00 | 44.40/0.00 | 56.05/0.00 | 12.5/1.6 | 26.9/4.0 |
| style implicit | 1982 | 0.0362/0.0000 | 0.0759/0.0000 | 0.1603/0.0000 | 0.0789/0.0000 | 0.0925/0.0000 | 9.03/0.00 | 13.93/0.00 | 24.52/0.00 | 17.4/1.9 | 35.7/2.4 |
| style counterfactual | 1536 | 0.2438/0.0000 | 0.3526/0.0000 | 0.4896/0.0000 | 0.3533/0.0000 | 0.3686/0.0000 | 36.85/0.00 | 44.01/0.00 | 54.75/0.00 | 19.6/1.1 | 39.8/3.0 |
| style composed | 1069 | 0.0388/0.0000 | 0.0838/0.0000 | 0.1565/0.0000 | 0.2164/0.0000 | 0.1336/0.0000 | 1.03/0.00 | 1.68/0.00 | 6.08/0.00 | 31.6/1.2 | 67.1/0.3 |

`broken-retrieval-disabled`:

| Scope | Questions | R@1 | R@3 | R@10 | MRR | nDCG@10 | Five% | Short% | Long% | p50 ms | p95 ms |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| Overall | 6569 | 0.0000/0.0000 | 0.0000/0.0000 | 0.0000/0.0000 | 0.0000/0.0000 | 0.0000/0.0000 | 0.00/0.00 | 0.00/0.00 | 0.00/0.00 | 0.0/0.0 | 0.9/0.8 |
| style dialog | 1982 | 0.0000/0.0000 | 0.0000/0.0000 | 0.0000/0.0000 | 0.0000/0.0000 | 0.0000/0.0000 | 0.00/0.00 | 0.00/0.00 | 0.00/0.00 | 0.0/0.0 | 1.1/1.1 |
| style implicit | 1982 | 0.0000/0.0000 | 0.0000/0.0000 | 0.0000/0.0000 | 0.0000/0.0000 | 0.0000/0.0000 | 0.00/0.00 | 0.00/0.00 | 0.00/0.00 | 0.0/0.0 | 0.9/0.8 |
| style counterfactual | 1536 | 0.0000/0.0000 | 0.0000/0.0000 | 0.0000/0.0000 | 0.0000/0.0000 | 0.0000/0.0000 | 0.00/0.00 | 0.00/0.00 | 0.00/0.00 | 0.0/0.0 | 1.1/1.0 |
| style composed | 1069 | 0.0000/0.0000 | 0.0000/0.0000 | 0.0000/0.0000 | 0.0000/0.0000 | 0.0000/0.0000 | 0.00/0.00 | 0.00/0.00 | 0.00/0.00 | 0.1/0.0 | 0.6/0.5 |

### Tokens returned per query (top-10 content, chars/4)

`main-hybrid`:

| Scope | Questions | Mean tokens | p50 tokens | p95 tokens |
| --- | --- | --- | --- | --- |
| Overall | 6569 | 399.0 | 396.0 | 542.0 |
| style dialog | 1982 | 375.3 | 376.0 | 506.0 |
| style implicit | 1982 | 389.0 | 386.0 | 524.0 |
| style counterfactual | 1536 | 417.3 | 415.0 | 557.0 |
| style composed | 1069 | 435.2 | 429.0 | 578.0 |

`lexical-only`:

| Scope | Questions | Mean tokens | p50 tokens | p95 tokens |
| --- | --- | --- | --- | --- |
| Overall | 6569 | 404.1 | 402.0 | 539.0 |
| style dialog | 1982 | 362.1 | 363.0 | 487.0 |
| style implicit | 1982 | 401.7 | 398.0 | 525.0 |
| style counterfactual | 1536 | 431.4 | 429.0 | 558.0 |
| style composed | 1069 | 447.1 | 443.0 | 576.0 |

`broken-retrieval-disabled`:

| Scope | Questions | Mean tokens | p50 tokens | p95 tokens |
| --- | --- | --- | --- | --- |
| Overall | 6569 | 0.0 | 0.0 | 0.0 |
| style dialog | 1982 | 0.0 | 0.0 | 0.0 |
| style implicit | 1982 | 0.0 | 0.0 | 0.0 |
| style counterfactual | 1536 | 0.0 | 0.0 | 0.0 |
| style composed | 1069 | 0.0 | 0.0 | 0.0 |

### Resource measurements per repeat

| System | Repeat | Runtime s | Ingest s | Ingest turns/s | Peak RSS MiB | Disk peak conv bytes | Disk sum conversations bytes |
| --- | --- | --- | --- | --- | --- | --- | --- |
| main-hybrid | 1 | 5253.96 | 2432.28 | 2.42 | 1685.56 | 7737760 | 72473848 |
| main-hybrid | 2 | 3092.85 | 1358.82 | 4.33 | 1690.56 | 7700800 | 72371232 |
| lexical-only | 1 | 181.28 | 25.06 | 234.67 | 37.62 | 6357984 | 60071040 |
| lexical-only | 2 | 154.88 | 12.08 | 486.75 | 37.39 | 6300280 | 59976256 |
| broken-retrieval-disabled | 1 | 3533.96 | 3447.08 | 1.71 | 1414.73 | 7729568 | 72621448 |
| broken-retrieval-disabled | 2 | 2344.83 | 2286.14 | 2.57 | 1592.28 | 7688560 | 72285168 |

Per-repeat `main-hybrid` overall latency was p50 367.2 / p95 891.0 ms (repeat 1) and p50 216.6 / p95 554.1 ms (repeat 2); tokens/query mean 399.0, p50 396, p95 542. Per-repeat `lexical-only`: p50 18.3 / p95 47.1 ms (repeat 1), p50 16.8 / p95 46.1 ms (repeat 2), tokens/query mean 404.1, p50 402, p95 539. Per-repeat `broken-retrieval-disabled`: p50 0.06 / p95 1.31 ms (repeat 1), p50 0.04 / p95 0.51 ms (repeat 2), tokens/query mean 0.0, p50 0, p95 0. Per-repeat search latency tables and per-conversation breakdowns are in the committed reports. Cost: USD 0 for all systems (local retrieval only; no LLM answerer or judge).

### Broken-retrieval control patch (scratch build, never committed)

Scratch copy of `d38541c` outside the repo (`git archive HEAD | tar -x -C /tmp/opencode/locomoconv-broken-fix/src`), patched only in `internal/infra/sqlite/memory_service.go`:

```diff
 func (s *Store) Search(ctx context.Context, bankID string, input memory.SearchInput) (memory.SearchResult, error) {
   empty := memory.SearchResult{Items: []memory.SearchItem{}}
+  if strings.TrimSpace(input.Query) != "" {
+    return empty, nil
+  }
```

Built with `CGO_ENABLED=0 GOMAXPROCS=2 GOPROXY=off go build -o /tmp/opencode/locomoconv-bin/openlore-broken-d38541c ./cmd/openlore` and run through the same harness with `--openlore /tmp/opencode/locomoconv-bin/openlore-broken-d38541c --model ibm-granite/granite-embedding-97m-multilingual-r2 --system broken-retrieval-disabled --repeats 2` and the run-id above. The patch exists only in the scratch tree and is never committed.

### Baseline reproduction outcome

Not reproduced; declared impossible with matching protocol for the audition systems. The pre-registered candidate is the upstream Naive RAG / all-MiniLM-L6-v2 raw-turn dense baseline (top-10: dialog .533, implicit .312, counterfactual .573, composed .266). Upstream `retrieval/run_dense.py` at the pinned commit (`1925e924...`) is a pure dense baseline using `sentence-transformers/all-MiniLM-L6-v2` that (a) ingests only turns from sessions referenced by some QA evidence, (b) formats each document as `DATE: {date}\n{speaker} said, "{text}"` (plus `blip_caption` when present), (c) ranks documents by cosine similarity top-k, and (d) computes recall@10 by substring-matching each returned document text against turn text to recover `dia_id`s (`recompute_recall_atK.py`). This audition's adapter is deliberately the anchor-LoCoMo black-box protocol: it ingests all 5,882 turns as raw turn text, uses `memory_search` top-10 mapped by `memory_read` `tags.turn_id`, and its systems are OpenLore configurations only. OpenLore's model registry at this commit supports granite fp32 and multilingual-e5-small, not all-MiniLM-L6-v2, and `main-hybrid` is FTS5+RRF hybrid rather than pure dense, so neither the model nor the ingestion/formatting/scoring protocol matches the published baseline. Adding a non-OpenLore MiniLM dense baseline or a new model would be a new system outside the pre-registered scope; per the pre-registered rule this caps the verdict at `gate-only`.

### Pre-registered rule evaluation

- **Noise floor / MDE:** max retrieval-metric spread across repeats for every system/scope is `0.0000` (< 0.02), so `MDE = max(0.02, 0.0000) = 0.02`.
- **Condition 1 (separation): PASS.** `main-hybrid` minus `lexical-only`: overall Recall@10 `0.4477 - 0.3291 = +0.1186` and overall MRR `0.3281 - 0.2410 = +0.0871`, both ≥ 0.02.
- **Condition 2 (no style regression beyond noise): PASS.** `lexical-only` never exceeds `main-hybrid` in any style on Recall@10 or MRR; the smallest `main-hybrid` margins are dialog Recall@10 `+0.1110` and dialog MRR `+0.0644` (all styles positive on both metrics).
- **Condition 3 (broken control ≈0): PASS.** overall Recall@10 `0.0000` and overall MRR `0.0000` (both ≤ 0.01); tokens/query also `0.0`.
- **Condition 4 (published baseline reproduced): FAIL.** No published baseline was reproduced with matching protocol (see above).
- **Time/cost note:** the benchmark completed at $0 with deterministic metrics, but `main-hybrid` took 8346.81 s (~2.3 h) for 2 repeats on the shared/contended host (repeat 1 5253.96 s, repeat 2 3092.85 s); `lexical-only` took 336.16 s; `broken-retrieval-disabled` took 5878.79 s (~1.6 h). Practical cost should be considered when scheduling repeated evaluation.

## Verdict

**`gate-only`.** The adapter ran end-to-end with the updated contract report fields, `main-hybrid` beats `lexical-only` by well above the measured MDE on overall Recall@10 and MRR and on every style, and the broken-retrieval control scores exactly 0, satisfying conditions 1–3. Condition 4 cannot be met because the published baseline's model and ingestion/formatting/scoring protocol cannot be reproduced with the audition systems; per the pre-registered rule, baseline reproduction being impossible while the other conditions pass caps the verdict at `gate-only`. This benchmark is useful as an internal retrieval regression gate (hybrid vs lexical separation is large and deterministic), but it is not calibrated against a published protocol baseline and cannot support an `enter` recommendation.
