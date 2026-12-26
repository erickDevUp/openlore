# OpenLore evals v2 — temporal, lineage & isolation

- Generated (UTC): `2026-12-24T18:15:55Z`
- OpenLore commit: `bf684a79219c9ecfa126b357ba2d30e6db37e51b` (dirty: false)
- Model: `intfloat/multilingual-e5-small` (dim 384, file `onnx/model.onnx`)
- Dataset: `internal/evals/datasets/v2/temporal.jsonl,internal/evals/datasets/v2/updates.jsonl,internal/evals/datasets/v2/isolation.jsonl` sha256 `eb5b8f09ced707d2cac828430ae020d98115f34734ea74b04a717008b876dbe3` — 71 cases (origin: own=71; language: en=25, es=46; category: temporal_contradiccion=27, procedencia=23, aislamiento=21; cross-lingual: 10; out-of-corpus: 0); expect-empty=18; as-of=25; expected-fail=2; lineage=13; set=temporal=25, updates=25, isolation=21
  - file `internal/evals/datasets/v2/temporal.jsonl` sha256 `a070d3aed5d2669ab5e6952322acd2deabe999cd67b2f29197b9aa28d293cbe8` — 25 cases
  - file `internal/evals/datasets/v2/updates.jsonl` sha256 `57b2bf67cb160707ded949ca18fd2d9cda7524d46eaa74c07357c0450938a970` — 25 cases
  - file `internal/evals/datasets/v2/isolation.jsonl` sha256 `0443bb144099e92aac1bf222e573cc2342123188e9c29725b04dd6cf85263d36` — 21 cases
- Systems: A (no memory (empty results)), B (FTS5-only lexical), C (hybrid FTS5 + multilingual-e5-small + RRF)
- Retrieval config (B/C main banks): top_k=10, context_tokens=800 (identical for B and C; only C configures embeddings)
- Runtime: 34.04 s

## Overall

| System | Cases | Ranking cases | Out-of-corpus | Recall@1 | Recall@3 | Recall@10 | MRR | nDCG@10 | Leaks | Latency p50 (ms) | Latency p95 (ms) | Context tokens mean | Context tokens p50 |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| A | 71 | 53 | 0 | 0.000 | 0.000 | 0.000 | 0.000 | 0.000 | 0 | 0.000 | 0.000 | 0.0 | 0.0 |
| B | 71 | 53 | 0 | 0.906 | 0.943 | 0.943 | 0.925 | 0.929 | 0 | 0.883 | 1.967 | 9.2 | 10.0 |
| C | 71 | 53 | 0 | 0.962 | 1.000 | 1.000 | 0.981 | 0.986 | 0 | 142.857 | 273.860 | 9.8 | 11.0 |

Isolation leaks (must be 0): A=0, B=0, C=0.

## Temporal, lineage & isolation gates

| System | Expired/future leaks | Superseded leaks | Isolation violations | Abstention leaks | As-of hits/cases | As-of accuracy | Lineage chain correct | Expected-fail observed/cases |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| A | 0 | 0 | 0 | 0 | 0/18 | 0.000 | 0/13 | 0/2 |
| B | 0 | 0 | 0 | 0 | 17/18 | 0.944 | 13/13 | 2/2 |
| C | 0 | 0 | 0 | 0 | 18/18 | 1.000 | 13/13 | 2/2 |

Gates: expired/future leaks, superseded leaks, isolation violations and abstention leaks must be 0. Expected-fail cases are documented known gaps, not gates.

## By set

| System | Set | Cases (ranking) | Recall@1 | Recall@3 | Recall@10 | MRR | nDCG@10 | Leaks | Expired/future | Superseded | Isolation | Abstention | As-of accuracy | Lineage correct |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| A | temporal | 25 (15) | 0.000 | 0.000 | 0.000 | 0.000 | 0.000 | 0 | 0 | 0 | 0 | 0 | 0.000 | 0/0 |
| A | updates | 25 (22) | 0.000 | 0.000 | 0.000 | 0.000 | 0.000 | 0 | 0 | 0 | 0 | 0 | 0.000 | 0/13 |
| A | isolation | 21 (16) | 0.000 | 0.000 | 0.000 | 0.000 | 0.000 | 0 | 0 | 0 | 0 | 0 | — | 0/0 |
| B | temporal | 25 (15) | 0.867 | 0.867 | 0.867 | 0.867 | 0.867 | 0 | 0 | 0 | 0 | 0 | 0.875 | 0/0 |
| B | updates | 25 (22) | 0.864 | 0.955 | 0.955 | 0.909 | 0.921 | 0 | 0 | 0 | 0 | 0 | 1.000 | 13/13 |
| B | isolation | 21 (16) | 1.000 | 1.000 | 1.000 | 1.000 | 1.000 | 0 | 0 | 0 | 0 | 0 | — | 0/0 |
| C | temporal | 25 (15) | 1.000 | 1.000 | 1.000 | 1.000 | 1.000 | 0 | 0 | 0 | 0 | 0 | 1.000 | 0/0 |
| C | updates | 25 (22) | 0.909 | 1.000 | 1.000 | 0.955 | 0.966 | 0 | 0 | 0 | 0 | 0 | 1.000 | 13/13 |
| C | isolation | 21 (16) | 1.000 | 1.000 | 1.000 | 1.000 | 1.000 | 0 | 0 | 0 | 0 | 0 | — | 0/0 |

## B vs C by category

| Group | Cases (ranking) | Recall@1 B | Recall@1 C | Recall@3 B | Recall@3 C | Recall@10 B | Recall@10 C | MRR B | MRR C | nDCG@10 B | nDCG@10 C | Leaks B | Leaks C | Latency p50/p95 B (ms) | Latency p50/p95 C (ms) | Context mean/p50 B | Context mean/p50 C |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| temporal_contradiccion | 27 (17) | 0.765 | 0.882 | 0.882 | 1.000 | 0.882 | 1.000 | 0.824 | 0.941 | 0.839 | 0.957 | 0 | 0 | 0.837 / 1.290 | 136.039 / 275.243 | 8.6 / 10.0 | 9.8 / 14.0 |
| procedencia | 23 (20) | 0.950 | 1.000 | 0.950 | 1.000 | 0.950 | 1.000 | 0.950 | 1.000 | 0.950 | 1.000 | 0 | 0 | 0.893 / 1.887 | 145.501 / 248.298 | 8.4 / 10.0 | 8.9 / 10.0 |
| aislamiento | 21 (16) | 1.000 | 1.000 | 1.000 | 1.000 | 1.000 | 1.000 | 1.000 | 1.000 | 1.000 | 1.000 | 0 | 0 | 1.102 / 2.446 | 122.983 / 171.734 | 10.7 / 13.0 | 10.7 / 13.0 |

## B vs C by language

| Group | Cases (ranking) | Recall@1 B | Recall@1 C | Recall@3 B | Recall@3 C | Recall@10 B | Recall@10 C | MRR B | MRR C | nDCG@10 B | nDCG@10 C | Leaks B | Leaks C | Latency p50/p95 B (ms) | Latency p50/p95 C (ms) | Context mean/p50 B | Context mean/p50 C |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| en | 25 (18) | 0.889 | 0.944 | 0.944 | 1.000 | 0.944 | 1.000 | 0.917 | 0.972 | 0.924 | 0.979 | 0 | 0 | 0.765 / 1.364 | 128.914 / 224.911 | 9.2 / 11.0 | 9.8 / 12.0 |
| es | 46 (35) | 0.914 | 0.971 | 0.943 | 1.000 | 0.943 | 1.000 | 0.929 | 0.986 | 0.932 | 0.989 | 0 | 0 | 0.921 / 2.351 | 144.970 / 273.860 | 9.2 / 10.0 | 9.7 / 10.0 |

## Cross-lingual (B vs C)

| Group | Cases (ranking) | Recall@1 B | Recall@1 C | Recall@3 B | Recall@3 C | Recall@10 B | Recall@10 C | MRR B | MRR C | nDCG@10 B | nDCG@10 C | Leaks B | Leaks C | Latency p50/p95 B (ms) | Latency p50/p95 C (ms) | Context mean/p50 B | Context mean/p50 C |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| cross-lingual | 10 (8) | 0.625 | 1.000 | 0.625 | 1.000 | 0.625 | 1.000 | 0.625 | 1.000 | 0.625 | 1.000 | 0 | 0 | 0.745 / 2.351 | 145.501 / 324.994 | 5.8 / 0.0 | 10.0 / 11.0 |

## Per-system language x category

### System A

| Language | Category | Cases (ranking) | Recall@1 | Recall@3 | Recall@10 | MRR | nDCG@10 | Leaks | Latency p50/p95 (ms) | Context mean/p50 |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| en | temporal_contradiccion | 9 (6) | 0.000 | 0.000 | 0.000 | 0.000 | 0.000 | 0 | 0.000 / 0.000 | 0.0 / 0.0 |
| en | procedencia | 8 (7) | 0.000 | 0.000 | 0.000 | 0.000 | 0.000 | 0 | 0.000 / 0.000 | 0.0 / 0.0 |
| en | aislamiento | 8 (5) | 0.000 | 0.000 | 0.000 | 0.000 | 0.000 | 0 | 0.000 / 0.000 | 0.0 / 0.0 |
| es | temporal_contradiccion | 18 (11) | 0.000 | 0.000 | 0.000 | 0.000 | 0.000 | 0 | 0.000 / 0.000 | 0.0 / 0.0 |
| es | procedencia | 15 (13) | 0.000 | 0.000 | 0.000 | 0.000 | 0.000 | 0 | 0.000 / 0.000 | 0.0 / 0.0 |
| es | aislamiento | 13 (11) | 0.000 | 0.000 | 0.000 | 0.000 | 0.000 | 0 | 0.000 / 0.000 | 0.0 / 0.0 |
| cross-lingual | temporal_contradiccion | 3 (2) | 0.000 | 0.000 | 0.000 | 0.000 | 0.000 | 0 | 0.000 / 0.000 | 0.0 / 0.0 |
| cross-lingual | procedencia | 3 (3) | 0.000 | 0.000 | 0.000 | 0.000 | 0.000 | 0 | 0.000 / 0.000 | 0.0 / 0.0 |
| cross-lingual | aislamiento | 4 (3) | 0.000 | 0.000 | 0.000 | 0.000 | 0.000 | 0 | 0.000 / 0.000 | 0.0 / 0.0 |

### System B

| Language | Category | Cases (ranking) | Recall@1 | Recall@3 | Recall@10 | MRR | nDCG@10 | Leaks | Latency p50/p95 (ms) | Context mean/p50 |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| en | temporal_contradiccion | 9 (6) | 0.667 | 0.833 | 0.833 | 0.750 | 0.772 | 0 | 0.746 / 1.290 | 9.6 / 13.0 |
| en | procedencia | 8 (7) | 1.000 | 1.000 | 1.000 | 1.000 | 1.000 | 0 | 0.893 / 1.364 | 9.5 / 9.0 |
| en | aislamiento | 8 (5) | 1.000 | 1.000 | 1.000 | 1.000 | 1.000 | 0 | 0.694 / 1.584 | 8.5 / 12.0 |
| es | temporal_contradiccion | 18 (11) | 0.818 | 0.909 | 0.909 | 0.864 | 0.876 | 0 | 0.858 / 1.967 | 8.2 / 10.0 |
| es | procedencia | 15 (13) | 0.923 | 0.923 | 0.923 | 0.923 | 0.923 | 0 | 0.791 / 1.916 | 7.9 / 10.0 |
| es | aislamiento | 13 (11) | 1.000 | 1.000 | 1.000 | 1.000 | 1.000 | 0 | 1.323 / 2.514 | 12.0 / 13.0 |
| cross-lingual | temporal_contradiccion | 3 (2) | 0.000 | 0.000 | 0.000 | 0.000 | 0.000 | 0 | 0.476 / 0.703 | 0.0 / 0.0 |
| cross-lingual | procedencia | 3 (3) | 0.667 | 0.667 | 0.667 | 0.667 | 0.667 | 0 | 0.745 / 0.893 | 5.7 / 8.0 |
| cross-lingual | aislamiento | 4 (3) | 1.000 | 1.000 | 1.000 | 1.000 | 1.000 | 0 | 1.102 / 2.351 | 10.2 / 13.0 |

### System C

| Language | Category | Cases (ranking) | Recall@1 | Recall@3 | Recall@10 | MRR | nDCG@10 | Leaks | Latency p50/p95 (ms) | Context mean/p50 |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| en | temporal_contradiccion | 9 (6) | 0.833 | 1.000 | 1.000 | 0.917 | 0.938 | 0 | 118.889 / 298.966 | 11.2 / 14.0 |
| en | procedencia | 8 (7) | 1.000 | 1.000 | 1.000 | 1.000 | 1.000 | 0 | 128.914 / 224.911 | 9.5 / 9.0 |
| en | aislamiento | 8 (5) | 1.000 | 1.000 | 1.000 | 1.000 | 1.000 | 0 | 122.983 / 158.432 | 8.5 / 12.0 |
| es | temporal_contradiccion | 18 (11) | 0.909 | 1.000 | 1.000 | 0.955 | 0.966 | 0 | 136.039 / 275.243 | 9.1 / 10.0 |
| es | procedencia | 15 (13) | 1.000 | 1.000 | 1.000 | 1.000 | 1.000 | 0 | 146.773 / 324.994 | 8.6 / 10.0 |
| es | aislamiento | 13 (11) | 1.000 | 1.000 | 1.000 | 1.000 | 1.000 | 0 | 122.824 / 227.873 | 12.0 / 13.0 |
| cross-lingual | temporal_contradiccion | 3 (2) | 1.000 | 1.000 | 1.000 | 1.000 | 1.000 | 0 | 102.417 / 219.329 | 10.3 / 15.0 |
| cross-lingual | procedencia | 3 (3) | 1.000 | 1.000 | 1.000 | 1.000 | 1.000 | 0 | 145.501 / 324.994 | 9.3 / 9.0 |
| cross-lingual | aislamiento | 4 (3) | 1.000 | 1.000 | 1.000 | 1.000 | 1.000 | 0 | 146.027 / 227.873 | 10.2 / 13.0 |

## Notes

- Recall@k = matched expected refs / expected refs within the top k returned items (k = 1, 3, 10).
- MRR uses the rank of the first returned item matching any expected ref (0 when none match).
- nDCG@10 uses binary gains: a returned item gains 1 when it newly matches at least one not-yet-matched expected ref; IDCG covers min(expected refs, 10).
- Out-of-corpus cases (`expected_ids` empty) are excluded from Recall@1, Recall@3, Recall@10, MRR and nDCG@10; they remain included in leaks, latency and context.
- Latency measures only the retrieval call in milliseconds (host/load dependent; compare relative/order-of-magnitude only); seeding and model loading are excluded.
- Context tokens estimate delivered top-k text as ceil(total runes / 4), not the bank retrieval.context_tokens cap.
- Leaks count cases where at least one returned identity (memory ID/source event ID or KB document/chunk ID) belongs to the forbidden bank; leaks must be 0.
- Systems: A = no memory (empty results); B = FTS5-only lexical; C = hybrid FTS5 + multilingual-e5-small + RRF.
- B and C use identical bank retrieval config (same top_k and context_tokens); only C configures an embedding model.
- Out-of-corpus rule: ranking metrics ignore these cases; no pass/fail score is invented for them.
- V2 gates: expired_or_future_leaks counts forbid_refs from seed.main whose validity window excludes the query instant (or retracted/expired status); superseded_leaks counts superseded forbid_refs; isolation_violations counts cases with forbidden-bank identities or scope-excluded main refs; abstention_leaks counts expect_empty cases with any returned item.
- as_of_accuracy = fraction of as_of cases where every expected ref matched within top-k with no forbidden-bank or forbid_ref leak (expect_empty as_of cases count only when no item returned).
- lineage_chain_correct asserts memory_read supersedes_chain order (oldest-to-newest) with each ancestor source event; expect_context_lineage also verifies memory_get_context lineage and source roles.
- expected_fail cases document known engine gaps (overlapping active validity windows without supersedes_ref); expected_fail_observed reports how often the documented mismatch occurred and is not a gate.
- V2 memory seeds using validity/status/supersedes fields are created through the repository InsertMemory contract with a distinct non-matching source event (seed provenance <ref>); raw events are not filtered by memory validity windows.
