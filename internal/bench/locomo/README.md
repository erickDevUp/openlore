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
- `-h`, `--help`: usage.

Preflight checks the model id, dataset SHA-256, loads the tokenizer (v2) and
records its SHA-256, runs `openlore --version`, and records the version and
SHA-256 of the binary. Then, for each conversation sequentially (never in
parallel; each server loads the model), the harness creates a fresh temp
SQLite DB outside the repository (presetting the bank model when `--model` is
given) and spawns `openlore mcp --db <tmp> --bank default` with the
inherited environment (including `OPENLORE_MODEL_CACHE`, plus
`OPENLORE_MODEL_FILE` when `--model-file` is set), performs the MCP
`initialize` / `notifications/initialized` handshake, and ingests every turn
via `memory_remember`:

- `content` = turn `text` only (`blip_caption` and `img_url` are ignored)
- `kind` = `"turn"` (turns become embedded `memory` rows; source events are
  auto-created)
- `tags` = `{turn_id: dia_id, session: "<n>", speaker, session_date}`

Sessions are ingested in numeric order and turns in file order. Every returned
`memory_search` item id is resolved once per conversation through `memory_read`
and mapped to a turn only via `tags.turn_id`; content is never used as a key
for ranking because duplicate turn texts exist within a conversation.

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
- v2 JSON + Markdown add `schema_version: 2`, metadata with the v2 rules and
  tokenizer identity, `complete_evidence` (overall and by category for the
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
| [`locomo-retrieval-engram-v2.json`](reports/locomo-retrieval-engram-v2.json) / [`.md`](reports/locomo-retrieval-engram-v2.md) | 2026-12-23 | Engram `v3.9.0` / `fa02585f0b173d6d0670ee436cc37cd1d439dca647bc369e236a25276fe1cdc3` (external adapter) | 613 (40.04%) / 736 (48.07%) / 792 (51.73%) | 0.2524 | 0.3814 | 0.5061 | 0.3650 | 0.3841 |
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
  to turns only through `tags.turn_id`, never by content (duplicate texts
  exist).
- **Latency is host-dependent**: `memory_search` wall time depends on CPU,
  model loading and host load; compare relative/order-of-magnitude only.
- **Retrieval configuration**: fresh DB bank with default hybrid retrieval
  (current default: granite fp32 `ibm-granite/granite-embedding-97m-multilingual-r2`;
  historical runs recorded before 2026-12-25 used e5
  `intfloat/multilingual-e5-small`), no explicit bank config, `top_k=10`,
  `memory_search` `limit=100` in v2 (`limit=10` in v1).
