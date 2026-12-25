# LoCoMo retrieval-only benchmark

External, reproducible retrieval-only benchmark that drives the **installed
`openlore` binary as an MCP stdio black box** over the LoCoMo dataset and
reports memory-retrieval quality. It is additive measurement tooling: no
engine, MCP or retrieval code is involved, and reports are committed as
immutable history.

Two scoring modes are provided:

- **v2 (`locomo-v2`, current)**: replicates the AgentMemory LoCoMo
  complete-evidence benchmark (1,531-question set, `five` / `short` / `long`
  cutoffs) and keeps the v1 per-turn ranking metrics for continuity. See the
  short [comparison article](articles/agent-memory-locomo-retrieval-comparison.md)
  (beta status, results vs the external snapshot, latency and historical log).
- **v1 (`locomo`, legacy)**: the original per-turn Recall@k / MRR / nDCG@10
  benchmark (1,536 questions). Kept reproducible; its report stays immutable.

## Dataset

- Source: [`snap-research/locomo`](https://github.com/snap-research/locomo) `data/locomo10.json` @ commit `cbfbc1dba6bc53d00625212a0f22d55ffee7c1fc`
- URL: `https://raw.githubusercontent.com/snap-research/locomo/cbfbc1dba6bc53d00625212a0f22d55ffee7c1fc/data/locomo10.json`
- SHA-256: `79fa87e90f04081343b8c8debecb80a9a6842b76a7aa537dc9fdf651ea698ff4` (2,805,274 bytes)
- License: CC BY-NC 4.0. **The dataset is never committed to this repository**;
  download it locally and the harness verifies the pinned SHA-256, failing on
  any mismatch.

Shape: 10 conversations, 272 sessions, 5,882 turns, 1,986 QA (categories:
1=multi-hop 282, 2=temporal 321, 3=open-domain 96, 4=single-hop 841,
5=adversarial 446). 1,226 turns carry image `blip_caption`.

## How to run

```sh
# 1. Build the binary under test (pure Go).
CGO_ENABLED=0 go build -o /tmp/openlore/openlore ./cmd/openlore

# 2. Prefetch the embedding model once into a cache outside the repo
#    (~390 MB fp32 default model; a new bank on a fresh DB defaults to hybrid retrieval).
OPENLORE_MODEL_CACHE=/tmp/openlore-models /tmp/openlore/openlore model pull

# 3. Download locomo10.json from the pinned URL above (outside the repo).

# 4. Download the Qwen3-0.6B tokenizer.json used for v2 token cutoffs
#    (outside the repo; tokenizer assets are never committed).
curl -L -o /tmp/qwen3-tokenizer/tokenizer.json \
  https://huggingface.co/Qwen/Qwen3-0.6B/resolve/c1899de289a04d12100db370d81485cdf75e47ca/tokenizer.json

# 5. Run v2 (a new run uses new output files; never overwrite).
OPENLORE_MODEL_CACHE=/tmp/openlore-models go run ./cmd/openlore-bench locomo-v2 \
  --openlore /tmp/openlore/openlore \
  --dataset /tmp/locomo/locomo10.json \
  --tokenizer /tmp/qwen3-tokenizer/tokenizer.json \
  --out-json internal/bench/locomo/reports/locomo-retrieval-v2.json \
  --out-md internal/bench/locomo/reports/locomo-retrieval-v2.md \
  --work-dir /tmp/openlore-locomo-work
```

The legacy v1 mode is still available as `go run ./cmd/openlore-bench locomo`
with the same flags except `--tokenizer`.

Flags (v2; v1 has the same flags without `--tokenizer`):

- `--openlore <path>`: binary path or PATH name (default `openlore`).
- `--dataset <path>`: `locomo10.json` path (required; SHA-256 verified).
- `--tokenizer <path>`: Qwen3-0.6B `tokenizer.json` path outside the repo
  (required for v2; expected revision `c1899de289a04d12100db370d81485cdf75e47ca`).
- `--out-json <path>`, `--out-md <path>`: report paths (v2 defaults
  `internal/bench/locomo/reports/locomo-retrieval-v2.{json,md}`; v1 defaults
  `internal/bench/locomo/reports/locomo-retrieval.{json,md}`).
- `--work-dir <dir>`: optional base directory for per-conversation temp SQLite
  DBs (default OS temp dir). Each conversation's temp dir is removed afterwards.
- `--model <id>`: registered embedding model id for hybrid retrieval (registry
  in `internal/modelregistry`; default leaves the fresh-bank default
  `ibm-granite/granite-embedding-97m-multilingual-r2`, fp32 `onnx/model.onnx`,
  untouched). An explicit id (for example `intfloat/multilingual-e5-small`)
  presets each fresh temp DB with `openlore bank set-embedding --db <tmp>
  --bank default --model <id>` before spawning the MCP server. Unknown ids fail
  before any run. Prefetch a non-default model once with
  `openlore model pull --model <id>`.
- `--model-file <path>`: optionally forces one of the selected descriptor's
  ONNX candidates (for example e5 qint8
  `onnx/model_qint8_avx512_vnni.onnx` with e5, or granite
  `onnx/model_quint8_avx2.onnx`); passed to the spawned `openlore` processes as
  `OPENLORE_MODEL_FILE`. Empty keeps the descriptor candidate order (granite
  fp32 `onnx/model.onnx` first). Unknown candidates fail before any run, and the
  actual ONNX file, precision, size and SHA-256 are recorded in report
  metadata (`model.onnx_file`, `model.precision`, `model.onnx_bytes`,
  `model.onnx_sha256`).
- `--lexical-only` (v2 only, preliminary diagnostic): clear each fresh
  conversation bank's embedding config before ingest/search with
  `openlore bank set-embedding --db <tmp> --bank default --clear`, so no
  embedding model is loaded; metadata records the lexical-only model/bank mode,
  `retrieval_mode=lexical-only`, `lexical_only=true` and a mode note stating it
  is a preliminary lexical-only run, not the hybrid benchmark.
- `--no-neighbors` (v2 only, ablation): omit the `turn_id` tag at ingest while
  keeping `session` (FTS5 v3 ±1 neighbor expansion is inactive); ranking maps
  returned items through the `dia_id` tag instead, never by content. Report
  metadata records `no_neighbors=true`, `ablation=no-neighbors` and a mode note
  stating it is not the normal configuration.
- `-h`, `--help`: usage.

Preflight checks the model id, dataset SHA-256, loads the tokenizer (v2) and
records its SHA-256, runs `openlore --version`, and records the version and
SHA-256 of the binary. Then, for each conversation sequentially (never in
parallel; each server loads the model unless `--lexical-only`), the harness
creates a fresh temp SQLite DB outside the repository (presetting the bank model
when `--model` is given) and spawns `openlore mcp --db <tmp> --bank default`
with the inherited environment (including `OPENLORE_MODEL_CACHE`, plus
`OPENLORE_MODEL_FILE` when `--model-file` is set), performs the MCP `initialize` / `notifications/initialized` handshake, and ingests every turn
via `memory_remember`:

- `content` = turn `text` only (`blip_caption` and `img_url` are ignored)
- `kind` = `"turn"` (turns become embedded `memory` rows; source events are
  auto-created)
- `tags` = `{turn_id: dia_id, session: "<n>", speaker, session_date}` (normal
  configuration). Under the `--no-neighbors` ablation, `turn_id` is omitted
  and `dia_id` is stored as the turn identity tag instead (see below).

Sessions are ingested in numeric order and turns in file order. Every returned
`memory_search` item id is resolved once per conversation through `memory_read`
and mapped to a turn only via `tags.turn_id` (or `tags.dia_id` in the
`--no-neighbors` ablation); content is never used as a key for ranking because
duplicate turn texts exist within a conversation.

## Queries and scoring

### v2 complete-evidence rules (AgentMemory benchmark)

The v2 mode replicates the external AgentMemory LoCoMo retrieval benchmark
(snapshot 2026-12-12):

1. **1,531-question set.** Start from the 1,540 non-adversarial questions
   (`category != 5`). Exclude the 4 questions with empty evidence and the 5
   questions with unresolved turn IDs under **strict raw evidence matching**:
   split evidence strings on `;` and whitespace and compare each raw token
   verbatim to the conversation's ingested `dia_id`s, with **no zero-pad
   canonicalization** (so `D30:05` is unresolved). The 5 unresolved raw tokens
   are `D10:19`, `D`, `D:11:26`, `D4:36`, `D30:05`. Any unresolved token
   excludes the whole question. All 9 exclusions are listed in each v2 report.
2. **One search per question.** `memory_search {query: question, limit: 100}`
   is called once per question. The returned text is the `content` field of
   each result in rank order; results are joined with newline separators (up
   to the 100 returned results).
3. **Cutoffs.** `five` = first 5 results; `short` = first 400 tokens; `long` =
   first 1,200 tokens of the newline-joined results. Token cutoffs tokenize the
   joined text with the Qwen3-0.6B tokenizer (revision
   `c1899de289a04d12100db370d81485cdf75e47ca`, no special tokens), implemented
   in pure Go from `tokenizer.json` loaded at run time from outside the repo;
   the tokenizer revision and `tokenizer.json` SHA-256 are recorded in report
   metadata. The truncated text is the decoded text of the first N tokens.
4. **Hit (complete evidence, domain-aware matching).** After whitespace
   normalization (collapse whitespace runs to one ASCII space and trim both
   ends), the returned text must contain **every cited evidence turn in full**.
   The cited evidence turns are the full `text` of the cited turns in the same
   conversation; identical turn texts can satisfy multiple citations. There is
   no LLM answerer or judge.
5. **Ranking continuity.** The same response's top 10 also feeds the v1
   per-turn ranking metrics on the v1-compatible 1,536-question set (canonical
   resolution, same as v1). The 5 unresolved-evidence questions are still
   queried for this section; the 4 empty-evidence questions are never queried.

### v1 ranking metrics (legacy `locomo`)

For each QA with `category != 5`:

1. Evidence strings are normalized: split on `;` and whitespace,
   canonicalize `^D(\d+):(\d+)$` to `D<int>:<int>` (so `D30:05` -> `D30:5`),
   resolve against the conversation's ingested `dia_id`s.
2. If no token resolves, the question is excluded from metrics and listed in
   the report (4 category-3 questions have `evidence: []`). Questions with
   some unresolved tokens are still scored on their resolved tokens, and the
   unresolved tokens/questions are listed (4 questions keep 1 unresolved token
   each: raw `D10:19`, `D`, `D:11:26`, `D4:36`).
3. `memory_search {query: question, limit: 10}` is called (v2 uses the top 10
   of its `limit: 100` response); the expected refs are the resolved
   `dia_id`s; returned identities are the `tags.turn_id` values in rank order,
   deduplicating repeated turn ids keeping first.

Ranking metrics reuse `internal/evals.ComputeRanking` (top-10):

- **Recall@k** (k = 1, 3, 10): fraction of expected evidence refs matched
  within the first k returned items.
- **MRR**: 1 / rank of the first returned item matching any expected ref
  (0 when none match).
- **nDCG@10**: binary gains over the top 10; a returned item gains 1 when it
  newly matches at least one not-yet-matched expected ref, divided by the
  ideal ordering of `min(expected refs, 10)` relevant items.

Aggregates are means over scored questions: overall, by category (1-4 with
names), and by conversation. `memory_search` latency is reported in
milliseconds as mean and nearest-rank p50/p95 (same percentile definition as
`evals.PercentileNearestRank`); latency includes only the search call and is
host/load dependent.

## Outputs

- v1 JSON + Markdown render the same data: metadata (`generated_at` UTC;
  dataset name/url/commit/sha256/bytes; `openlore_version`;
  `openlore_binary_sha256`; model `ibm-granite/granite-embedding-97m-multilingual-r2`
  (or the run's selected model) with hybrid
  default bank mode; `top_k=10`, `limit=10`; excluded categories; counts;
  `runtime_seconds`; host `goos`/`goarch`), `overall`, `by_category` (1-4),
  `by_conversation`, latency stats, `excluded_questions`, `unresolved_evidence`.
- v2 JSON + Markdown add `schema_version: 2`, metadata with the v2 rules,
  tokenizer identity, `retrieval_mode` (`hybrid` or `lexical-only`) and
  `lexical_only` flag, `complete_evidence` (overall and by category for the
  three cutoffs with hits, questions and percentages), `ranking` (the
  v1-compatible metrics), `latency`, the 9 exclusions (`excluded_questions`
  for empty evidence and `unresolved_evidence` for strict raw-token failures),
  and `external_snapshot` (the published external comparison snapshot,
  clearly labelled as external and not re-run by the harness).
- Model metadata records the selected model id and bank mode, plus (when the
  model is present in the cache) the descriptor revision, selected ONNX file,
  ONNX SHA-256 and bytes, total model cache directory bytes, and embedding
  dims. `metadata.resources` records the peak RSS MiB of the spawned
  `openlore mcp` process (max `VmHWM` sampled from `/proc/<pid>/status` before
  shutdown, max across conversations), total ingest wall time and ingest
  turns/s. Both sections are additive; historical reports are unchanged.
  Lexical-only reports also record the lexical-only model/bank mode and a
  preliminary-mode note stating it is not the hybrid benchmark.
- The Markdown reports are meant to be read alongside this README.

## Comparison with AgentMemory (external published snapshot)

The v2 rules replicate the 2026-12-12 AgentMemory LoCoMo retrieval benchmark:

- Article: <https://www.agent-memory.dev/research/locomo-retrieval> (Rohit
  Ghumare, 2026-12-12)
- Run record: <https://www.agent-memory.dev/comparison-runs.json> (revision
  `b1bf403b4a255fe4e617e3639e28fa17106edd61`, fetched SHA-256
  `910b5cf12a143dceca802b1c85fc888006e6441c9047c2f0a316ae1ee0342519`)
- Overlap counts: <https://www.agent-memory.dev/locomo-overlap-2026-12-12.json>
  (fetched SHA-256 `8f34eeeed7645ee7fc39de7eddc4e706380100564998f6f67b9970128af51977`)

Every external count in the table below was re-verified against the fetched run
record before publishing; external rows are **published snapshot values, not
re-run by us**. The OpenLore row is from our v2 report. The per-category table,
latency and caveats are summarized in the
[comparison article](articles/agent-memory-locomo-retrieval-comparison.md); full
tables are in [`reports/locomo-retrieval-v2.md`](reports/locomo-retrieval-v2.md).

| System | Source | 1,200 tokens | 400 tokens | 5 results |
| --- | --- | --- | --- | --- |
| OpenLore | this repo (v2) | 877 (57.28%) | 662 (43.24%) | 457 (29.85%) |
| Engram (v3.9.0) | this repo ([Engram adapter run](reports/locomo-retrieval-engram-v2.md), external system) | 792 (51.73%) | 736 (48.07%) | 613 (40.04%) |
| Mem0 | external snapshot | 1,081 (70.61%) | 914 (59.70%) | 822 (53.69%) |
| LangGraph InMemoryStore | external snapshot | 1,055 (68.91%) | 833 (54.41%) | 671 (43.83%) |
| Supermemory | external snapshot | 1,035 (67.60%) | 850 (55.52%) | 680 (44.42%) |
| Hindsight | external snapshot | 952 (62.18%) | 555 (36.25%) | 350 (22.86%) |
| SQLite FTS5 (keyword baseline) | external snapshot | 939 (61.33%) | 768 (50.16%) | 655 (42.78%) |

All figures are out of the same 1,531-question set.

System definitions from the run record: `LangGraph InMemoryStore` = LangGraph InMemoryStore
(`langgraph-checkpoint 4.3.2`), one item per turn or passage, BGE cosine search within one namespace at a
time. `SQLite FTS5 (keyword baseline)` = SQLite FTS5 full-text baseline (Porter stemming, OR query, rank
then row ID).

The committed immutable [`reports/locomo-retrieval-v2.{json,md}`](reports/locomo-retrieval-v2.md) still
contains the complete external snapshot, including the AgentMemory (hybrid) row (1,111 / 917 / 770); the
presentation table above omits that row by explicit owner presentation choice, and the report is unmodified.

## Report history policy

Committed reports are **immutable dated snapshots**: never overwrite or
regenerate an existing report file. They keep the generated metadata and
footer link paths recorded when they were produced (for example
`bench/locomo/...` before the move into `internal/bench/locomo/`); do not edit
existing reports to rewrite those paths. A new run always writes new files (for
example `locomo-retrieval-v3.{json,md}`) and appends a dated row to the Runs
table and to the comparison article's historical improvement log, so results
over time stay comparable and auditable. Future improvements append dated
rows/results; past numbers are not rewritten. Reports and runs record the
binary SHA-256 and dataset SHA-256.

## Runs

| Report | Date (UTC) | OpenLore version / binary sha256 | Complete evidence five / short / long (out of 1,531) | R@1 | R@3 | R@10 | MRR | nDCG@10 |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| [`locomo-retrieval-v1.json`](reports/locomo-retrieval-v1.json) / [`.md`](reports/locomo-retrieval-v1.md) | 2026-12-22 | `openlore dev` / `87e3e13858bc5da7aedab61deb8210eed0e446c0207046d4f4fd91f13fd07a1c` | — (v1 rules, 1,536 questions) | 0.1340 | 0.2606 | 0.4241 | 0.2399 | 0.2737 |
| [`locomo-retrieval-v2.json`](reports/locomo-retrieval-v2.json) / [`.md`](reports/locomo-retrieval-v2.md) | 2026-12-22 | `openlore dev` / `0b75c8d69608bc4263128af903234d55115d4287f71f9c3b6eac0d1f87396df8` | 457 (29.85%) / 662 (43.24%) / 877 (57.28%) | 0.1340 | 0.2606 | 0.4241 | 0.2399 | 0.2737 |
| [`locomo-retrieval-v3-no-neighbors.json`](reports/locomo-retrieval-v3-no-neighbors.json) / [`.md`](reports/locomo-retrieval-v3-no-neighbors.md) | 2026-12-23 | `openlore dev` / `e82bcc82b3327f22e03851cf7237c2582c8ab8c5988c6f511952bec1a84bd576` (v3, `--no-neighbors` ablation; parallel run caveat) | 451 (29.46%) / 676 (44.15%) / 917 (59.90%) | 0.1347 | 0.2536 | 0.4339 | 0.2405 | 0.2764 |
| [`locomo-retrieval-engram-v2.json`](reports/locomo-retrieval-engram-v2.json) / [`.md`](reports/locomo-retrieval-engram-v2.md) | 2026-12-23 | Engram `v3.9.0` / `fa02585f0b173d6d0670ee436cc37cd1d439dca647bc369e236a25276fe1cdc3` (external adapter) | 613 (40.04%) / 736 (48.07%) / 792 (51.73%) | 0.2524 | 0.3814 | 0.5061 | 0.3650 | 0.3841 |
| [`locomo-retrieval-v2-ab-baseline.json`](reports/locomo-retrieval-v2-ab-baseline.json) / [`.md`](reports/locomo-retrieval-v2-ab-baseline.md) | 2026-12-24 | `v2 base` (A/B baseline) / `0b75c8d69608bc4263128af903234d55115d4287f71f9c3b6eac0d1f87396df8` | 457 (29.85%) / 662 (43.24%) / 877 (57.28%) | 0.1340 | 0.2606 | 0.4241 | 0.2399 | 0.2737 |
| [`locomo-retrieval-v2-ab-a.json`](reports/locomo-retrieval-v2-ab-a.json) / [`.md`](reports/locomo-retrieval-v2-ab-a.md) | 2026-12-24 | `v2+A` (full-query reservation) / `ad510b6a0f31cc36f2a27d88997a18198e2899e3888c1728ff2dec74dc586036` | 457 (29.85%) / 662 (43.24%) / 877 (57.28%) | 0.1340 | 0.2606 | 0.4241 | 0.2399 | 0.2737 |
| [`locomo-retrieval-v2-ab-b.json`](reports/locomo-retrieval-v2-ab-b.json) / [`.md`](reports/locomo-retrieval-v2-ab-b.md) | 2026-12-24 | `v2 base` + frozen keyword queries (B) / `0b75c8d69608bc4263128af903234d55115d4287f71f9c3b6eac0d1f87396df8` | 338 (22.08%) / 553 (36.12%) / 819 (53.49%) | 0.1039 | 0.1921 | 0.3249 | 0.1861 | 0.2096 |
| [`locomo-retrieval-v2-ab-ab.json`](reports/locomo-retrieval-v2-ab-ab.json) / [`.md`](reports/locomo-retrieval-v2-ab-ab.md) | 2026-12-24 | `v2+A` + frozen keyword queries (A+B) / `ad510b6a0f31cc36f2a27d88997a18198e2899e3888c1728ff2dec74dc586036` | 338 (22.08%) / 553 (36.12%) / 819 (53.49%) | 0.1046 | 0.1927 | 0.3249 | 0.1867 | 0.2100 |

Lexical-only preliminary A/B runs use `--lexical-only` (no embedding model
loaded) and are a separate diagnostic mode; they are listed in their own table
in the [lexical-only A/B eval](#lexical-only-ab-eval-preliminary-diagnostic)
and [query-writer comparison](#query-writer-model-comparison-upstage-solar-mini-vs-kilo-auto-lexical-only-preliminary)
sections below and are not mixed with the hybrid rows above.
| [`locomo-retrieval-v2-embedding-e5-small.json`](reports/locomo-retrieval-v2-embedding-e5-small.json) / [`.md`](reports/locomo-retrieval-v2-embedding-e5-small.md) | 2026-12-24 | `openlore dev` / `002ce9b25d366dfe5087e7b6dff66d08fab47aaebd4b0e4b1660eff72e4aab2c` | 457 (29.85%) / 662 (43.24%) / 877 (57.28%) | 0.1340 | 0.2606 | 0.4241 | 0.2399 | 0.2737 |
| [`locomo-retrieval-v2-embedding-granite-97m-r2.json`](reports/locomo-retrieval-v2-embedding-granite-97m-r2.json) / [`.md`](reports/locomo-retrieval-v2-embedding-granite-97m-r2.md) | 2026-12-24 | `openlore dev` / `002ce9b25d366dfe5087e7b6dff66d08fab47aaebd4b0e4b1660eff72e4aab2c` | 539 (35.21%) / 717 (46.83%) / 911 (59.50%) | 0.1837 | 0.3140 | 0.4807 | 0.2994 | 0.3300 |
| [`locomo-retrieval-v3-embedding-e5-small.json`](reports/locomo-retrieval-v3-embedding-e5-small.json) / [`.md`](reports/locomo-retrieval-v3-embedding-e5-small.md) | 2026-12-24 | `openlore dev` / `98b95c2ef6a4f3f9b9ce72e1132c4ab6bc005a4ca0d3d3349e285705b1fecdd8` (v3 scratch build) | 567 (37.03%) / 767 (50.10%) / 1021 (66.69%) | 0.1347 | 0.3117 | 0.5114 | 0.2702 | 0.3166 |
| [`locomo-retrieval-v3-embedding-granite-97m-r2.json`](reports/locomo-retrieval-v3-embedding-granite-97m-r2.json) / [`.md`](reports/locomo-retrieval-v3-embedding-granite-97m-r2.md) | 2026-12-24 | `openlore dev` / `98b95c2ef6a4f3f9b9ce72e1132c4ab6bc005a4ca0d3d3349e285705b1fecdd8` (v3 scratch build) | 632 (41.28%) / 825 (53.89%) / 1055 (68.91%) | 0.1782 | 0.3716 | 0.5567 | 0.3242 | 0.3655 |
| [`locomo-retrieval-v2-embedding-e5-small-qint8.json`](reports/locomo-retrieval-v2-embedding-e5-small-qint8.json) / [`.md`](reports/locomo-retrieval-v2-embedding-e5-small-qint8.md) | 2026-12-25 | `openlore dev` / `9add04302cc9b399e452b61b2fc01675175fa8ce0e6cd3e5b4c950833933550e` (forced qint8 candidate) | 474 (30.96%) / 672 (43.89%) / 882 (57.61%) | 0.1458 | 0.2783 | 0.4283 | 0.2527 | 0.2846 |
| [`locomo-retrieval-v2-embedding-granite-97m-r2-fp32.json`](reports/locomo-retrieval-v2-embedding-granite-97m-r2-fp32.json) / [`.md`](reports/locomo-retrieval-v2-embedding-granite-97m-r2-fp32.md) | 2026-12-25 | `openlore dev` / `c85f134bb9b138d053a0746a4bea6ddb22923110994c37e4d7354f537bc7e1ff` (forced fp32 candidate; concrete-shape fallback) | 538 (35.14%) / 723 (47.22%) / 907 (59.24%) | 0.1857 | 0.3204 | 0.4840 | 0.3000 | 0.3324 |

v1 baseline details: 10 conversations, 5,882 turns ingested, 1,536/1,540
questions scored (4 excluded), 4 unresolved evidence tokens; runtime 1258.82 s
on linux/amd64 with `GOMAXPROCS=2`; `memory_search` latency mean 108.652 ms,
p50 105.651 ms, p95 145.336 ms.

v2 details: 10 conversations, 5,882 turns ingested, 1,531/1,540 complete-evidence questions scored (9 excluded: 4 empty evidence, 5 unresolved raw tokens), 1,536 ranking questions scored; runtime 2460.06 s on linux/amd64 with `GOMAXPROCS=2`; `memory_search` latency mean 248.725 ms, p50 177.111 ms, p95 604.586 ms; exact Qwen3-0.6B tokenizer (`tokenizer.json` sha256 `aeb13307a71acd8fe81861d94ad54ab689df773318809eed3cbe794b4492dae4`); complete evidence overall five 457 (29.85%), short 662 (43.24%), long 877 (57.28%); ranking metrics match the v1 baseline exactly.

## Embedding comparison runs

Retrieval-only comparison of `intfloat/multilingual-e5-small` (then the
default) against `ibm-granite/granite-embedding-97m-multilingual-r2` on LoCoMo
v2 and LoCoMo v3 (scratch build from `b4213d1` with the model-selection
commits), which decide the verdict; the Spanish v1.1 evals are reported as
regression/invariants only (synthetic-heavy, small case counts, lexically
dominated by FTS5-only B). Full artifacts, resources, quality tables, the
throughput-inversion microbenchmark and ONNX op evidence, caveats and
recommendation: [`reports/embedding-granite-97m-vs-e5-small.md`](reports/embedding-granite-97m-vs-e5-small.md)
(+ [JSON](reports/embedding-granite-97m-vs-e5-small.json)). **Final owner
decision (2026-12-25): default = granite fp32** (`onnx/model.onnx` first
candidate, dim 384).

- The e5 controls reproduce the committed baselines exactly: v2 457/662/877
  and v3 567/767/1021 (plus matching ranking metrics and counts).
- Granite wins on both decision benchmarks on the original artifacts: LoCoMo
  complete-evidence hits (v2 539/717/911, v3 632/825/1055) and every ranking
  metric improve.
- Equal-precision follow-up (106-B2, LoCoMo v2, same harness, new reports):
  e5 qint8 474/672/882 (R@1 .1458) vs e5 fp32 457/662/877 (.1340), RSS
  827.10 vs 2134.87 MiB, p50 220.1 vs 108.7 ms, runtime 2955 vs 1361 s;
  granite fp32 538/723/907 (.1857) vs granite qint8 539/717/911 (.1837),
  RSS 1662.01 vs 736.98 MiB, p50 132.3 vs 449.5 ms, runtime 1898 vs 6394 s.
  Quality is near parity across quantization; quantized GoMLX execution is
  ~2–3.4x slower for ~2.3–2.6x lower RSS and ~4x smaller ONNX. At equal fp32
  granite is only ~1.39x slower (p50 1.22x) than e5 with better quality,
  1.28x lower RSS and 1.21x smaller ONNX; at equal qint8 granite is ~2.16x
  slower with 1.12x lower RSS. The earlier 4.3–5.4x / 2.9x figures compared
  e5 fp32 with granite qint8 and mixed precision.
- Granite fp32 needs hugot's GoMLX concrete-shape fallback (dynamic-axes
  broadcast compile failure) and its fallback notice originally went to
  stdout; `6c1796e` keeps `openlore mcp` stdout JSON-RPC-only.
- Final owner decision (2026-12-25): default is **granite fp32**
  (`ibm-granite/granite-embedding-97m-multilingual-r2`, `onnx/model.onnx`,
  dim 384). Four-corner LoCoMo v2 matrix: e5 fp32 457/662/877 (.1340), e5 qint8
  474/672/882 (.1458), granite fp32 538/723/907 (.1857), granite qint8
  539/717/911 (.1837); granite fp32 beats e5 fp32 in quality with 1.28x less
  peak RSS (1662 vs 2135 MiB) and 1.22x higher search p50 (132.3 vs 108.7 ms),
  and measured granite fp32 uses the concrete-shape fallback path. Alternatives
  remain selectable via `--model`/`--model-file`: e5 fp32
  (`intfloat/multilingual-e5-small`, `onnx/model.onnx`), e5 qint8
  (`onnx/model_qint8_avx512_vnni.onnx` via `--model-file`), granite qint8
  (`onnx/model_quint8_avx2.onnx` via `--model-file`). The prior 106-B3 e5 qint8
  default and item 107 e5 qint8 work are cancelled.
- Existing e5 banks (`intfloat/multilingual-e5-small`, dim 384) still load
  unchanged because the guard matches model id and dim, but their stored
  vectors are in e5 space while new queries embed in granite space (retrieval
  quality degrades). Re-embed with `openlore bank set-embedding --db <path>
  --bank <name>` (new default) or opt out with `--clear`; no automatic
  migration or DB rewrite.

## v3 no-neighbors ablation (hybrid, parallel-run caveat)

The `--no-neighbors` ablation omits the `turn_id` tag at ingest (keeping
`session`, `speaker`, `session_date`) so FTS5 v3 ±1 neighbor expansion is
inactive; to keep the v1-compatible per-turn ranking rule unchanged, the turn
identity is stored in a separate `dia_id` tag (used only by the harness to map
returned items via `memory_read`, never by content). Retrieval otherwise uses
the same default hybrid e5-small bank, fresh per-conversation DB, rules,
`top_k=10`, `limit=100` and exact Qwen3-0.6B tokenizer as v2/v3. Report:
[`reports/locomo-retrieval-v3-no-neighbors.json`](reports/locomo-retrieval-v3-no-neighbors.json)
/ [`.md`](reports/locomo-retrieval-v3-no-neighbors.md)
(`openlore` v3 binary sha256 `e82bcc82b3327f22e03851cf7237c2582c8ab8c5988c6f511952bec1a84bd576`,
engine commit `b4213d1527c238fd60a59016b2299f0a2ffbfeb6`; harness binary sha256
`2b1a8432263a1fe4aec980c6d952a60c73b8ab5d73ed33891da9984c84f54ec9`, commit
`2bb69b3`; dataset sha256
`79fa87e90f04081343b8c8debecb80a9a6842b76a7aa537dc9fdf651ea698ff4`;
generated 2026-12-23T17:08:02Z).

> **Concurrency caveat:** this run executed in parallel with the LongMemEval
> v3 no-neighbors run on the same 2-core host (both `GOMAXPROCS=2`), while
> LongMemEval was active. Complete-evidence and ranking scores are valid
> deterministic retrieval metrics; **runtime and latency are contaminated by
> CPU contention and must not be used for latency claims**. The run's reported
> runtime was 2267.42 s (mean latency 194.478 ms, p50 187.366 ms, p95 266.918
> ms) under that contention.

Comparison (same 1,531-question complete-evidence set and 1,536-question
ranking set; v3-with-neighbors numbers are from the HOLD branch
`openlore-fts5-v3` committed report `locomo-retrieval-v3`, commit `b4213d1`,
included here as reference only — that report is not present in this branch):

| Run | Mode | five | short | long | R@1 | R@3 | R@10 | MRR | nDCG@10 |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| v2 (`locomo-retrieval-v2`) | hybrid, normal | 457 (29.85%) | 662 (43.24%) | 877 (57.28%) | 0.1340 | 0.2606 | 0.4241 | 0.2399 | 0.2737 |
| v3 (`locomo-retrieval-v3`, HOLD reference) | hybrid, normal | 567 (37.03%) | 767 (50.10%) | 1021 (66.69%) | 0.1347 | 0.3117 | 0.5114 | 0.2702 | 0.3166 |
| v3 no-neighbors (this branch) | hybrid, `turn_id` omitted | 451 (29.46%) | 676 (44.15%) | 917 (59.90%) | 0.1347 | 0.2536 | 0.4339 | 0.2405 | 0.2764 |
| v3 no-neighbors − v3 normal | — | −116 (−7.58 pp) | −91 (−5.94 pp) | −104 (−6.79 pp) | 0 | −0.0581 | −0.0776 | −0.0297 | −0.0402 |
| v3 no-neighbors − v2 normal | — | −6 (−0.39 pp) | +14 (+0.91 pp) | +40 (+2.61 pp) | +0.0006 | −0.0070 | +0.0098 | +0.0006 | +0.0027 |

By-category complete evidence for v3 no-neighbors (five / short / long):
multi-hop 5 / 17 / 49, temporal 121 / 177 / 226, open-domain 11 / 13 / 21,
single-hop 314 / 469 / 621. Reading: disabling ±1 neighbors drops v3 complete
evidence well below v3 with neighbors and below v2 on `five` (but above v2 on
`short`/`long`); ranking also drops vs v3 on R@3/R@10/MRR/nDCG@10, consistent
with neighbor turns no longer displacing expected turns, while v2/v3 no-neighbors
differences remain small. Treat latency/runtime as contaminated by the
parallel run (see caveat above).

## A/B eval: full-query reservation (A) and keyword queries (B)

Two ideas from Engram v3.9.0 were evaluated on the LoCoMo v2 protocol with a
2x2 design: **A** reserves the first `floor(limit/2)` slots of `memory_search`
(50 of `limit: 100`) for lexical full-query matches (FTS5 `AND` over the same
tokens as the default `OR` query) ordered by the current v2 ranking (hybrid RRF
or lexical BM25), with the remainder in the same ranking order; default `OR`
matching and the schema are unchanged (no `match_mode` flag, no stemming). **B**
is the updated `memory_search` tool description asking agents for 2-3
distinctive keywords in the language of the memories, with partial-result
guidance (mirrored in `README.md` and `skills/openlore/SKILL.md`). The 2x2
runs are: baseline (v2 base + raw question), A (v2+A + raw question), B (v2
base + frozen query-writer keywords), A+B (v2+A + frozen query-writer
keywords).

Frozen queries are in
[`testdata/locomo-v2-ab-queries.json`](testdata/locomo-v2-ab-queries.json)
(sha256 `092364f98d9ba03c349ced5f7f194f9668ef26aa2652f38c235d804fb22aeca5`,
1,540 non-adversarial entries, 0 fallbacks, `question_sha256` per entry and no
raw question text). They were generated by `kilo run` 7.4.20 with the single
model `kilo/kilo-auto/free` (prompt sha256
`6b9809e43961bb858a540cdd1845ad105d2f22d1b41533dbd4e9ad44333bfb2a`,
generated 2026-12-24T02:44:44Z). Model selection note: `gemma-4-31b-it:free`
was rate-limited upstream before generation; `kilo/*:free` models failed
gateway auth without a valid Kilo key; with the owner-provided Kilo key,
`kilo/kilo-auto/free` completed the same 30-question probe batch in 13.16 s
(30/30 valid) vs 58.25 s for `openrouter/z-ai/glm-5.3:free`, so all 1,540
queries were regenerated from scratch with `kilo/kilo-auto/free` and the
discarded openrouter partial checkpoint (900 entries) was not used. The key
was passed only as a process environment variable and is not in the repo or
logs.

Baseline and B use the v2 base engine binary (sha256
`0b75c8d69608bc4263128af903234d55115d4287f71f9c3b6eac0d1f87396df8`, identical
to the committed v2 report; baseline reproduces its CE/ranking exactly). A and
A+B use the fresh v2+A binary (sha256
`ad510b6a0f31cc36f2a27d88997a18198e2899e3888c1728ff2dec74dc586036`). All four
runs used the same fresh harness binary (sha256
`d9540cfb9ae3cc0f02f810c5dc9762e6d368ee5cb352f5a89e8f8fd6cee07c40`) and ran
sequentially on the same host (`GOMAXPROCS=2`).

| Run | Engine | Query input | five / short / long (out of 1,531) | R@1 | R@3 | R@10 | MRR | nDCG@10 | Runtime | Search p50 / p95 (mean) ms |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| baseline | v2 base | raw question | 457 (29.85%) / 662 (43.24%) / 877 (57.28%) | 0.1340 | 0.2606 | 0.4241 | 0.2399 | 0.2737 | 1179.89 s | 99.021 / 134.054 (101.352) |
| A | v2+A | raw question | 457 (29.85%) / 662 (43.24%) / 877 (57.28%) | 0.1340 | 0.2606 | 0.4241 | 0.2399 | 0.2737 | 1177.00 s | 99.242 / 133.814 (100.950) |
| B | v2 base | frozen keyword JSON | 338 (22.08%) / 553 (36.12%) / 819 (53.49%) | 0.1039 | 0.1921 | 0.3249 | 0.1861 | 0.2096 | 1154.63 s | 59.025 / 92.314 (66.541) |
| A+B | v2+A | frozen keyword JSON | 338 (22.08%) / 553 (36.12%) / 819 (53.49%) | 0.1046 | 0.1927 | 0.3249 | 0.1867 | 0.2100 | 1116.42 s | 58.986 / 75.569 (61.359) |

Deltas and reading: **A** is identical to baseline on raw questions (0 CE and
0 ranking delta), consistent with natural-language questions rarely matching
every query token under FTS5 `AND`. **B** drops CE by −119 / −109 / −58 hits
and ranking by −0.0301 R@1 / −0.0992 R@10 / −0.0538 MRR vs baseline; the long
CE loss is concentrated in single-hop (602→552) and temporal (218→213), with
multi-hop 37→34 and open-domain 20→20. **A+B** changes no CE hits vs B and
adds only +0.0007 R@1, +0.0007 R@3, 0 R@10, +0.0006 MRR, +0.0005 nDCG@10;
it remains far below baseline (CE −119 / −109 / −58). Neither A nor B improves
the LoCoMo v2 complete-evidence protocol; B's shorter keyword queries hurt
coverage here, and A's reservation only slightly reorders the keyword-query
ranking. Latency numbers are host/load dependent and lower for B because
shorter queries run faster; they are not a quality claim. The reports
(`locomo-retrieval-v2-ab-{baseline,a,b,ab}.{json,md}`) carry full metadata,
per-category tables, exclusions and caveats; the frozen JSON is used only by
the B and A+B runs. No protocol, tokenizer, evidence or ranking-rule tuning
was applied. Existing v2/Engram/v3 reports remain immutable.

## Lexical-only A/B eval (preliminary diagnostic)

This is the lexical counterpart to the hybrid A/B eval above: each conversation's
fresh bank has its embedding config cleared before ingest/search with
`openlore bank set-embedding --db <tmp> --bank default --clear`, and no
embedding model is loaded. It uses the same 10 conversations, 1,531-question
complete-evidence set, 1,536-question ranking set, 9 exclusions, exact
Qwen3-0.6B tokenizer, `top_k=10`, `limit=100` and frozen query-writer JSON
(`testdata/locomo-v2-ab-queries.json`, sha256
`092364f98d9ba03c349ced5f7f194f9668ef26aa2652f38c235d804fb22aeca5`, 1,540
entries, model `kilo/kilo-auto/free`) as the hybrid runs. The 2x2 arms are:
baseline-L (v2 base + raw question), A-L (v2+A + raw question), B-L (v2 base
+ frozen keywords), and A+B-L (v2+A + frozen keywords).

Every lexical-only report records `retrieval_mode: lexical-only`,
`lexical_only: true`, model `none (lexical-only; no embedding model loaded)`,
bank mode `lexical-only (fresh bank embedding config cleared via openlore bank
set-embedding --clear before ingest)`, and the mode note `preliminary
lexical-only run: no embedding model loaded; each fresh conversation bank
cleared with ...; not the hybrid benchmark`. Baseline-L/B-L used the v2 base
binary (`0b75c8d69608bc4263128af903234d55115d4287f71f9c3b6eac0d1f87396df8`);
A-L/A+B-L used the v2+A binary
(`ad510b6a0f31cc36f2a27d88997a18198e2899e3888c1728ff2dec74dc586036`); all four
used the fresh harness binary
(`3b804bf9ec897ff67fb8b2ee917bb2daf6bdd9b00c4bfeb4155250d065954dd3`) and ran
sequentially on the same host (`GOMAXPROCS=2`).

| Run | Engine | Query input | five / short / long (out of 1,531) | R@1 | R@3 | R@10 | MRR | nDCG@10 | Runtime | Search p50 / p95 (mean) ms |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| baseline-L | v2 base | raw question | 598 (39.06%) / 732 (47.81%) / 857 (55.98%) | 0.2292 | 0.3698 | 0.4948 | 0.3458 | 0.3674 | 21.87 s | 5.195 / 8.228 (5.351) |
| A-L | v2+A | raw question | 598 (39.06%) / 732 (47.81%) / 857 (55.98%) | 0.2292 | 0.3698 | 0.4948 | 0.3458 | 0.3674 | 30.57 s | 6.235 / 11.402 (6.688) |
| B-L | v2 base | frozen keyword JSON | 611 (39.91%) / 734 (47.94%) / 827 (54.02%) | 0.2339 | 0.3765 | 0.5073 | 0.3572 | 0.3783 | 21.30 s | 2.200 / 4.483 (2.424) |
| A+B-L | v2+A | frozen keyword JSON | 611 (39.91%) / 734 (47.94%) / 827 (54.02%) | 0.2339 | 0.3765 | 0.5071 | 0.3571 | 0.3782 | 23.08 s | 2.957 / 5.973 (3.211) |

Reports: `locomo-retrieval-v2-lexical-ab-{baseline,a,b,ab}.{json,md}` in
[`reports/`](reports/). Deltas and reading (compare within lexical-only mode
only; do not mix these numbers with the hybrid table above): **A-L** is
identical to baseline-L on raw questions (0 CE and 0 ranking delta), like
hybrid A, consistent with natural-language questions rarely matching every
query token under FTS5 `AND`. **B-L** raises five by +13 (+0.85 pp), short by
+2 (+0.13 pp), and ranking by +0.0047 R@1 / +0.0067 R@3 / +0.0125 R@10 /
+0.0114 MRR / +0.0109 nDCG@10, but lowers long CE by −30 (−1.96 pp). By
category, B-L's five/short gains come from temporal (153→180 / 189→200),
open-domain (9→17 / 16→18) and multi-hop (9→12 / 18→25), while single-hop
drops (427→402 / 509→491); the long CE loss is mostly single-hop (588→551,
−37), partially offset by temporal +5 (213→218) and multi-hop +4 (35→39),
with open-domain −2 (21→19). **A+B-L** changes no CE hits vs B-L and changes
ranking only by −0.0002 R@10, −0.0001 MRR, −0.0001 nDCG@10. So in lexical-only
mode B helps five/short/ranking but hurts long complete-evidence coverage, A
is a no-op on raw questions, and A+B is essentially B. This is a preliminary
diagnostic, not the normal/hybrid configuration; latency numbers are host/load
dependent and lower for B because shorter queries run faster. Existing
v2/Engram/v3 and hybrid A/B reports remain immutable.

## Query-writer model comparison: upstage solar mini vs kilo-auto (lexical-only, preliminary)

This is a separate lexical-only query-writer comparison using the same
`--lexical-only` mode, binaries, 10 conversations, 1,531-question
complete-evidence set, 1,536-question ranking set, 9 exclusions, exact
Qwen3-0.6B tokenizer, `top_k=10`, `limit=100` and 2x2 arms as the lexical-only
A/B eval above. It differs only in the frozen query-writer model: the previous
runs used `testdata/locomo-v2-ab-queries.json` (sha256
`092364f98d9ba03c349ced5f7f194f9668ef26aa2652f38c235d804fb22aeca5`, model
`kilo/kilo-auto/free`), while these runs use the new
[`testdata/locomo-v2-ab-queries-upstage-solar-mini-4-5-free.json`](testdata/locomo-v2-ab-queries-upstage-solar-mini-4-5-free.json)
(sha256 `1ae68c1c3f999f5e537a19bd88bc82b7eda4e231604fea345f3a1b120289b328`,
1,540 entries, 0 fallbacks, model `kilo/upstage/solar-mini-4-5-free`, generated
2026-12-24T18:25:38Z, same prompt template sha256
`6b9809e43961bb858a540cdd1845ad105d2f22d1b41533dbd4e9ad44333bfb2a`). The new
file has exactly the same 1,540 `(sample_id, qa_index, question_sha256)` keys
in the same order as the previous file (no missing, duplicate or changed
entries); the previous file was not touched. Model selection came from a fixed
30-question probe (`conv-26:0..29`, batch 30): `kilo/upstage/solar-mini-4-5-free`
was the fastest successful concrete model (9.00 s total, 30/30 valid, 0
retries, high quality: preserves names, dates/numbers, proper nouns and quoted
phrase, no invented facts, max 5 words) and beat the `kilo/kilo-auto/free`
reference on retention (auto dropped `4 years` and part of the quoted title);
models that leaked `counseling` into conv-26:13 and slow/timeout models were
rejected. The Kilo key was passed only as a process environment variable and is
not in the repo or logs.

Baseline-L/B-L used the v2 base binary
(`0b75c8d69608bc4263128af903234d55115d4287f71f9c3b6eac0d1f87396df8`);
A-L/A+B-L used the v2+A binary
(`ad510b6a0f31cc36f2a27d88997a18198e2899e3888c1728ff2dec74dc586036`); all four
used the existing harness binary
(`3b804bf9ec897ff67fb8b2ee917bb2daf6bdd9b00c4bfeb4155250d065954dd3`, no
rebuild) and ran sequentially on the same host (`GOMAXPROCS=2`). Every report
records `retrieval_mode: lexical-only`, `lexical_only: true`, the lexical-only
model/bank mode and the preliminary-mode note; B-L/A+B-L also record
`query_mode: frozen-json` with the new file's path, sha256 and model.

| Run | Query-writer | Engine | Query input | five / short / long (out of 1,531) | R@1 | R@3 | R@10 | MRR | nDCG@10 | Runtime | Search p50 / p95 (mean) ms |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| baseline-L (previous) | — | v2 base | raw question | 598 (39.06%) / 732 (47.81%) / 857 (55.98%) | 0.2292 | 0.3698 | 0.4948 | 0.3458 | 0.3674 | 21.87 s | 5.195 / 8.228 (5.351) |
| baseline-L (new) | — | v2 base | raw question | 598 (39.06%) / 732 (47.81%) / 857 (55.98%) | 0.2292 | 0.3698 | 0.4948 | 0.3458 | 0.3674 | 20.91 s | 5.393 / 8.323 (5.508) |
| A-L (previous) | — | v2+A | raw question | 598 (39.06%) / 732 (47.81%) / 857 (55.98%) | 0.2292 | 0.3698 | 0.4948 | 0.3458 | 0.3674 | 30.57 s | 6.235 / 11.402 (6.688) |
| A-L (new) | — | v2+A | raw question | 598 (39.06%) / 732 (47.81%) / 857 (55.98%) | 0.2292 | 0.3698 | 0.4948 | 0.3458 | 0.3674 | 31.88 s | 6.131 / 9.689 (6.301) |
| B-L (previous) | kilo-auto | v2 base | frozen keyword JSON (previous) | 611 (39.91%) / 734 (47.94%) / 827 (54.02%) | 0.2339 | 0.3765 | 0.5073 | 0.3572 | 0.3783 | 21.30 s | 2.200 / 4.483 (2.424) |
| B-L (new) | solar-mini | v2 base | frozen keyword JSON (new) | 620 (40.50%) / 754 (49.25%) / 842 (55.00%) | 0.2353 | 0.3766 | 0.5149 | 0.3599 | 0.3825 | 19.33 s | 2.343 / 4.413 (2.497) |
| A+B-L (previous) | kilo-auto | v2+A | frozen keyword JSON (previous) | 611 (39.91%) / 734 (47.94%) / 827 (54.02%) | 0.2339 | 0.3765 | 0.5071 | 0.3571 | 0.3782 | 23.08 s | 2.957 / 5.973 (3.211) |
| A+B-L (new) | solar-mini | v2+A | frozen keyword JSON (new) | 620 (40.50%) / 754 (49.25%) / 842 (55.00%) | 0.2353 | 0.3766 | 0.5147 | 0.3596 | 0.3822 | 21.23 s | 3.405 / 7.327 (3.838) |

New reports: `locomo-retrieval-v2-lexical-qw-upstage-solar-mini-4-5-free-{baseline,a,b,ab}.{json,md}`
in [`reports/`](reports/); the previous lexical-only reports
(`locomo-retrieval-v2-lexical-ab-{baseline,a,b,ab}.{json,md}`) remain
untouched. Deltas and reading (compare within lexical-only mode only; do not
mix these numbers with the hybrid table above): the new baseline-L and A-L
reproduce the previous raw-question baseline exactly (0 CE and 0 ranking
delta; A-L is still a no-op on raw questions). **New B-L vs new baseline-L**
raises five by +22 (+1.44 pp), short by +22 (+1.44 pp), and ranking by +0.0061
R@1 / +0.0068 R@3 / +0.0201 R@10 / +0.0141 MRR / +0.0151 nDCG@10, while long
CE drops by −15 (−0.98 pp). By category, gains come from multi-hop
(9→14 / 18→27 / 35→40), temporal (153→179 / 189→204 / 213→221) and
open-domain five/short (9→16 / 16→17), while single-hop drops (427→411 /
509→506 / 588→563) and open-domain long drops slightly (21→18). **New A+B-L**
changes no CE hits vs new B-L and changes ranking only by −0.0002 R@10,
−0.0003 MRR, −0.0003 nDCG@10, like the previous A+B pattern. **New writer vs
previous kilo-auto writer**: new B-L improves on old B-L by +9 five (+0.59 pp),
+20 short (+1.31 pp), +15 long (+0.98 pp) and by +0.0014 R@1 / +0.0002 R@3 /
+0.0076 R@10 / +0.0026 MRR / +0.0042 nDCG@10; new A+B-L improves over old
A+B-L by the same +9/+20/+15 CE hits and +0.0014 R@1 / +0.0002 R@3 / +0.0076
R@10 / +0.0024 MRR / +0.0041 nDCG@10. By category, new vs old B-L gains are
concentrated in single-hop (+9 / +15 / +12), with multi-hop (+2 / +2 / +1) and
temporal short/long (+4 / +3, five −1), while open-domain is −1 at every
cutoff. Relative to raw questions the new writer still lowers long CE (−15)
but less than the previous writer did (−30), and raises five/short more. This
is a preliminary lexical-only diagnostic, not the normal/hybrid configuration;
latency numbers are host/load dependent and shorter keyword queries run faster.
Existing v2/Engram/v3, hybrid A/B, previous lexical-only A/B reports and the
previous frozen query file remain immutable.

## Engram comparison run

Engram is measured as a parallel external system on the same v2
complete-evidence protocol with the additive `openlore-bench locomo-engram`
command. Each conversation is ingested into its own Engram project inside an
isolated temporary `ENGRAM_DATA_DIR` (never the live/default Engram data
directory) via a local `engram serve` process; `title` = `dia_id`, `content` =
turn text (text-only), `type` = `manual`. Search uses Engram's default
behaviour (`match_mode` omitted) with `limit: 100` requested; Engram hard-caps
results at 20. The run scores the same 1,531 complete-evidence questions (9
exclusions) and computes the v1-compatible ranking metrics through
`title` → `dia_id` mapping.

- **v3.9.0 (current)**: report
  [`reports/locomo-retrieval-engram-v2.json`](reports/locomo-retrieval-engram-v2.json)
  / [`.md`](reports/locomo-retrieval-engram-v2.md). Default search is
  relevance-ranked (first half of results reserved for full-query matches,
  remainder ordered by relevance/OR; PR #2629), keyword FTS5 only (no
  embedding path). Binary sha256
  `fa02585f0b173d6d0670ee436cc37cd1d439dca647bc369e236a25276fe1cdc3`,
  harness sha256
  `e7b44c317b3c08b5f48266615170dbf73804da5037985eb40b8893600b98f1cf`,
  generated 2026-12-23T21:56:46Z, runtime 32.42 s, observed max returned 20.
  Complete evidence five 613 (40.04%), short 736 (48.07%), long 792 (51.73%);
  ranking R@1 0.2524, R@3 0.3814, R@10 0.5061, MRR 0.3650, nDCG@10 0.3841;
  search latency mean 7.038 ms, p50 6.698 ms, p95 12.262 ms.
- **v3.8.0 (historical, immutable)**: report
  [`reports/locomo-retrieval-engram-v1.json`](reports/locomo-retrieval-engram-v1.json)
  / [`.md`](reports/locomo-retrieval-engram-v1.md). Default FTS5 `all`
  (`match_mode` omitted) returned 0 hits at all three cutoffs (observed max
  returned 1); kept as history.

See the reports for metadata, full tables, exclusions and caveats.
Presentation comparison tables omit the AgentMemory row by owner request; the
committed v2 report retains the full original snapshot.

## Caveats

- **Not LoCoMo QA F1 and not vendor "J".** This benchmark is retrieval-only:
  there is no LLM answerer or judge, no answer-generation step, and no
  comparison to vendor leaderboards or QA scores. QA with LLM judge "J" is
  explicitly out of scope (it would require a separate cost approval).
- **Category 5 (adversarial) is excluded** from scoring and is never queried:
  446 of 1,986 questions.
- **v2 strict evidence matching differs from v1**: v2 excludes all 9 questions
  (4 empty evidence + 5 unresolved raw tokens, including `D30:05` which v1
  canonicalized to `D30:5`). v1 scored 1,536 questions, keeping the 4
  unresolved-token questions scored on their resolved tokens. Both sets are
  reported so v1 history stays comparable.
- **v2 token cutoffs depend on the exact Qwen3-0.6B tokenizer asset**
  (revision `c1899de289a04d12100db370d81485cdf75e47ca`); the tokenizer file is
  never committed and its SHA-256 is recorded in the report metadata.
- **External comparison figures are a published snapshot, not re-run here**:
  the AgentMemory benchmark ran its own systems with their own chunking and
  passage expansion. Our v2 run returns openlore turn memories (`content`
  fields) under the same scoring rules; system differences remain.
- **Small sample**: only 10 conversations (272 sessions, 5,882 turns, 1,531
  v2 questions / 1,536 v1 questions). Treat differences carefully.
- **Text-only ingestion**: 1,226 turns carry image captions (`blip_caption`),
  which are ignored; only the turn `text` is stored.
- **Turn storage shape**: turns are stored as `memory` records with
  `kind: "turn"` (with auto-created source events); ranking results map back
  to turns only through `tags.turn_id` (or `tags.dia_id` under the
  `--no-neighbors` ablation, where `turn_id` is omitted to disable v3 ±1
  neighbor expansion), never by content (duplicate texts exist).
- **Latency is host-dependent**: `memory_search` wall time depends on CPU,
  model loading and host load; compare relative/order-of-magnitude only. The
  v3 no-neighbors report ran in parallel with LongMemEval v3 no-neighbors on
  this 2-core host: its runtime/latency are contaminated by CPU contention and
  must not be used for latency claims (CE/ranking remain valid).
- **Retrieval configuration**: fresh DB bank with default hybrid retrieval
  (current default: granite fp32 `ibm-granite/granite-embedding-97m-multilingual-r2`;
  historical runs recorded before 2026-12-25 used e5
  `intfloat/multilingual-e5-small`), no explicit bank config, `top_k=10`,
  `memory_search` `limit=100` in v2 (`limit=10` in v1).
  `--lexical-only` runs are a preliminary diagnostic that clears each fresh
  bank's embedding config before ingest/search and loads no embedding model;
  see the lexical-only A/B section above, and do not mix those numbers with
  hybrid rows.
