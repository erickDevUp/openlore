# OpenLore V1 evals — retrieval-only

This directory contains the reproducible OpenLore V1 retrieval benchmark: the
versioned dataset, the adapted Beauty knowledge corpus, the Go eval runner
(`cmd/openlore-evals` + `internal/evals`) and the committed baseline reports.

V1 measures **retrieval only** using the real engine feature/service contracts
(`memory.Search`, `knowledge.SearchKB`). There is no LLM judge, reranker or HTTP
server in the loop.

## Contents

- `evals/datasets/v1/cases.jsonl` — 70 JSONL cases:
  - 50 own synthetic cases (Spanish, English and cross-lingual)
  - 20 Beauty-adapted KB cases: 16 with an expected document chunk and 4
    documented out-of-corpus cases (`expected_ids: []`, `out_of_corpus: true`)
- `evals/datasets/beauty-kb/` — 10 Beauty knowledge documents adapted from
  `beauty-chat-agent`, with attribution in `ATTRIBUTION.md`.
- `evals/reports/v1-baseline.json` and `evals/reports/v1-baseline.md` — real
  baseline run of systems A/B/C on this host with the cached
  `intfloat/multilingual-e5-small` model.

Dataset composition (validated by tests):

| Dimension | Counts |
| --- | --- |
| Origin | own=50, beauty=20 |
| Primary language | es=48, en=22 |
| Cross-lingual (`query_lang != evidence_lang`) | 15 |
| Out-of-corpus | 4 |
| Target | memory=44, kb=26 |
| Categories | `hechos_directos`=8, `detalles_exactos`=8, `decisiones`=7, `temporal_contradiccion`=6, `continuidad`=6, `procedencia`=5, `aislamiento`=5, `kb`=25 |

## Dataset schema

One JSON object per line in `cases.jsonl`:

```json
{
  "id": "own-hechos-es-01",
  "origin": "own",
  "category": "hechos_directos",
  "lang": "es",
  "target": "memory",
  "seed": {
    "main": [
      {"ref": "m1", "type": "memory", "kind": "fact", "content": "El proyecto Aurora usa PostgreSQL 16.", "tags": {"project": "aurora"}}
    ],
    "forbidden": [
      {"ref": "f1", "type": "memory", "kind": "fact", "content": "El proyecto Aurora usa MongoDB."}
    ]
  },
  "query": "¿Qué base de datos usa el proyecto Aurora?",
  "tags": {"project": "aurora"},
  "expected_ids": ["m1"],
  "forbidden_ids": ["f1"],
  "contains": ["PostgreSQL 16"]
}
```

Fields:

- `id` — unique non-empty case identifier.
- `origin` — optional provenance label: `own` or `beauty`.
- `category` — one of the eight fixed categories: `hechos_directos`,
  `detalles_exactos`, `decisiones`, `temporal_contradiccion`, `continuidad`,
  `procedencia`, `aislamiento`, `kb`.
- `lang` — primary case language (`es` or `en` in V1). This is the language used
  for `by_language` aggregation.
- `query_lang`, `evidence_lang` — optional cross-lingual pair; both must be
  present or both absent, and when present they must differ. Cases with both
  present and different are aggregated under `cross_lingual`.
- `target` — `memory` or `kb`, selecting the retrieval service.
- `query` — retrieval query, including natural-language punctuation.
- `tags` — optional tag filter passed to the engine (exact key/value AND
  matching on record tags).
- `seed` — self-contained records seeded through the public services:
  - `main`: records seeded into the case bank.
  - `forbidden`: records seeded into a separate isolation/forbidden bank.
- `expected_ids` — symbolic refs into `seed.main`; must be non-empty unless
  `out_of_corpus` is `true` and `expected_ids` is empty. No duplicates.
- `forbidden_ids` — symbolic refs into `seed.forbidden`; non-empty, no
  duplicates. The resolved identities of these refs form the leak set.
- `contains`, `equals` — optional non-empty string annotations carried from the
  original benchmark design. V1 is retrieval-only and does not score answer
  content, so these fields are not part of the reported metrics.
- `out_of_corpus` — boolean flag for cases with no expected evidence; requires
  empty `expected_ids`.

### Seed records and symbolic refs

Each record in `seed.main`/`seed.forbidden` has:

- `ref` — unique symbolic reference within its bank (no `#`, no whitespace).
- `type` — `memory`, `event` or `document`.
- `content` — non-empty text. For `document` it is markdown/plain content
  chunked by `knowledge.ChunkContent`.
- `kind` — required non-empty for `memory`; forbidden for `event` and
  `document`. Memory seeds are created with `memory_remember` semantics
  (event + memory); `event` seeds are `memory_remember` without `kind` (raw
  event only).
- `source` — required for `document` (unique per bank); `title` optional.
- `tags` — optional non-empty key/value map stored on the created record(s).

Ref resolution after seeding:

- `m1` (memory seed) resolves expected matching to its runtime memory ID **and**
  its source event ID; its forbidden leak identity set contains both IDs.
- `e1` (event seed) resolves to its runtime event ID.
- `d1` (document base ref) resolves expected matching to the runtime document
  ID (any returned chunk of the document includes its document ID); its
  forbidden leak identity set contains the document ID plus every chunk ID.
- `d1#Heading > Subheading` selects the chunk in that document whose
  `heading_path` exactly equals the heading text after `#`. Missing headings
  produce a clear runner error. Forbidden heading refs map to the matching
  chunk IDs.
- `expected_ids` reference `seed.main`; `forbidden_ids` reference
  `seed.forbidden`. Missing refs fail dataset validation/loading.

Beauty cases seed all 10 Beauty documents into the main bank. Beauty-adapted
cases map `expected_title` to the document ref and `expected_heading` to the
chunk heading path (`d10#Embarazo y lactancia`). The four out-of-corpus queries
have `expected_ids: []` and `out_of_corpus: true`.

## Systems

- **A — no memory**: baseline that runs no seeding/retrieval and returns empty
  results. Recall@10, MRR, nDCG@10, latency, context and leaks are all zero.
- **B — FTS5 only**: fresh main and forbidden banks with **no embedding config**
  and a Store without an embedder. Retrieval uses only the engine lexical
  FTS5/BM25 path; no model is instantiated or loaded.
- **C — hybrid**: a single embedder is loaded lazily once for the whole run
  (only when system C is selected). Each main bank gets the active embedding
  config (`intfloat/multilingual-e5-small`, dim 384) before seeding, so chunks
  and memories are embedded; retrieval uses FTS5 + exact cosine + RRF. The
  forbidden bank has no embedding config and is never queried. The runner wraps
  the real embedder with an exact-text passage memo for the run (queries are
  never cached), so identical Beauty document chunks reused across isolated
  cases are embedded once while retrieval results stay identical.

B and C use the **same bank retrieval config**: `top_k=10` and
`context_tokens=800` (the default config is explicitly applied to each main
bank); C's only difference is the active embedding config. A uses no bank.

The real embedder is `internal/infra/embeddings.NewHugotEmbedder` (pure-Go
Hugot/GoMLX), cached outside the repository by `OPENLORE_MODEL_CACHE` (or the
user cache). The runner never downloads model weights into the repo and never
commits caches or DBs. In tests a deterministic fake embedder is injected.

### Engine note: natural-language FTS5 queries

The engine tokenizes natural-language query text into quoted FTS5 tokens joined
with `OR` (`internal/infra/sqlite/fts_query.go`) so punctuation such as
`¿...?`, dashes and underscores cannot produce FTS5 syntax errors. This is
shared by memory and KB lexical search (systems B and C).

## Runner flow and commands

For every selected system and every case:

1. A temporary SQLite DB is created under the OS temp directory and migrations
   are applied once per run (removed on exit); fresh main + forbidden banks are
   created per case/system.
2. Main and forbidden seed records are created via the engine services
   (`Store.Remember` with/without `kind`, `Store.AddDocument`). Symbolic refs
   are resolved to runtime ULIDs.
3. The target retrieval runs once with `limit=10` and the case's optional tags.
   Only the retrieval call latency is measured (seeding/model loading excluded).
4. Returned identities are collected: memory items contribute the memory item ID
   plus its source event IDs; KB items contribute the matched chunk ID plus
   the document ID (chunk IDs are mapped from the seeded bank by
   document/heading/text).
5. Any returned identity in the forbidden bank identity set marks the case as
   leaked. Leaks are counted once per case.
6. Delivered context size is estimated as `ceil(total returned top-k text
   runes / 4)` across the returned memory contents or KB chunk texts.

Build and run:

```sh
CGO_ENABLED=0 go build -o /tmp/opencode/openlore-evals ./cmd/openlore-evals

OPENLORE_MODEL_CACHE=/tmp/opencode/openlore-models \
  GOMAXPROCS=2 TMPDIR=/tmp/opencode \
  /tmp/opencode/openlore-evals \
  -cases evals/datasets/v1/cases.jsonl \
  -out evals/reports -name v1-baseline \
  -systems A,B,C -format json,md
```

Flags and defaults:

| Flag | Default | Meaning |
| --- | --- | --- |
| `-cases` | `evals/datasets/v1/cases.jsonl` | Dataset JSONL path |
| `-out` | `evals/reports` | Output directory |
| `-name` | `v1-baseline` | Report base filename (without extension) |
| `-systems` | `A,B,C` | Comma-separated systems from `A`, `B`, `C` |
| `-model-cache` | `OPENLORE_MODEL_CACHE`, else user cache | Real embedder model cache dir |
| `-format` | `json,md` | Comma-separated report formats (`json`, `md`) |
| `-h`, `--help` | — | Print usage |

Outputs are `<out>/<name>.json` and/or `<out>/<name>.md`. The CLI exits non-zero
if any selected system reports leaks (reports are still written), or on
configuration/runtime errors. Baseline command used (run from a clean tree and
output copied to the committed paths):

`OPENLORE_MODEL_CACHE=/tmp/opencode/openlore-models GOMAXPROCS=2 TMPDIR=/tmp/opencode CGO_ENABLED=0 /tmp/opencode/openlore-evals -cases evals/datasets/v1/cases.jsonl -out /tmp/opencode/baseline-out -name v1-baseline -systems A,B,C -format json,md`

## Metrics

For each ranking case, `expected` is the list of resolved expected refs and
`returned` is the ordered top-10 list of returned items with their identity
sets.

- **Recall@10** — `matched expected refs / expected refs`, where an expected ref
  is matched if any returned top-10 item identity intersects its resolved ID
  set.
- **MRR** — reciprocal rank (`1/rank`) of the first returned item matching any
  expected ref; `0` when none matches (rank capped at top 10).
- **nDCG@10** — standard binary-gain nDCG over top 10: a returned item gains `1`
  when it newly matches at least one not-yet-matched expected ref (each
  expected ref contributes at most one relevant item), `DCG = sum(gain /
  log2(rank+1))`, `IDCG` is the ideal ordering of `min(expected_refs, 10)`
  relevant items, `nDCG = DCG / IDCG`.
- **Leaks** — total number of cases where at least one returned identity
  belongs to the forbidden bank (`leak++` once per leaked case). Must be `0`.
- **Latency p50 / p95 (ms)** — nearest-rank percentiles over per-case retrieval
  call latency (`ceil(p/100 * n)` index).
- **Context tokens mean / p50** — mean and nearest-rank median of per-case
  `ceil(total returned text runes / 4)` estimates.

Aggregation is `overall`, `by_category` (fixed eight categories),
`by_language` (primary `lang`), and `cross_lingual` (cases where `query_lang`
and `evidence_lang` are both present and differ). Cross-lingual cases are also
part of `overall` and `by_language`.

### Out-of-corpus rule

Cases with `expected_ids: []` and `out_of_corpus: true` have no relevant target.
They are **excluded from Recall@10 / MRR / nDCG@10 aggregation** (the group
`ranking_cases` count excludes them and no pass is invented). They remain
included in `leaks`, latency p50/p95 and context size mean/p50 because
isolation, cost and delivered context are still observable. The report records
`out_of_corpus_cases` so the excluded count is explicit.

## Report format

JSON (`schema_version: 1`):

- `metadata`: `generated_at` (UTC RFC3339), `openlore_commit`,
  `openlore_dirty`, `model` (`name`, `dim`, `file`), `dataset` (`path`,
  `sha256`, `cases`, `by_origin`, `by_language`, `by_category`,
  `cross_lingual`, `out_of_corpus`), selected `systems` order, `retrieval`
  (`top_k`, `context_tokens` shared by B/C main banks), `runtime_seconds`.
  `openlore_dirty` checks tracked changes only (`git status --porcelain
  --untracked-files=no`), so unrelated untracked scratch files do not mark a run
  dirty.
- `systems.<A|B|C>`: `overall`, `by_category`, `by_language`,
  `by_language_category` (primary language -> category -> metrics),
  `cross_lingual`, and `cross_lingual_by_category`; every metrics object
  contains `cases`, `ranking_cases`, `out_of_corpus_cases`, `recall_at_10`,
  `mrr`, `ndcg_at_10`, `leaks`, `latency_ms_p50`, `latency_ms_p95`,
  `context_tokens_mean`, `context_tokens_p50`.

Markdown renders metadata (including the shared retrieval config), an overall
A/B/C table, isolation leak totals, B vs C tables by category and by language,
cross-lingual B vs C, **per-system language x category tables** (including
cross-lingual by category), and metric notes. The baseline reports were
generated by the runner, not hand-edited.

## Baseline results

Committed reports: `evals/reports/v1-baseline.json` and
`evals/reports/v1-baseline.md`, generated by the runner (not hand-edited).

Run metadata:

- Date (UTC): `2026-12-21T21:13:16Z`
- OpenLore commit: `d1d36d8fd056b64fcd43f1e9062ab4f7b41acf85` (`dirty: false`;
  reports committed right after this code commit)
- Model: `intfloat/multilingual-e5-small`, dim 384, loaded file
  `onnx/model.onnx` (fp32 pure-Go Hugot/GoMLX)
- Dataset: `evals/datasets/v1/cases.jsonl` sha256
  `824dd500a9bbba18f8574b145b4c9d4f75ce0b3302c26d7334625e9580e327fa` (70 cases,
  66 ranking + 4 out-of-corpus)
- Shared B/C retrieval config: `top_k=10`, `context_tokens=800` (recorded in
  report metadata `retrieval`)
- Runtime: 89.05 s wall clock on the baseline host with `GOMAXPROCS=2`, model
  cache reused from `OPENLORE_MODEL_CACHE=/tmp/opencode/openlore-models`
  (no download). All systems: **isolation leaks = 0** (A=0, B=0, C=0).

### Overall

| System | Cases | Ranking | Out-of-corpus | Recall@10 | MRR | nDCG@10 | Leaks | Latency p50 (ms) | Latency p95 (ms) | Context mean | Context p50 |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| A — no memory | 70 | 66 | 4 | 0.000 | 0.000 | 0.000 | 0 | 0.000 | 0.000 | 0.0 | 0.0 |
| B — FTS5 only | 70 | 66 | 4 | 0.803 | 0.735 | 0.752 | 0 | 1.575 | 3.161 | 340.1 | 43.0 |
| C — hybrid | 70 | 66 | 4 | 0.970 | 0.869 | 0.895 | 0 | 94.866 | 132.094 | 382.4 | 45.0 |

### B vs C by language and cross-lingual

| Split | Cases (ranking) | Recall@10 B | Recall@10 C | MRR B | MRR C | nDCG@10 B | nDCG@10 C | Latency p50/p95 B (ms) | Latency p50/p95 C (ms) | Context mean/p50 B | Context mean/p50 C |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| es | 48 (44) | 0.818 | 0.955 | 0.717 | 0.845 | 0.742 | 0.873 | 1.635 / 2.902 | 98.341 / 129.914 | 481.8 / 48.0 | 539.3 / 49.0 |
| en | 22 (22) | 0.773 | 1.000 | 0.773 | 0.917 | 0.773 | 0.938 | 1.497 / 3.312 | 84.240 / 132.094 | 31.0 / 36.0 | 40.1 / 42.0 |
| cross-lingual | 15 (15) | 0.333 | 1.000 | 0.333 | 0.756 | 0.333 | 0.819 | 1.408 / 3.983 | 98.341 / 164.627 | 14.4 / 13.0 | 42.0 / 42.0 |

All splits: leaks B=0, C=0. The English split has no out-of-corpus cases; the
Spanish split contains all 4 Beauty out-of-corpus cases (excluded from ranking,
included in latency/context/leaks). The committed Markdown report also has the
complete per-system x language x category breakdown (including cross-lingual
by category); JSON carries the same data under `by_language_category` and
`cross_lingual_by_category` for every system.

### B vs C by category

| Category | Cases (ranking) | Recall@10 B | Recall@10 C | MRR B | MRR C | nDCG@10 B | nDCG@10 C |
| --- | --- | --- | --- | --- | --- | --- | --- |
| hechos_directos | 8 (8) | 0.625 | 1.000 | 0.625 | 0.875 | 0.625 | 0.908 |
| detalles_exactos | 8 (8) | 0.750 | 1.000 | 0.750 | 0.938 | 0.750 | 0.954 |
| decisiones | 7 (7) | 1.000 | 1.000 | 1.000 | 1.000 | 1.000 | 1.000 |
| temporal_contradiccion | 6 (6) | 0.667 | 1.000 | 0.667 | 0.833 | 0.667 | 0.877 |
| continuidad | 6 (6) | 0.833 | 1.000 | 0.833 | 0.889 | 0.833 | 0.917 |
| procedencia | 5 (5) | 1.000 | 1.000 | 1.000 | 0.633 | 1.000 | 0.726 |
| aislamiento | 5 (5) | 0.800 | 1.000 | 0.800 | 1.000 | 0.800 | 1.000 |
| kb | 25 (21) | 0.810 | 0.905 | 0.597 | 0.825 | 0.649 | 0.846 |

Every category has leaks B=0, C=0. Hybrid C raises Recall@10 overall from
0.803 to 0.970 (cross-lingual from 0.333 to 1.000; KB from 0.810 to 0.905),
at the cost of ~95 ms p50 query latency versus ~1.6 ms for lexical B in this
single-host pure-Go CPU run. Category `procedencia` is a useful counterexample:
C keeps recall 1.000 but its MRR/nDCG drop versus B (0.633/0.726 vs
1.000/1.000), likely because RRF includes semantically near distractors; it is
also visible in the full JSON report. These numbers are a reproducible
directional baseline, not a production latency/quality guarantee.

### Harness note: passage memoization

Repeated identical passage texts within a run (the same Beauty document chunks
are seeded into 20 isolated cases) are embedded once by an exact-text memo
wrapper around the real embedder; queries always call the real model, retrieval
scores are identical to uncached E5 outputs, and query latency remains measured
on the real embedder. This keeps the full run in CPU budget on this host. See
`internal/evals/cache.go`.

## Tests

`CGO_ENABLED=0 go test ./...` is offline, deterministic and fast; no real model
or network is used. Tests cover:

- dataset validation (schema, unique IDs, refs/headings, categories, languages,
  cross-lingual pairs, out-of-corpus rules) plus the committed 70-case dataset
  and Beauty docs/attribution;
- metric functions (`ComputeRanking` Recall/MRR/nDCG, nearest-rank percentiles,
  context token estimation, aggregation by category/language/cross-lingual,
  out-of-corpus exclusion);
- leak detection helper and aggregation leak counting;
- runner smoke on a tiny fixture for A/B/C with a fake embedder, B never
  calling the model loader, A never loading/storing, ref resolution and clear
  missing-ref/missing-heading errors, JSON + Markdown report writing;
- CLI flag/help/error handling and a B-only CLI run.

## Known limits

- Retrieval-only: no answer generation, LLM judge, reranker, HTTP or
  multi-turn agent evaluation; `contains`/`equals` are not scored in V1.
- Own cases are handcrafted synthetic scenarios (50) and the Beauty slice is 20
  adapted queries (4 out-of-corpus excluded from ranking); results are a
  directional baseline, not statistically powered.
- Baseline latency/context are single-host, single-run observations with
  `GOMAXPROCS=2`, cold DB per run, no warmup, and all 10 Beauty docs seeded per
  Beauty case; they are not production latency targets.
- Lexical search splits natural-language queries into quoted tokens with `OR`
  and relies on FTS5 BM25; no stemming/stopword removal beyond SQLite unicode61
  and no semantic query expansion outside E5 embeddings.
- Isolation checks cover bank separation via forbidden identities only; they do
  not exercise malicious prompts, concurrency, HTTP adapters or multi-tenant
  authorization.
- The fresh temp DB is created once per run with fresh banks per case, not a
  separate SQLite file per case; banks are never reused across cases/systems.
- Model weights/caches/DBs are never committed; reports record the model file
  actually loaded (fp32 `onnx/model.onnx` on the baseline host) and the commit
  the baseline ran against. A report cannot contain the hash of the commit that
  adds the report itself, so the reports are committed right after the code
  commit recorded in their metadata.
