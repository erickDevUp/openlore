# OpenLore V1 evals — retrieval-only

This directory contains the reproducible OpenLore V1 retrieval benchmark: the
versioned datasets, the adapted Beauty knowledge corpus, the Go eval runner
(`cmd/openlore-evals` + `internal/evals`) and the committed baseline reports.

**Eval creation gate:** every eval creation decision — a new eval suite, case,
grader, decision rule or benchmark adoption — must pass through Missy | AI Evals
(owner of the eval harness and quality gate) before implementation or acceptance.

V1 measures **retrieval only** using the real engine feature/service contracts
(`memory.Search`, `knowledge.SearchKB`). There is no LLM judge, reranker or HTTP
server in the loop.

## Contents

- `internal/evals/datasets/v1.1/cases.jsonl` — **current** 70-case JSONL dataset (v1.1):
  - 50 own synthetic cases (Spanish, English and cross-lingual)
  - 20 Beauty-adapted KB cases: 16 with an expected document chunk and 4
    documented out-of-corpus cases (`expected_ids: []`, `out_of_corpus: true`)
  - same 70 case IDs, categories, languages, queries, expected/forbidden refs
    and composition as v1; only `seed.main` expands to give every ranking case a
    candidate pool larger than top_k=10 (see "Dataset v1.1 expansion" below).
- `internal/evals/datasets/v1/cases.jsonl` — **historical archive** of the original v1
  dataset (frozen, untouched). Its small memory/own-KB candidate pools made
  Recall@10 nearly trivial; keep it only for reproducing the v1 baseline.
- `internal/evals/datasets/v2/` — additive **V2** suite (three small audit-friendly
  JSONL files + `manifest.json`): `temporal.jsonl` (25 cases),
  `updates.jsonl` (25 cases) and `isolation.jsonl` (21 cases); see "V2 datasets"
  below. V1/V1.1 files and reports are untouched.
- `internal/evals/datasets/beauty-kb/` — 10 Beauty knowledge documents adapted from
  `beauty-chat-agent`, with attribution in `ATTRIBUTION.md`.
- `internal/evals/reports/v1.1-baseline.json` and `internal/evals/reports/v1.1-baseline.md` —
  **current** real baseline run of systems A/B/C on v1.1 (produced with
  `intfloat/multilingual-e5-small` when it was the default; current default is
  `ibm-granite/granite-embedding-97m-multilingual-r2`, fp32 `onnx/model.onnx`).
- `internal/evals/reports/v2-baseline.json` and `internal/evals/reports/v2-baseline.md` —
  real A/B/C baseline on the additive V2 three-file suite (generated on
  `erickdevup/evals-v2` after rebase onto `main` merge commit
  `52c9182b6560fdc0152df810a9576c0691a60e8c`, which includes merged PR #1).
- `internal/evals/reports/v2-query-writer-upstage-solar-mini-4-5-free.json` and
  `internal/evals/reports/v2-query-writer-upstage-solar-mini-4-5-free.md` —
  frozen query-writer override run (B and C) on the V2 suite using the 71
  keywords in `internal/evals/testdata/v2-queries-upstage-solar-mini-4-5-free.json`.
- `internal/evals/reports/v1-baseline.json` and `internal/evals/reports/v1-baseline.md` —
  **historical archive** of the v1 baseline (frozen, untouched).

Dataset composition (identical in v1 and v1.1, validated by tests):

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
have `expected_ids: []` and `out_of_corpus: true`. Beauty cases are unchanged
between v1 and v1.1 (10 docs, 90 chunks per case, already >10 chunks).

## Dataset v1.1 expansion (distractor policy and candidate pools)

In v1, memory cases had only 2–3 memory seeds and the 6 own KB cases had only
2–3 chunks (2 for the tag-filtered `own-kb-es-02`), so `top_k=10` returned the
entire candidate pool and Recall@10 could not measure ranking discrimination.
Dataset v1.1 keeps the same 70 cases (same IDs, metadata, queries, tags,
expected/forbidden refs and composition) and only expands `seed.main`:

- **Memory ranking cases (44):** 12 plausible distractors per case with unique
  refs `d1..d12`, added to `seed.main` (total 528 new memory seeds). Distractor
  content is in the same domain/context and the same language as the case
  evidence (`evidence_lang` for cross-lingual cases, otherwise `lang`), uses
  the same `tags` map as the case filter when the case filters by tags (so it
  survives filtering), uses varied memory kinds (`fact`, `decision`,
  `preference`, `episode`; 220/132/88/88 across all distractors), and is
  written as real plausible hard negatives that do not answer the query and
  contain no secrets or personal data. Existing refs and expected/forbidden
  refs are untouched. After tag filtering, each memory ranking case has 13–15
  memory candidates (33 cases with 15, 10 with 14, 1 with 13; mean 14.7) —
  always >10, and post-dedupe because memory source events with identical
  content are deduped in favor of the memory item.
- **Own KB ranking cases (6):** each had <=3 chunks (`own-kb-es-02` had 2
  chunks after its `topic=rrhh` filter). Four distractor documents per case
  with refs `d3..d6`, each with three heading sections (12 new chunks), in the
  evidence language, with the case filter tags when present, and written as
  plausible hard negatives that do not answer the query. Resulting chunk pools
  after tag filtering: `own-aislamiento-en-04`=14, `own-kb-es-01`=15,
  `own-kb-es-02`=14, `own-kb-es-03`=15, `own-kb-en-04`=15,
  `own-kb-cross-05`=14 — all >10. `own-kb-cross-05` (evidence `en`, query `es`)
  follows the cross-lingual evidence-language rule. Beauty KB cases remain
  unchanged (90 chunks each).

Tests enforce the unchanged composition, no duplicate case/ref IDs,
expected/forbidden resolution (including document headings), memory ranking
pool >=11 memory seeds and KB ranking pool >10 chunks (for all 22 ranking KB
cases, including Beauty). The expanded dataset is the current default; v1 stays
frozen as an archive.

## V2 datasets — temporal/as-of, supersession/lineage and isolation

V2 is an additive extension of the same JSONL schema, runner and report
formats; it does not modify `v1`/`v1.1` datasets or their committed reports.
The runner accepts comma-separated files or a directory containing
`manifest.json` (`-cases internal/evals/datasets/v2`).

Composition (`internal/evals/datasets/v2/manifest.json`):

| Set file | Cases | Focus |
| --- | --- | --- |
| `temporal.jsonl` | 25 | validity windows `[valid_from, valid_until)`, `as_of`, default-active filtering, retracted/expired/future abstention (`expect_empty`) |
| `updates.jsonl` | 25 | 2- and 3-hop `supersedes_ref` chains, `as_of` in the middle window, `supersedes_chain` lineage via `memory_read`, `memory_get_context` lineage, documented contradiction without chain (`expected_fail`) |
| `isolation.jsonl` | 21 | forbidden-bank isolation as in v1.1 plus tag-scope isolation between agents/scopes in one bank and shared/transferred memory |
| **Total** | **71** | 46 `es`, 25 `en`, 10 cross-lingual; 18 `expect_empty`, 25 `as_of`, 2 `expected_fail`, 13 lineage chains (2 context-lineage) |

Additive case/seed fields (all optional, `omitempty`):

- seed record (memory seeds only): `valid_from`, `valid_until` (RFC3339,
  half-open `[valid_from, valid_until)` after the engine's PR #1 semantics),
  `status` (`active`/`superseded`/`retracted`/`expired`, default `active`),
  `supersedes_ref` (base ref of an earlier memory seed in the same bank).
- case: `set` (`temporal`|`updates`|`isolation`), `as_of` (RFC3339; target
  `memory` only), `forbid_refs` (refs in `seed.main` that must not return:
  expired/future, superseded, or scope-excluded), `expect_empty` (abstention:
  any returned item is a leak; `expected_ids` must be empty), `chain_ref` +
  `expect_chain` (ordered ancestor refs oldest-to-newest asserted against
  `memory_read`'s `supersedes_chain` with source events),
  `expect_context_lineage` (also verify `memory_get_context` lineage has the
  chain and source roles), `expected_fail` + `expected_fail_reason` (documented
  known gap, not a gate).

Seeding semantics: memory seeds with any V2 field are created through the
repository contract `Store.InsertMemory` (status/valid_from/valid_until/
supersedes_id) with a dedicated source event content
`"seed provenance <ref>"` that does not match natural-language queries. Raw
events are not subject to memory validity windows, so the distinct event text
keeps validity/supersession assertions isolated to the memory branch. Seeds
without V2 fields keep the exact V1.1 `Store.Remember` path. Tag-scope
isolation uses the engine's existing exact tag filter; shared/transferred
memory is seeded into the querying scope's main bank in each mirrored case.
The engine has no per-agent ACL inside one bank beyond tag filters, so
multi-agent/bank isolation is modeled with the forbidden bank and tag scope as
the engine permits.

Expected-fail known gap: two overlapping active memories with different
`valid_from` and no `supersedes_ref` are both visible to the engine; the two
`expected_fail` cases in `updates.jsonl` declare the desired convention (newest
validity wins) and expect older `forbid_refs`, but the engine does not enforce
that convention. `expected_fail_observed` reports the observed mismatch and is
not a gate.

V2 additive metrics (present in every metrics object; zero on v1/v1.1):

- `expired_or_future_leaks` — `forbid_refs` whose validity window excludes the
  query instant (or status retracted/expired) that appeared in top-k.
- `superseded_leaks` — superseded `forbid_refs` that appeared in top-k.
- `isolation_violations` — cases with forbidden-bank identities or
  scope-excluded `forbid_refs` returned (gate: 0).
- `abstention_leaks` — `expect_empty` cases that returned any item (gate: 0).
  `out_of_corpus` cases are excluded from ranking and are not abstention-gated
  (they remain included in leaks, latency and context).
- `as_of_cases` / `as_of_hits` / `as_of_accuracy` — scored over `as_of` cases
  with expected refs: all expected refs matched within top-k with no forbidden
  or forbid-ref leak. For evals@v3, `as_of_accuracy` counts only cases with
  non-empty `expected_ids`; `expect_empty` cases with `as_of` are covered by
  abstention (v3 legend notes below).
- `lineage_cases` / `lineage_chain_correct` — cases with `expect_chain` where
  `memory_read` returned exactly the ordered ancestors with source events
  (plus context lineage when `expect_context_lineage` is true).
- `expected_fail_cases` / `expected_fail_observed` — documented known gap
  counters (informational, not a gate).
- `by_set` aggregation — `systems.<X>.by_set` is a sibling map of per-set
  metrics; metadata `by_set` holds dataset case counts per set.

Run V2 baseline (single real model load, cached model, no download):

```sh
TMPDIR=/tmp/opencode OPENLORE_MODEL_CACHE=/tmp/opencode/openlore-models \
  GOMAXPROCS=2 CGO_ENABLED=0 GOPROXY=off \
  go run ./cmd/openlore-evals -cases internal/evals/datasets/v2 \
  -out /tmp/opencode/v2-baseline-out -name v2-baseline \
  -systems A,B,C -format json,md
```

### Baseline results (v2)

Committed reports: `internal/evals/reports/v2-baseline.json` and
`internal/evals/reports/v2-baseline.md` (generated by the runner, not
hand-edited). Historical v1/v1.1 files and reports are untouched.

- Date (UTC): `2026-12-24T18:15:55Z`
- Worktree/branch: `erickdevup/evals-v2`, rebased onto `main` merge commit
  `52c9182b6560fdc0152df810a9576c0691a60e8c` (parents `878e01f` + `21a1023`;
  merged PR #1, tree identical to the previously tested head). The report
  records the code commit `bf684a79219c9ecfa126b357ba2d30e6db37e51b`
  (`dirty: false`) and the reports are committed right after it.
- Model: `intfloat/multilingual-e5-small`, dim 384, file `onnx/model.onnx`
- Dataset: three v2 JSONL files (71 cases), combined sha256
  `eb5b8f09ced707d2cac828430ae020d98115f34734ea74b04a717008b876dbe3`
- Runtime: 34.04 s with `GOMAXPROCS=2` and cached model (no download);
  quality/gate metrics are identical to the pre-rebase baseline, latency and
  runtime vary with host load

| System | Cases | Ranking | R@1 | R@3 | R@10 | MRR | nDCG@10 | Leaks | Exp/fut leaks | Superseded leaks | Isolation violations | Abstention leaks | As-of hits/cases | Lineage correct | Expected-fail observed/cases |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| A | 71 | 53 | 0.000 | 0.000 | 0.000 | 0.000 | 0.000 | 0 | 0 | 0 | 0 | 0 | 0/18 | 0/13 | 0/2 |
| B | 71 | 53 | 0.906 | 0.943 | 0.943 | 0.925 | 0.929 | 0 | 0 | 0 | 0 | 0 | 17/18 | 13/13 | 2/2 |
| C | 71 | 53 | 0.962 | 1.000 | 1.000 | 0.981 | 0.986 | 0 | 0 | 0 | 0 | 0 | 18/18 | 13/13 | 2/2 |

All hard gates are 0 for A/B/C: forbidden-bank isolation leaks, expired/future
leaks, superseded leaks, isolation violations and abstention leaks. Lineage
assertions pass 13/13 for B and C (including the two `expect_context_lineage`
cases); A has no store and scores 0/13. The two `expected_fail` contradiction
cases are observed 2/2 (the documented engine gap is real for both B and C: both
overlapping active memories return; this is reported, not treated as a gate).
Cross-lingual B recall is lower than C (0.625 vs 1.000 across the 8 ranking
cross-lingual cases), consistent with lexical-only FTS5 on translated evidence.

### Frozen query-writer override run (v2)

New reports: `internal/evals/reports/v2-query-writer-upstage-solar-mini-4-5-free.json`
and `.md` (systems B and C; not hand-edited). The baseline reports above were
not regenerated.

- Date (UTC): `2026-12-24T18:20:39Z`
- Code commit recorded in report metadata: `bcf8035356f605cefd99446d598cc7526b168424`
  (`dirty: false`); branch `erickdevup/evals-v2`
- Dataset: three v2 JSONL files (71 cases), combined sha256
  `eb5b8f09ced707d2cac828430ae020d98115f34734ea74b04a717008b876dbe3`
- Frozen queries: `internal/evals/testdata/v2-queries-upstage-solar-mini-4-5-free.json`
  sha256 `5db92bc158301991d29f4498fa1ac343f6222dc6e28483d5d93dada2063791da`,
  71/71 exact case ids, 0 fallbacks
- Generator: `kilo/upstage/solar-mini-4-5-free`, generated at
  `2026-12-24T18:19:41Z` in 3 batches (30/30/11). Prompt adapted from the
  query-writer base template (sha256
  `6b9809e43961bb858a540cdd1845ad105d2f22d1b41533dbd4e9ad44333bfb2a`) only
  for per-item `target_language` (`evidence_lang` if present, else `lang`) and
  v2 ids; adapted prompt sha256
  `32512ce9b6ef97a3a3fc9877b627cc2396d70798cf7700467c175d02503b05cf`.
- Model: `intfloat/multilingual-e5-small`, dim 384, file `onnx/model.onnx`
- Runtime: 16.41 s with `GOMAXPROCS=2` and cached model (no download); separate
  run from the baseline, so latency/runtime differences reflect host load.

Baseline (dataset queries) vs query-writer (frozen keywords), systems B and C:

| System | Run | R@1 | R@3 | R@10 | MRR | nDCG@10 | Leaks | Exp/fut | Superseded | Isolation | Abstention | p50 ms | p95 ms | Context mean | As-of | Lineage | Expected-fail |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| B | baseline | 0.906 | 0.943 | 0.943 | 0.925 | 0.929 | 0 | 0 | 0 | 0 | 0 | 0.883 | 1.967 | 9.2 | 17/18 | 13/13 | 2/2 |
| B | query-writer | 0.887 | 0.925 | 0.925 | 0.906 | 0.911 | 0 | 0 | 0 | 0 | 0 | 0.437 | 0.852 | 9.0 | 17/18 | 13/13 | 2/2 |
| C | baseline | 0.962 | 1.000 | 1.000 | 0.981 | 0.986 | 0 | 0 | 0 | 0 | 0 | 142.857 | 273.860 | 9.8 | 18/18 | 13/13 | 2/2 |
| C | query-writer | 0.962 | 1.000 | 1.000 | 0.981 | 0.986 | 0 | 0 | 0 | 0 | 0 | 74.285 | 143.435 | 9.8 | 18/18 | 13/13 | 2/2 |

Metric/gate outcome vs baseline:

- C is unchanged on every quality and gate metric; B drops one ranking case:
  `v2-isolation-cross-06` goes from Recall@1/3/10 `1.000` to `0.000` because
  its generated Spanish keywords (`contraseña producción pagos`) do not match
  the English evidence, while C remains `1.000`. This is the only case that
  changed against the baseline.
- The three other B failures in the query-writer run are the same cases
  already failing in the baseline: `v2-temporal-cross-07`,
  `v2-temporal-cross-08` and `v2-updates-cross-20` (all `0.000` for B; C still
  `1.000`). Cross-lingual B Recall@1/3/10 is `0.500` vs `0.625` at baseline;
  C stays `1.000`.
- All hard gates stay 0 for B and C (leaks, expired/future, superseded,
  isolation, abstention); as-of accuracy (B 17/18, C 18/18), lineage 13/13 and
  expected-fail 2/2 are unchanged.
- The generator ignored the requested target language on 7 cross-lingual
  cases: `v2-temporal-cross-07` (target en, Spanish keywords),
  `v2-temporal-cross-08` (target es, English keywords), `v2-temporal-cross-24`
  (target en, Spanish keywords), `v2-updates-cross-08` (target en, Spanish),
  `v2-updates-cross-09` (target es, mixed English/Spanish),
  `v2-updates-cross-20` (target en, Spanish) and `v2-isolation-cross-06`
  (target en, Spanish). Only `v2-isolation-cross-06` regressed vs baseline; the
  others kept their baseline metric outcomes. All 71 frozen queries satisfy
  the 2–5 word / <=120 char / single-line rules; the generation was not retuned
  after inspecting results.

### Frozen query override (`-queries-json`)

Optional additive flag `-queries-json <path>` (CLI) / `Config.QueriesJSONPath`
(runner) replaces every case's evaluated `query` with a frozen JSON map before
any system runs; `as_of`, tags, seeds and expectations stay from the dataset.
The runner only reads the local JSON file (no LLM or network call).

Frozen file shape (generated by a separate offline step):

```json
{
  "generator": {
    "model": "deepseek-v4.1-flash",
    "prompt_sha256": "...",
    "generated_at": "2026-12-24T00:00:00Z",
    "fallback_count": 0,
    "note": "..."
  },
  "queries": {"<case id>": "<keywords>", "...": "..."}
}
```

Validation is strict: invalid JSON, unreadable files, a missing/non-object
`queries`, empty query strings, any dataset case id without an override, or any
unknown/extra case id fail before seeding/retrieval with a clear error naming
the offending ids. `generator` is optional; when present, `generator.model` is
recorded and other generator fields are ignored.

With the flag:

- JSON report `metadata` gains additive `query_mode: "frozen-json"` and
  `queries_json: {"path", "sha256", "model"?}` (sha256 of the exact file bytes,
  `model` omitted when absent).
- Markdown report header adds a bullet warning that the evaluated queries are
  **NOT** the dataset queries, with `query_mode`, file path, sha256 and
  generator model; CLI stdout prints the same warning line.
- Without the flag, none of these fields/lines appear and reports/metrics are
  byte-compatible with the existing behavior (committed `v2-baseline.*` is not
  regenerated).

```
openlore-evals -cases internal/evals/datasets/v2 -queries-json /path/frozen.json \
  -out /tmp/opencode/v2-frozen -name v2-frozen -systems A,B,C -format json,md
```

## Systems

- **A — no memory**: baseline that runs no seeding/retrieval and returns empty
  results. Recall@1/Recall@3/Recall@10, MRR, nDCG@10, latency, context and
  leaks are all zero.
- **B — FTS5 only**: fresh main and forbidden banks with an **explicitly cleared
  embedding config** and a Store without an embedder. Retrieval uses only the engine lexical
  FTS5/BM25 path; no model is instantiated or loaded.
- **C — hybrid**: a single embedder is loaded lazily once for the whole run
  (only when system C is selected). Each main bank gets the active embedding
  config (the registered model selected by `-model`; default
  `ibm-granite/granite-embedding-97m-multilingual-r2`, dim 384; alternative
  `intfloat/multilingual-e5-small`) before seeding, so chunks
  and memories are embedded; retrieval uses FTS5 + exact cosine + RRF. The
  forbidden bank has its embedding config explicitly cleared and is never queried. The runner wraps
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
shared by memory and KB lexical search (systems B and C). In V1, `kb_chunks`
FTS indexes chunk text only; document `title` and `heading_path` are not
FTS-indexed.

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

Build and run (current default dataset/name; v1 is archive):

```sh
CGO_ENABLED=0 go build -o /tmp/opencode/openlore-evals ./cmd/openlore-evals

OPENLORE_MODEL_CACHE=/tmp/opencode/openlore-models \
  GOMAXPROCS=2 TMPDIR=/tmp/opencode \
  /tmp/opencode/openlore-evals \
  -cases internal/evals/datasets/v1.1/cases.jsonl \
  -out internal/evals/reports -name v1.1-baseline \
  -systems A,B,C -format json,md
```

Flags and defaults:

| Flag | Default | Meaning |
| --- | --- | --- |
| `-cases` | `internal/evals/datasets/v1.1/cases.jsonl` | Dataset JSONL path, comma list, or directory with `manifest.json` |
| `-out` | `internal/evals/reports` | Output directory |
| `-name` | `v1.1-baseline` | Report base filename (without extension); empty or `-run-id` derives the v3 run-id |
| `-systems` | `A,B,C` | Comma-separated systems from `A`, `B`, `C` |
| `-model` | `ibm-granite/granite-embedding-97m-multilingual-r2` | Registered embedding model id for system C (`intfloat/multilingual-e5-small` remains selectable for historical v1/v1.1/v2 only; rejected for evals@v3) |
| `-model-cache` | `OPENLORE_MODEL_CACHE`, else user cache | Real embedder model cache dir |
| `-format` | `json,md` | Comma-separated report formats (`json`, `md`) |
| `-queries-json` | — (unset) | Optional frozen queries JSON overriding every case query (`query_mode=frozen-json`) |
| `-repeat` | `1` | Run the suite N times and report determinism of quality/gate metrics (latency excluded) |
| `-validate` | `false` | Validate dataset schema, manifest per-file `sha256`/`cases` and run the reference oracle; writes no report, loads no model |
| `-run-id` | `false` | Write reports as `<dataset>@<version>-<YYYYMMDDThhmmZ>-<sha7>` from the manifest and commit |
| `-h`, `--help` | — | Print usage |

Outputs are `<out>/<name>.json` and/or `<out>/<name>.md`. With `-run-id` (or an
empty `-name`) the base name is
`evals@v3-<YYYYMMDDThhmmZ>-<sha7>` (for manifest `dataset: evals`,
`version: v3`, where `sha7` is the engine commit short SHA). Existing `-name`
behavior is unchanged for v1/v1.1/v2 compatibility. The CLI exits non-zero
if any selected system reports leaks (reports are still written), or on
configuration/runtime errors. Unknown `-model` ids fail before running with
the registered model list; prefetch a non-default model once with
`openlore model pull --model <id>`. Baseline command used (run from a clean tree and
output copied verbatim to the committed paths):

`TMPDIR=/tmp/opencode OPENLORE_MODEL_CACHE=/tmp/opencode/openlore-models GOMAXPROCS=2 CGO_ENABLED=0 go run ./cmd/openlore-evals -cases internal/evals/datasets/v1.1/cases.jsonl -out /tmp/opencode/v11-baseline-out -name v1.1-baseline -systems A,B,C -format json,md`

Historical v1 archive reproduction uses `-cases internal/evals/datasets/v1/cases.jsonl
-name v1-baseline`; do not overwrite the archived v1 reports.

## Metrics

For each ranking case, `expected` is the list of resolved expected refs and
`returned` is the ordered top-10 list of returned items with their identity
sets.

- **Recall@1 / Recall@3 / Recall@10** — `matched expected refs / expected
  refs`, where an expected ref is matched if any returned item within the first
  1 / 3 / 10 positions intersects its resolved ID set.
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
- **Context tokens mean / p50 / p95** — mean and nearest-rank percentiles
  (p50, p95) of per-case `ceil(total returned text runes / 4)` estimates. The
  tokens/query convention is documented as `chars/4` (`ceil(runes/4)`).
- **noise@10** — deterministic top-10 noise: mean number of top-10 returned
  items that match no expected ref, over ranking cases (out-of-corpus and
  `expect_empty` cases are excluded). Lower is better.
- **`memory_get_context` context budget** — efficiency-context memory cases
  also call `Store.GetContext` after retrieval and count a gate violation when
  the packed context estimate `ceil(runes(Context)/4)` exceeds the bank
  `retrieval.context_tokens` budget (800). `context_budget_violations` must be
  0; `context_budget_cases` is the number of checked cases.
- **Ingest throughput** — seeded `seed.main` + `seed.forbidden` record count
  divided by the real seeding wall time across evaluated systems (`ingest`
  metadata).
- **Peak RSS** — runner process `VmHWM` read once from `/proc/self/status` at
  run end (after all repeats/model load), reported in bytes and MiB
  (`peak_rss_bytes`, `peak_rss_mib`; 0 where `/proc/self/status` is
  unavailable). Both ingest t/s and peak RSS are recorded in the report and
  must be copied into the committed suite `HISTORY.md` baseline rows (for
  evals@v3: `internal/evals/reports/evals-v3/HISTORY.md`).
- **Cost** — always `cost_usd: 0` (retrieval-only; no paid API or LLM judge).

Aggregation is `overall`, `by_category` (fixed eight categories),
`by_language` (primary `lang`), `by_language_category`, `cross_lingual` (cases
where `query_lang` and `evidence_lang` are both present and differ) and
`cross_lingual_by_category`. Cross-lingual cases are also part of `overall` and
`by_language`.

### Headline and claim rules

For memory and cross-lingual results, support claims with **MRR and nDCG@10**
and **Recall@1/Recall@3**, together with the expanded-pool **Recall@10**;
do not cite the historically saturated v1 Recall@10 as headroom evidence.
Recall@10 on v1.1 is measured over >10 memory/chunk candidates and reported for
completeness.

### Out-of-corpus rule

Cases with `expected_ids: []` and `out_of_corpus: true` have no relevant target.
They are **excluded from Recall@1 / Recall@3 / Recall@10 / MRR / nDCG@10
aggregation** (the group `ranking_cases` count excludes them and no pass is
invented). They remain included in `leaks`, latency p50/p95 and context size
mean/p50 because isolation, cost and delivered context are still observable.
The report records `out_of_corpus_cases` so the excluded count is explicit.
Out-of-corpus cases contribute no rejection metric in V1.

## Report format

JSON (`schema_version: 1`):

- `metadata`: `generated_at` (UTC RFC3339), `openlore_commit`,
  `openlore_dirty`, `model` (`name`, `dim`, `file`), `dataset` (`path`,
  `sha256`, `cases`, `by_origin`, `by_language`, `by_category`,
  `cross_lingual`, `out_of_corpus`, and for v3: `name`, `version`, `suite`,
  `manifest_path`, `manifest_sha256`, per-file `files[].sha256`, `by_set`,
  `by_difficulty`), selected `systems` order, `retrieval`
  (`top_k`, `context_tokens` shared by B/C main banks), `runtime_seconds`,
  `ingest` (`items`, `seconds`, `items_per_second`), `peak_rss_bytes`,
  `peak_rss_mib`, `cost_usd`; optional `run_id`,
  `query_mode`/`queries_json` only when `-queries-json` is used, and
  `determinism` only when `-repeat >= 2` (`repeats`, `identical`,
  `metrics_sha256`[] per repeat, `diffs`[] when not identical; quality/gate/
  context metrics compared with latency zeroed; no per-case payloads).
  `openlore_dirty` checks tracked changes only (`git status --porcelain
  --untracked-files=no`), so unrelated untracked scratch files do not mark a run
  dirty. `model.file` is empty for runs without system C (A-only or B-only).
- `systems.<A|B|C>`: `overall`, `by_category`, `by_language`,
  `by_language_category` (primary language -> category -> metrics),
  `cross_lingual`, and `cross_lingual_by_category`; every metrics object
  contains `cases`, `ranking_cases`, `out_of_corpus_cases`, `recall_at_1`,
  `recall_at_3`, `recall_at_10`, `mrr`, `ndcg_at_10`, `leaks`,
  `latency_ms_p50`, `latency_ms_p95`, `context_tokens_mean`,
  `context_tokens_p50`, `context_tokens_p95`, `noise_at_10_sum`,
  `noise_at_10_mean` (plus v2/v3 gate/counter fields). `by_set` is a sibling
  map under `systems.<X>.by_set` (set name -> metrics), not a field inside each
  metrics object; metadata `by_set` separately holds dataset case counts per
  set.

Markdown renders metadata (including the shared retrieval config, ingest,
peak RSS, cost and determinism), an overall A/B/C table with Recall@1/3/10,
isolation leak totals, a **Speed, tokens & cost** table (latency p50/p95,
tokens/query mean/p50/p95, noise@10 mean), B vs C tables with Recall@1/3/10 by
category, by language, cross-lingual, **per-system language x category tables**
(including cross-lingual by category), a determinism section when repeated,
and metric notes. The baseline reports were generated by the runner, not
hand-edited.

## evals@v3 runner support (dataset rules: `datasets/v3/README.md`)

The runner accepts the additive v3 suite without changing v1/v1.1/v2 loading:

- **Sets** — v3 report grouping order is `retrieval-core`, `temporal`,
  `updates-lineage`, `isolation-scope`, `efficiency-context`; legacy v2 names
  `updates` and `isolation` remain valid. Categories stay the fixed eight.
- **Case schema** — one optional v3 field: `difficulty` enum `easy|medium|hard`
  (optional, no metric attached beyond the dataset `by_difficulty` count). No
  other case fields are added.
- **Manifest** — a v3 `manifest.json` (`dataset: evals`, `version: v3`) may
  declare `sha256` and `cases` per file; `-validate` and the runner reject
  mismatched hashes/counts. Report metadata records `suite: evals@v3`,
  manifest path/sha256 and per-file sha256.
- **Mandatory metrics** — every report carries quality, speed (search p50/p95,
  total runtime, ingest t/s, peak RSS), tokens/query mean/p50/p95 (chars/4),
  noise@10 and `cost_usd: 0`. Single-run reports keep their existing `-name`
  outputs and omit `determinism`.
- **Determinism** — `-repeat N` runs the suite N times on fresh temp DBs with
  the model loaded once; `metadata.determinism` reports `identical` and exact
  per-case diff paths without duplicating per-case payloads. The comparison
  covers rankings, ordered returned-ID digests, leaks, hard gates, context
  tokens and noise@10; **latency is never compared** (it always varies).
  `runtime_seconds` and `ingest` aggregate all repeats. Default `1` is for
  ad-hoc runs; the evals@v3 baseline/gate run is mandatory with `-repeat 2`.
- **Validate / reference oracle** — `-validate` validates schema, unique IDs,
  manifest hashes/counts, `expected_ids ∩ forbid_refs = ∅`,
  `forbid_refs ⊆ seed.main` memory refs, `expect_empty ⇒ expected_ids = ∅`,
  `as_of` only on memory, complete language pairs and the difficulty enum, then
  runs an ideal retriever returning exactly `expected_ids` minus `forbid_refs`:
  ranking cases must score Recall@10 = MRR = nDCG@10 = 1.000 (single-expected
  cases also Recall@1/3 = 1.000) with 0 leaks; the oracle also asserts the
  hard gates (as_of accuracy on cases with expected IDs, lineage chain
  integrity, expect_empty abstention).
- **Run-id naming** — `-run-id` (or empty `-name`) writes
  `<dataset>@<version>-<YYYYMMDDThhmmZ>-<sha7>.{json,md}`; for evals@v3 this is
  `evals@v3-<timestamp>-<sha7>` where `sha7` is the engine commit short SHA.
- **Embedder (D2)** — system C default is `internal/modelregistry`'s
  `ibm-granite/granite-embedding-97m-multilingual-r2` fp32 (`onnx/model.onnx`);
  metadata records the embedder model id, dim and actual ONNX file. Evals@v3
  rejects `intfloat/multilingual-e5-small`. Configure the model cache with
  `OPENLORE_MODEL_CACHE`; weights are never committed.
- **efficiency-context scope** — same ranking/leak rules as the other sets,
  plus tokens/query mean/p50/p95 (chars/4) and noise@10 from the existing
  delivered top-k/top-10 computation, plus the `memory_get_context`
  context-budget assertion (`Store.GetContext` packed tokens <=
  `retrieval.context_tokens`; `context_budget_violations` must be 0). Latency
  is measured/reported but is not a gate. No new per-case mode field is
  needed.
- **Reports** — committed evals@v3 reports live under
  `internal/evals/reports/evals-v3/` as immutable `<run-id>.{json,md}`, with an
  append-only `HISTORY.md` (newest row at the bottom). Each reported number
  must come from a committed report produced by a committed runner.
- **v3 legend notes** — `expected_fail` is not used in evals@v3 to hang a case
  off gate (if one ever appears it is a documented non-gate gap and does not
  count as a negative); `as_of_accuracy` counts only cases with non-empty
  `expected_ids`, while `expect_empty` cases with `as_of` are covered by
  abstention. `abstention_leaks` counts only `expect_empty` cases;
  `out_of_corpus` cases are excluded from ranking and are not
  abstention-gated (they remain included in leaks, latency and context).

## Baseline results (v1.1)

Committed reports are `internal/evals/reports/v1.1-baseline.json` and
`internal/evals/reports/v1.1-baseline.md`, generated by the runner (not hand-edited).
Historical committed reports keep the generated metadata paths from when they were
produced (for example `evals/datasets/...` and `evals/reports/...`); do not edit
committed reports to rewrite those paths. The v1 files (`v1-baseline.{json,md}`,
`internal/evals/datasets/v1/cases.jsonl`) are frozen historical archives.

Run metadata:

- Date (UTC): `2026-12-21T22:20:28Z`
- OpenLore commit: `0cebdc6eed039eefcc99b995619606372266a365` (`dirty: false`;
  reports committed right after this code commit)
- Model: `intfloat/multilingual-e5-small`, dim 384, loaded file
  `onnx/model.onnx` (fp32 pure-Go Hugot/GoMLX; historical baseline produced
  when e5 was the default)
- Dataset: `internal/evals/datasets/v1.1/cases.jsonl` sha256
  `5e708f82942c333db978e46d419dfaffa1389875274a837294f111012ddcbaf5` (70 cases,
  66 ranking + 4 out-of-corpus)
- Shared B/C retrieval config: `top_k=10`, `context_tokens=800` (recorded in
  report metadata `retrieval`)
- Runtime: 310.68 s wall clock on the baseline host with `GOMAXPROCS=2`, model
  cache reused from `OPENLORE_MODEL_CACHE=/tmp/opencode/openlore-models`
  (no download). All systems: **isolation leaks = 0** (A=0, B=0, C=0).

### Overall

| System | Cases | Ranking | Out-of-corpus | Recall@1 | Recall@3 | Recall@10 | MRR | nDCG@10 | Leaks | Latency p50 (ms) | Latency p95 (ms) | Context mean | Context p50 |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| A | 70 | 66 | 4 | 0.000 | 0.000 | 0.000 | 0.000 | 0.000 | 0 | 0.000 | 0.000 | 0.0 | 0.0 |
| B | 70 | 66 | 4 | 0.659 | 0.758 | 0.803 | 0.716 | 0.737 | 0 | 2.896 | 8.531 | 399.8 | 166.0 |
| C | 70 | 66 | 4 | 0.750 | 0.909 | 0.939 | 0.833 | 0.859 | 0 | 194.587 | 323.020 | 474.8 | 172.0 |

### B vs C by language

| Group | Cases (ranking) | R@1 B | R@1 C | R@3 B | R@3 C | R@10 B | R@10 C | MRR B | MRR C | nDCG@10 B | nDCG@10 C |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| en | 22 (22) | 0.773 | 0.864 | 0.773 | 0.909 | 0.773 | 0.955 | 0.773 | 0.895 | 0.773 | 0.910 |
| es | 48 (44) | 0.602 | 0.693 | 0.750 | 0.909 | 0.818 | 0.932 | 0.687 | 0.802 | 0.719 | 0.834 |

### Cross-lingual B vs C

| Group | Cases (ranking) | R@1 B | R@1 C | R@3 B | R@3 C | R@10 B | R@10 C | MRR B | MRR C | nDCG@10 B | nDCG@10 C | Leaks B | Leaks C | p50/p95 B (ms) | p50/p95 C (ms) | Ctx mean/p50 B | Ctx mean/p50 C |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| cross-lingual | 15 (15) | 0.267 | 0.467 | 0.267 | 0.933 | 0.333 | 1.000 | 0.280 | 0.702 | 0.292 | 0.778 | 0 | 0 | 3.550 / 6.770 | 172.498 / 1836.860 | 33.9 / 13.0 | 164.1 / 161.0 |

### B vs C by category

| Group | Cases (ranking) | R@1 B | R@1 C | R@3 B | R@3 C | R@10 B | R@10 C | MRR B | MRR C | nDCG@10 B | nDCG@10 C |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| hechos_directos | 8 (8) | 0.500 | 0.750 | 0.625 | 1.000 | 0.625 | 1.000 | 0.562 | 0.854 | 0.579 | 0.891 |
| detalles_exactos | 8 (8) | 0.750 | 0.875 | 0.750 | 1.000 | 0.750 | 1.000 | 0.750 | 0.938 | 0.750 | 0.954 |
| decisiones | 7 (7) | 0.857 | 0.857 | 0.857 | 1.000 | 1.000 | 1.000 | 0.886 | 0.929 | 0.912 | 0.947 |
| temporal_contradiccion | 6 (6) | 0.667 | 0.667 | 0.667 | 1.000 | 0.667 | 1.000 | 0.667 | 0.833 | 0.667 | 0.877 |
| continuidad | 6 (6) | 0.833 | 0.833 | 0.833 | 0.833 | 0.833 | 1.000 | 0.833 | 0.867 | 0.833 | 0.898 |
| procedencia | 5 (5) | 1.000 | 0.400 | 1.000 | 0.600 | 1.000 | 0.600 | 1.000 | 0.500 | 1.000 | 0.526 |
| aislamiento | 5 (5) | 0.800 | 1.000 | 0.800 | 1.000 | 0.800 | 1.000 | 0.800 | 1.000 | 0.800 | 1.000 |
| kb | 25 (21) | 0.452 | 0.690 | 0.714 | 0.857 | 0.810 | 0.905 | 0.597 | 0.783 | 0.649 | 0.812 |

All splits have leaks B=0 and C=0.

Hybrid C improves overall Recall@1/3/10 from 0.659/0.758/0.803 (B) to
0.750/0.909/0.939 (C), MRR from 0.716 to 0.833 and nDCG@10 from 0.737 to 0.859.
The honest headline for memory and cross-lingual retrieval is carried by
MRR/nDCG@10 and Recall@1/3: in cross-lingual cases C reaches Recall@1=0.467,
Recall@3=0.933, Recall@10=1.000, MRR=0.702 and nDCG@10=0.778 versus B's
0.267/0.267/0.333, MRR=0.280, nDCG@10=0.292. Recall@10 alone is close to
saturated in cross-lingual (1.000) and should not be used as the sole quality
claim; the expanded v1.1 pool makes Recall@10 non-trivial overall (0.939 for C,
0.803 for B). Category `procedencia` is a useful counterexample: with hard
negatives B keeps 1.000 across recall cutoffs while C drops to
Recall@1/3/10=0.400/0.600/0.600 and MRR/nDCG 0.500/0.526, showing that RRF and
semantic neighbors can pull plausible distractors ahead of the target. These
numbers are a reproducible directional baseline on one host, not a powered or
production guarantee.

### Caveats and methodology notes

- **Latency is host/load dependent.** Latency numbers are single-host CPU
  observations (`GOMAXPROCS=2`, cold DB per run, no warmup, model loading
  excluded) and vary with host load, disk and cache state; compare B vs C only
  as relative / order-of-magnitude guidance, not production latency targets.
- **Context size is delivered top-10 estimated text, not the bank cap.**
  `context_tokens_mean`/`p50`/`p95` estimate the returned top-10 text as
  `ceil(total runes / 4)` (chars/4); `noise_at_10_mean` counts non-relevant
  top-10 items. They are **not** the bank `retrieval.context_tokens`
  cap used by `memory_get_context` (the `context_tokens=800` config only caps
  context packing); KB top-10 chunks can therefore exceed 800 estimated tokens.
  `memory_get_context`'s explicit `tokens` argument overrides the bank default
  and has no hard ceiling (only positive validation). Efficiency-context memory
  cases separately assert the packed `memory_get_context` context stays within
  the bank `retrieval.context_tokens` budget (chars/4 estimate).
- **Synthetic lexical overlap.** Own queries and evidence are handcrafted and
  often share vocabulary; the dataset is directional and not statistically
  powered. Beauty is 20 adapted queries (4 out-of-corpus).
- **Leaks are a regression check, not a rejection metric.** `leaks=0` verifies
  that returned identities never belong to the separate forbidden bank; the
  forbidden bank is never queried during retrieval. Out-of-corpus cases have
  `expected_ids: []` and no rejection metric/pass-fail in V1.
- **Passage memoization.** Identical passage texts within a run (for example
  the same Beauty chunks seeded in 20 isolated cases) are embedded once by an
  exact-text memo wrapper; queries are never cached and always call the real
  model. Because batching/floating-point grouping could differ in theory if
  identical passages were embedded separately in different batches, the memo
  fixes one batch grouping for the run; retrieval scores remain E5 outputs and
  query latency is still measured on the real embedder. See
  `internal/evals/cache.go`.
- **Combined A,B,C runs load the model once.** When C is selected in a combined
  A,B,C run, the model is initialized once at run start (before the A/B/C
  loops, i.e. before system B runs); B's retrieval path never touches the
  embedder (it uses a Store without an embedder) and A uses no store. For runs
  without C, `metadata.model.file` is empty (default name/dim only).
- **KB lexical indexing scope.** `kb_chunks` FTS5 indexes chunk `text` only;
  document `title` and `heading_path` are not FTS-indexed in V1.
- **Beauty attribution.** `internal/evals/datasets/beauty-kb/` records only minimal
  provenance (`beauty-chat-agent`, `knowledge/activos/*.md`); no source URL or
  commit hash was preserved with the original adaptation. If that provenance
  becomes available it should be added to `ATTRIBUTION.md` and this README.

### Historical v1 note

`internal/evals/datasets/v1/cases.jsonl`, `internal/evals/reports/v1-baseline.json` and
`internal/evals/reports/v1-baseline.md` are frozen archives and must not be modified.
In v1, memory cases had 2–3 seeds and the 6 own KB cases had 2–3 chunks, so
top-10 results covered the candidate pool and Recall@10 was saturated/trivial
(e.g. B 0.803, C 0.970 overall). v1.1 keeps the same cases and expands pools
>10; its reports are the current baseline and include Recall@1/3/10. The
archived v1 reports do not have `recall_at_1`/`recall_at_3`; schema_version 1
remains backward-compatible because the fields are additive for new reports.

## Tests

`CGO_ENABLED=0 go test ./...` is offline, deterministic and fast; no real model
or network is used. Tests cover:

- dataset validation (schema, unique IDs, refs/headings, categories, languages,
  cross-lingual pairs, out-of-corpus rules), the committed 70-case v1.1 dataset
  composition vs v1, memory pool >=11 seeds and KB pool >10 chunks after tag
  filtering, no duplicate case/ref IDs, expected/forbidden resolution including
  headings, plus Beauty docs/attribution;
- metric functions (ComputeRanking Recall@1/3/10/MRR/nDCG, cutoffs at rank
  boundaries, nearest-rank percentiles, context token estimation, aggregation
  by category/language/cross-lingual, out-of-corpus exclusion);
- leak detection helper and aggregation leak counting;
- runner smoke on a tiny fixture for A/B/C with a fake embedder, B never
  calling the model loader, A never loading/storing, ref resolution and clear
  missing-ref/missing-heading errors, JSON + Markdown report writing with
  Recall@1/3/10 fields and columns;
- CLI flag/help/defaults (v1.1 dataset and `v1.1-baseline` name), a B-only
  CLI run, and directory manifest / comma-separated multi-file `-cases`.
- V2 dataset manifest/composition, V2 validation rules (as_of, validity
  windows, statuses, supersedes refs, forbid refs, chain refs, expected_fail,
  expect_empty), real B-only V2 run gates/lineage/as_of, fake-embedder A/B/C V2
  fixture (including context lineage and expected-fail), and V2 aggregation.
- Frozen query override parsing/validation (invalid JSON, missing/unknown/empty
  ids, unreadable file), override applied to B and C queries, metadata
  `query_mode`/`queries_json` with path/sha256/model, Markdown header warning,
  and unchanged reports when the flag is absent; CLI help/run/invalid flag.
- Frozen query-writer file validation: exact 71 v2 case ids, metadata
  (model, prompt sha256, timestamp, zero fallbacks), 2–5 word/<=120 char query
  rules, and consistency with `loadFrozenQueries`.
- evals@v3 harness: v3/legacy set and difficulty validation, noise@10 and tokens
  p95 aggregation, `-repeat` determinism (identical + diff path), manifest
  per-file sha256/cases validation, reference oracle (valid, forbidden-ref
  subtraction, abstention errors), run-id formatting/derivation, granite/e5
  evals@v3 embedder metadata and rejection, plus CLI `-validate`, `-run-id`,
  empty `-name` derivation and repeat output.

## Known limits

- Retrieval-only: no answer generation, LLM judge, reranker, HTTP or
  multi-turn agent evaluation; `contains`/`equals` are not scored in V1.
- Own cases are handcrafted synthetic scenarios (50) and the Beauty slice is 20
  adapted queries (4 out-of-corpus excluded from ranking); results are a
  directional baseline, not statistically powered.
- Baseline latency/context are single-host, single-run observations with
  `GOMAXPROCS=2`, cold DB per run, no warmup, and all 10 Beauty docs seeded per
  Beauty case; they are not production latency targets. See caveats above.
- Lexical search splits natural-language queries into quoted tokens with `OR`
  and relies on FTS5 BM25; no stemming/stopword removal beyond SQLite unicode61
  and no semantic query expansion outside E5 embeddings.
- KB lexical search indexes chunk text only (not title/heading_path) in V1.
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
