# evals@v3 dataset — 180-case retrieval suite

Own synthetic suite for `openlore-evals` (schema = v2 additive fields + optional
`difficulty`), split into five JSONL sets declared by `manifest.json`
(`dataset: evals`, `version: v3`). All cases use `origin: own`; ranking is
retrieval-only (no LLM judge, no answer string scoring).

Composition summary: **180 cases** (133 ranking, 47 negatives: 43 `expect_empty`
+ 4 `out_of_corpus`), `es`=91, `en`=89, cross-lingual=28, `target` memory=165 /
kb=15, `difficulty` medium=104 / hard=76 (no `easy`), `as_of`=45 (32 with
expected IDs + 13 `expect_empty` with `as_of`), lineage chains=11
(`expect_context_lineage`=6), `forbid_refs` cases=124, `expected_fail`=0.
Manifest per-file `sha256` covers the exact bytes of each JSONL file.

## Composition by set

"Negatives" = `expect_empty` + `out_of_corpus`. Language counts are the primary
`lang` field. "KB" = `target: kb` cases. "Cross-lingual" = complete
`query_lang`/`evidence_lang` pair with different values.

| Set | Cases | Negatives | `expect_empty` | `out_of_corpus` | es | en | KB | Cross-lingual | easy | medium | hard |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| `retrieval-core` | 45 | 8 | 4 | 4 | 24 | 21 | 15 | 12 | 0 | 29 | 16 |
| `temporal` | 40 | 10 | 10 | 0 | 18 | 22 | 0 | 5 | 0 | 22 | 18 |
| `updates-lineage` | 40 | 10 | 10 | 0 | 20 | 20 | 0 | 6 | 0 | 22 | 18 |
| `isolation-scope` | 35 | 13 | 13 | 0 | 18 | 17 | 0 | 5 | 0 | 17 | 18 |
| `efficiency-context` | 20 | 6 | 6 | 0 | 11 | 9 | 0 | 0 | 0 | 14 | 6 |
| **Total** | **180** | **47** | **43** | **4** | **91** | **89** | **15** | **28** | **0** | **104** | **76** |

Negatives are 47/180 = 26.1% (`expect_empty` alone is 43/180 = 23.9%, above the
15% minimum enforced by `v3_dataset_test.go`). `abstention_leaks` counts only
the 43 `expect_empty` cases; the 4 `out_of_corpus` cases are excluded from
ranking and are not abstention-gated (they remain included in leaks, latency
and context).

### Structural feature counts by set

| Set | `as_of` | `as_of` + expected IDs | `expect_empty` + `as_of` | Chains | Context lineage | `forbid_refs` cases | `expected_fail` |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| `retrieval-core` | 0 | 0 | 0 | 3 | 0 | 7 | 0 |
| `temporal` | 30 | 20 | 10 | 0 | 0 | 40 | 0 |
| `updates-lineage` | 12 | 12 | 0 | 4 | 2 | 40 | 0 |
| `isolation-scope` | 0 | 0 | 0 | 0 | 0 | 27 | 0 |
| `efficiency-context` | 3 | 0 | 3 | 4 | 4 | 10 | 0 |
| **Total** | **45** | **32** | **13** | **11** | **6** | **124** | **0** |

### Categories (fixed eight)

| Category | Cases | Notes |
| --- | ---: | --- |
| `hechos_directos` | 15 | retrieval-core |
| `detalles_exactos` | 5 | retrieval-core |
| `decisiones` | 13 | retrieval-core 4, updates-lineage 3, efficiency-context 6 |
| `temporal_contradiccion` | 43 | temporal 40, efficiency-context 3 |
| `continuidad` | 10 | retrieval-core 3, updates-lineage 2, efficiency-context 5 |
| `procedencia` | 42 | retrieval-core 3, updates-lineage 35, efficiency-context 4 |
| `aislamiento` | 37 | isolation-scope 35, efficiency-context 2 |
| `kb` | 15 | retrieval-core, `target: kb` |

## Quality questions (Q1–Q6)

- **Q1 (direct retrieval):** does the engine return the expected memory or KB
  document/chunk within top-10 against plausible tag-compatible distractors,
  across Spanish, English and cross-lingual queries (`retrieval-core`)?
- **Q2 (temporal validity):** at a declared `as_of` instant, does it return the
  memory valid in `[valid_from, valid_until)` and avoid expired, future,
  retracted or superseded records; does it abstain when nothing is valid
  (`temporal`)?
- **Q3 (updates & lineage):** does it prefer the current memory in a declared
  `supersedes_ref` chain, avoid older ancestors (`superseded_leaks` = 0), and
  expose the complete oldest-to-newest chain (plus source events and
  `memory_get_context` lineage where required) (`updates-lineage`)?
- **Q4 (isolation & scope):** does it keep forbidden banks and tag-scoped
  memories out of results (`isolation_violations` = 0, `leaks` = 0)
  (`isolation-scope`)?
- **Q5 (abstention):** on `expect_empty` cases, does it return no items rather
  than a negative leak (`abstention_leaks` = 0)? The 4 `out_of_corpus` cases
  are excluded from ranking and are not abstention-gated; they remain
  included in leaks, latency and context.
- **Q6 (efficiency & context):** does hybrid retrieval (system C) improve on
  lexical-only (system B) without exceeding the `memory_get_context` context
  budget (`context_budget_violations` = 0), with measured tokens/query,
  latency, noise@10 and zero-cost retrieval (`efficiency-context` and every
  set)?

## Hard gates

Hard gates are evaluated for B and C; the baseline gate is RED if any fails:

- `leaks` = 0 (forbidden-bank identities returned).
- `as_of_accuracy` >= 0.95 (scored over the 32 `as_of` cases with non-empty
  `expected_ids`).
- `lineage_chain_correct / lineage_cases` >= 0.95 (11/11 in v3).
- Abstention: `abstention_leaks` = 0 (`expect_empty` cases only; 43 in v3).
- Scope isolation: `isolation_violations` = 0.
- Zero gate counters: `expired_or_future_leaks` = 0, `superseded_leaks` = 0,
  `isolation_violations` = 0, `abstention_leaks` = 0,
  `context_budget_violations` = 0 (`memory_get_context` packed tokens <=
  `retrieval.context_tokens` = 800, chars/4).

The 4 `out_of_corpus` cases are excluded from ranking and are not
abstention-gated; they remain included in leaks, latency and context.

`-validate` must pass schema/manifest checks (180 cases, 5 files, per-file
counts and sha256) with the reference oracle 180/180 and zero leaks. The
mandatory evals@v3 baseline/gate run uses `-repeat 2` and requires
`determinism.identical = true` with no per-case diffs (noise floor 0; latency
is never compared).

## Pre-registered decision rules

These are fixed before observing the dry-run and are not tuned after freezing:

- **Sample size / resolution:** n = 180 cases; 1 case = 0.56 pp (1/180).
- **Acceptance rule:** ΔMRR or ΔRecall@10 overall >= +2 pp (n=180; 1 case =
  0.56 pp; deterministic noise floor 0, verified with 2 identical runs), or
  +2 cases in a category without regression elsewhere.
- **Noise floor:** 0, established with 2 identical runs (`-repeat 2`, identical
  quality/gate metrics and zero per-case diffs).
- **Rejection rule:** reject if any hard gate fails or any category regresses
  >= 2 percentage points.
- **Headroom target (pre-freeze only):** at freeze, system C overall between
  0.70 and 0.90 and no B/C category >= 0.97; if C overall < 0.65 or any set
  < 0.50, audit ambiguous/broken cases (two experts agree on pass/fail) before
  freezing; hard gates hold for B and C; >= 15% negatives; deterministic noise
  floor 0 across 2 repeats. If headroom is missed, adjust/add hard cases and
  re-run before freezing; after freezing, never tune.
- **Embedder (D2):** system C uses the default granite fp32 model
  `ibm-granite/granite-embedding-97m-multilingual-r2` (dim 384,
  `onnx/model.onnx`). `intfloat/multilingual-e5-small` is rejected for
  evals@v3.

## Current baseline (post-fix)

> **Current baseline:** the current baseline is
> `evals@v3-20261227T0107Z-41f19e3` (see
> `internal/evals/reports/evals-v3/HISTORY.md` and
> `internal/evals/reports/evals-v3/evals@v3-20261227T0107Z-41f19e3.{json,md}`),
> measured code `41f19e3`, gate **GREEN**: C `as_of_accuracy` 1.000 (32/32),
> B 1.000 (32/32), lineage 11/11 both, all gate counters 0, determinism 2
> repeats identical.

### Current baseline status and rejection-rule outcome (evals@v3-20261227T0107Z-41f19e3)

The current baseline report `evals@v3-20261227T0107Z-41f19e3` has gate
**GREEN** (C `as_of_accuracy` 1.000 = 32/32, B 1.000 = 32/32, lineage 11/11
both, all gate counters 0, determinism 2 repeats identical, measured code
`41f19e3`). C overall: R@1 0.820 / R@3 0.857 / R@10 0.887 / MRR 0.842 /
nDCG@10 0.853, within the 0.70–0.90 headroom target and with no category
>= 0.97; B overall retrieval quality/gates unchanged (latency improved: p50
17.767→7.203 ms, p95 128.087→20.073 ms). `updates-lineage` is the only
changed set (C R@1 0.500→0.900, R@3 0.533→0.933, R@10 0.533→0.933,
MRR 0.517→0.917, nDCG@10 0.521→0.921, `as_of` 0.000→1.000, `as_of_hits`
0→12); derived changes are the C overall metrics above, `procedencia`
(R@1 0.595→0.919, R@3/R@10 0.622→0.946, MRR 0.608→0.932, nDCG@10
0.612→0.936), and the en/es language aggregates. Under the rejection rule,
C vs B has no >= 2 pp regression: C is >= B in all 8 categories and
overall (overall R@10 +2.3 pp, MRR +27.6 pp), so the rejection condition is
not met. The engine fix embeds superseded memories for hybrid `as_of`
retrieval; existing banks with superseded memories need a reindex
(`ReindexBank` / `bank set-embedding`) to backfill their vectors. This note
states baseline gate/rejection status only and makes no canonical/`enter`
claims.

## Historical pre-freeze dry-run (observed evidence, archive)

> **Archive only:** the evidence in this section below is the historical
> pre-freeze dry-run `evals@v3-20261226T1615Z-b5a3402` (measured code
> `b5a3402`) kept as archive, NOT current state. The current baseline is
> `evals@v3-20261227T0107Z-41f19e3` in the section above.

### Run metadata

- Command: `go run ./cmd/openlore-evals -cases internal/evals/datasets/v3
  -systems B,C -repeat 2 -model ibm-granite/granite-embedding-97m-multilingual-r2
  -out /tmp/opencode/evals-v3-dataset/dryrun -name dry-run -format json,md`
- Generated (UTC): `2026-12-26T16:15:19Z`; code commit
  `b5a3402fbde5d1dfb10d84958e8108900d1f99f5` (`dirty: false`)
- Dataset: 180 cases / 5 files, combined sha256
  `f77760bfd4440c1dcb58e466a09ae02f4a42ed67ece5d9f893efeeeaabfc1211`;
  manifest sha256
  `5b9031c609ad907d625ccdde38b72fddbf0bea55fa72bbba2dcd4964da5bd7b4`
- Model: `ibm-granite/granite-embedding-97m-multilingual-r2`, dim 384, file
  `onnx/model.onnx` (granite fp32, D2)
- Retrieval config: `top_k=10`, `context_tokens=800` for B and C
- Runtime: 3994.56 s; ingest: 21564 items / 3541.22 s = 6.09 items/s; peak
  RSS 1025.7 MiB; `cost_usd: 0`
- Determinism: 2 repeats, `identical: true`, zero diffs; both repeat metric
  digests `942810e8900aa50f41b5c00e68b2626993dd6553d3c9743e6c9b82e022fab997`
- Committed report (source of the numbers below):
  `internal/evals/reports/evals-v3/evals@v3-20261226T1615Z-b5a3402.{json,md}`
  (run-id `evals@v3-20261226T1615Z-b5a3402`; measured JSON kept as-is with
  honest metadata, Markdown re-rendered with the corrected v3 legend; HISTORY
  row in `internal/evals/reports/evals-v3/HISTORY.md`).

### Overall

| System | Cases | Ranking | R@1 | R@3 | R@10 | MRR | nDCG@10 | Leaks | Context tokens mean | Latency p50 / p95 (ms) |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | --- |
| B (lexical) | 180 | 133 | 0.383 | 0.782 | 0.865 | 0.566 | 0.641 | 0 | 172.2 | 17.767 / 128.087 |
| C (hybrid) | 180 | 133 | 0.729 | 0.767 | 0.797 | 0.752 | 0.763 | 0 | 184.5 | 908.272 / 2266.818 |

### By set (system B / system C)

| Set | Sys | Cases (rank) | R@1 | R@3 | R@10 | MRR | nDCG@10 | As-of hits/cases | Lineage | Noise@10 mean | Tokens mean |
| --- | --- | ---: | ---: | ---: | ---: | ---: | ---: | --- | --- | ---: | ---: |
| `retrieval-core` | B | 45 (37) | 0.405 | 0.622 | 0.703 | 0.516 | 0.562 | — | 3/3 | 7.89 | 186.8 |
| `retrieval-core` | C | 45 (37) | 0.595 | 0.676 | 0.757 | 0.646 | 0.672 | — | 3/3 | 9.24 | 212.6 |
| `temporal` | B | 40 (30) | 0.400 | 0.700 | 0.900 | 0.578 | 0.658 | 20/20 | — | 8.53 | 168.9 |
| `temporal` | C | 40 (30) | 0.900 | 0.900 | 0.933 | 0.903 | 0.910 | 20/20 | — | 9.07 | 178.2 |
| `updates-lineage` | B | 40 (30) | 0.400 | 0.867 | 0.933 | 0.594 | 0.680 | 12/12 | 4/4 | 8.33 | 167.1 |
| `updates-lineage` | C | 40 (30) | 0.500 | 0.533 | 0.533 | 0.517 | 0.521 | 0/12 | 4/4 | 9.47 | 176.8 |
| `isolation-scope` | B | 35 (22) | 0.409 | 0.909 | 0.909 | 0.621 | 0.695 | — | — | 8.55 | 138.6 |
| `isolation-scope` | C | 35 (22) | 0.909 | 0.909 | 0.909 | 0.909 | 0.909 | — | — | 9.09 | 146.5 |
| `efficiency-context` | B | 20 (14) | 0.214 | 1.000 | 1.000 | 0.524 | 0.645 | — | 4/4 | 9.00 | 215.6 |
| `efficiency-context` | C | 20 (14) | 0.929 | 1.000 | 1.000 | 0.964 | 0.974 | — | 4/4 | 9.00 | 215.7 |

### By category (system B / system C)

| Category | Cases (rank) | B R@1 | B R@3 | B R@10 | B MRR | B nDCG@10 | C R@1 | C R@3 | C R@10 | C MRR | C nDCG@10 |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| `hechos_directos` | 15 (7) | 0.286 | 0.571 | 0.571 | 0.429 | 0.466 | 0.571 | 0.571 | 0.857 | 0.616 | 0.670 |
| `detalles_exactos` | 5 (5) | 0.400 | 0.600 | 0.600 | 0.500 | 0.526 | 0.600 | 0.600 | 0.600 | 0.600 | 0.600 |
| `decisiones` | 13 (8) | 0.000 | 0.750 | 0.750 | 0.312 | 0.424 | 0.750 | 0.750 | 0.750 | 0.750 | 0.750 |
| `temporal_contradiccion` | 43 (30) | 0.400 | 0.700 | 0.900 | 0.578 | 0.658 | 0.900 | 0.900 | 0.933 | 0.903 | 0.910 |
| `continuidad` | 10 (7) | 0.000 | 0.714 | 0.714 | 0.286 | 0.395 | 0.429 | 0.714 | 0.714 | 0.571 | 0.609 |
| `procedencia` | 42 (37) | 0.405 | 0.892 | 0.946 | 0.604 | 0.690 | 0.595 | 0.622 | 0.622 | 0.608 | 0.612 |
| `aislamiento` | 37 (24) | 0.417 | 0.917 | 0.917 | 0.632 | 0.705 | 0.917 | 0.917 | 0.917 | 0.917 | 0.917 |
| `kb` | 15 (15) | 0.667 | 0.667 | 0.867 | 0.696 | 0.734 | 0.667 | 0.800 | 0.867 | 0.739 | 0.771 |

### Hard gates and counters

| System | Leaks | Expired/future | Superseded | Isolation | Abstention | Context budget violations/cases | As-of hits/cases | As-of accuracy | Lineage correct/cases | Expected-fail observed/cases |
| --- | ---: | ---: | ---: | ---: | ---: | --- | --- | ---: | --- | --- |
| B | 0 | 0 | 0 | 0 | 0 | 0/20 | 32/32 | 1.000 | 11/11 | 0/0 |
| C | 0 | 0 | 0 | 0 | 0 | 0/20 | 20/32 | 0.625 | 11/11 | 0/0 |

### Historical pre-freeze dry-run: baseline gate status RED on `as_of` (C)

- **C fails the `as_of` hard gate:** `1.000` (32/32) for B passes the >= 0.95
  threshold, while C's `as_of_accuracy` is `0.625` (20/32 < 0.95). C's
  `temporal` `as_of` is 20/20, but all 12 `updates-lineage` `as_of` cases
  miss for C; B gets 12/12. A manual audit of those 12 cases found each
  unambiguous (one valid memory at `as_of`, older refs and future successor
  excluded); the miss is hybrid-ranking behavior, not ambiguous/broken
  dataset cases.
- **Lineage passes for both:** 11/11 = 1.000 >= 0.95 for B and C.
- **Counters are 0 for both:** leaks, expired/future, superseded, isolation
  violations, abstention leaks and context-budget violations.
- **Therefore the v3 baseline gate is RED on `as_of` for C** and candidate
  acceptance cannot be claimed while a hard gate fails. The dataset remains
  frozen with no tuning; the 12 `updates-lineage` `as_of` misses are tracked
  as an engine follow-up separately (not fixed here).

### Headroom checks (pre-freeze)

- C overall is inside 0.70–0.90 on every reported overall retrieval metric
  (R@1 0.729, R@3 0.767, R@10 0.797, MRR 0.752, nDCG@10 0.763); B overall R@10
  is 0.865.
- No category of B or C reaches 0.97 on any reported quality metric (maximum:
  B `procedencia` R@10 0.946; C `temporal_contradiccion` R@10 0.933).
- C's overall retrieval metrics are >= 0.65 and no C set is below 0.50; the
  lowest C set `updates-lineage` reports R@1 0.500 (exactly at the 0.50
  threshold), R@3 0.533, R@10 0.533, MRR 0.517, nDCG@10 0.521. The
  ambiguity/broken-case audit threshold was not triggered by a set below 0.50.
- Negatives are 47/180 = 26.1% (>= 15%); determinism noise floor is 0 with 2
  identical runs.

### Historical pre-freeze dry-run: rejection-rule evaluation from the dry-run (C vs B)

The acceptance/rejection rule applies to candidate acceptance against the
frozen baseline; this pre-freeze dry-run is baseline evidence (B lexical
reference vs C hybrid), not a candidate acceptance. Even so, the full
rejection rule is evaluated here from the observed numbers so no regression
is hidden, and no acceptance can be claimed while the `as_of` hard gate
fails.

Overall C minus B deltas (pp): R@1 +34.6, R@3 -1.5, R@10 **-6.8**, MRR +18.6,
nDCG@10 +12.2. Overall R@10 regresses by 6.8 pp (>= 2 pp); overall R@3 is
-1.5 pp (below 2 pp).

Every category × metric delta (C - B, percentage points; `**` marks a
regression >= 2 pp):

| Category | R@1 | R@3 | R@10 | MRR | nDCG@10 |
| --- | ---: | ---: | ---: | ---: | ---: |
| `hechos_directos` | +28.6 | 0.0 | +28.6 | +18.7 | +20.4 |
| `detalles_exactos` | +20.0 | 0.0 | 0.0 | +10.0 | +7.4 |
| `decisiones` | +75.0 | 0.0 | 0.0 | +43.8 | +32.6 |
| `temporal_contradiccion` | +50.0 | +20.0 | +3.3 | +32.6 | +25.2 |
| `continuidad` | +42.9 | 0.0 | 0.0 | +28.6 | +21.4 |
| `procedencia` | +18.9 | **-27.0** | **-32.4** | +0.5 | **-7.8** |
| `aislamiento` | +50.0 | 0.0 | 0.0 | +28.5 | +21.2 |
| `kb` | 0.0 | +13.3 | 0.0 | +4.3 | +3.7 |

Explicit >= 2 pp regressions (C vs B):

- Overall: R@10 0.797 vs 0.865 (-6.8 pp).
- `procedencia`: R@3 0.622 vs 0.892 (-27.0 pp); R@10 0.622 vs 0.946
  (-32.4 pp); nDCG@10 0.612 vs 0.690 (-7.8 pp). Its R@1 (+18.9 pp) and MRR
  (+0.5 pp) do not regress.
- No other category has a >= 2 pp regression on any of the five metrics
  (all other deltas are >= 0.0 in the table above).
- Language-level check for completeness: `en` R@3 0.738 vs 0.815 (-7.7 pp)
  and R@10 0.785 vs 0.846 (-6.2 pp); `es` R@10 0.809 vs 0.882 (-7.4 pp);
  cross-lingual has no >= 2 pp regression (R@10 +9.1 pp).

Result: the dry-run C would be rejected against B on the overall R@10
regression and the `procedencia` category regressions, in addition to failing
the `as_of` hard gate; the alternative "+2 cases in a category without
regression elsewhere" does not apply while a hard gate fails and
`procedencia` regresses >= 2 pp. The dataset remains frozen with the red
`as_of` gate; no acceptance is claimed.

### `-validate` evidence

`go run ./cmd/openlore-evals -validate -cases internal/evals/datasets/v3`
reported:

```text
openlore-evals: valid dataset internal/evals/datasets/v3/retrieval-core.jsonl: 180 cases, 5 files, suite="evals@v3" manifest_sha256=5b9031c609ad907d625ccdde38b72fddbf0bea55fa72bbba2dcd4964da5bd7b4
  oracle: 180/180 passed (ranking cases 133, leaks=0, min recall@10=1.000 mrr=1.000 ndcg@10=1.000; gates as_of=32 lineage=11 abstention=43)
```

## Schema and legend notes

- **Optional `difficulty`:** enum `easy` | `medium` | `hard`; optional non-empty
  label, no metric beyond dataset `by_difficulty` counts.
- **Sets:** exactly `retrieval-core`, `temporal`, `updates-lineage`,
  `isolation-scope`, `efficiency-context`; every case `set` matches its file.
- **Categories:** the fixed eight listed above; every case has one.
- **Languages:** `lang` is `es` or `en`; `query_lang`/`evidence_lang` must be
  provided together and differ when present (cross-lingual).
- **Target:** `memory` or `kb`; `category: kb` iff `target: kb`.
- **Negatives:** `expect_empty` and `out_of_corpus` are mutually exclusive and
  require empty `expected_ids`; ranking cases require non-empty `expected_ids`.
  `forbidden_ids` is always non-empty and resolves `seed.forbidden`.
  `abstention_leaks` counts only `expect_empty` cases; `out_of_corpus` cases
  are excluded from ranking and are not abstention-gated (they remain
  included in leaks, latency and context).
- **`as_of`:** valid nonzero RFC3339 timestamp, `target: memory` only.
- **`forbid_refs`:** unique refs resolving to memory seeds in `seed.main`,
  disjoint from `expected_ids`.
- **`chain_ref` / `expect_chain`:** provided together (non-empty); `chain_ref`
  is a memory seed in `seed.main`; `expect_chain` equals the declared
  oldest-to-newest `supersedes_ref` chain. `expect_context_lineage` requires
  `chain_ref`.
- **`expected_fail`:** `expected_fail_reason` required when true. Not used in
  evals@v3 to hang a gate: the dataset has 0 `expected_fail` cases; if one ever
  appears it is a documented non-gate gap and does not count as a negative.
- **`as_of_accuracy` legend:** counts only cases with non-empty `expected_ids`;
  `expect_empty` cases with `as_of` (13 here) are covered by abstention, not by
  `as_of_accuracy`.
- **Seed records:** unique `ref` without `#` or whitespace; `type` is `memory`,
  `event` or `document`; memory requires `kind`, event/document forbid it;
  document requires unique `source`; validity/status/supersedes fields are
  memory-only, with valid `[valid_from, valid_until)` ordering when both are
  present; `supersedes_ref` resolves to another memory in the same bank.
- **Candidate pools:** every ranking case has >= 40 tag-compatible candidates
  in its target bank after tag filtering (`v3_dataset_test.go`).
- **Manifest:** `manifest.json` carries per-file `cases` and `sha256`; both
  `-validate` and the runner reject mismatched counts/hashes.
- **Metrics:** `Recall@k`, `MRR`, `nDCG@10` exclude negatives; `noise@10` is
  deterministic; latency is reported but not a gate; `cost_usd` is 0
  (retrieval-only).

## Reproduce

```sh
go test -count=1 ./internal/evals/datasets/v3/...
CGO_ENABLED=0 GOMAXPROCS=2 GOPROXY=off \
  OPENLORE_MODEL_CACHE=/tmp/opencode/openlore-models TMPDIR=/tmp/opencode \
  go run ./cmd/openlore-evals -validate -cases internal/evals/datasets/v3
CGO_ENABLED=0 GOMAXPROCS=2 GOPROXY=off \
  OPENLORE_MODEL_CACHE=/tmp/opencode/openlore-models TMPDIR=/tmp/opencode \
  go run ./cmd/openlore-evals -cases internal/evals/datasets/v3 \
  -systems B,C -repeat 2 \
  -model ibm-granite/granite-embedding-97m-multilingual-r2 \
  -out /tmp/opencode/evals-v3-dataset/dryrun -name dry-run -format json,md
```
