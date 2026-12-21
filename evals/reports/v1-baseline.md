# OpenLore V1 evals — retrieval-only

- Generated (UTC): `2026-12-21T21:08:14Z`
- OpenLore commit: `3a9b2dd8827be4a302855c15a6e9fd8700a5775e` (dirty: false)
- Model: `intfloat/multilingual-e5-small` (dim 384, file `onnx/model.onnx`)
- Dataset: `evals/datasets/v1/cases.jsonl` sha256 `824dd500a9bbba18f8574b145b4c9d4f75ce0b3302c26d7334625e9580e327fa` — 70 cases (origin: beauty=20, own=50; language: en=22, es=48; category: hechos_directos=8, detalles_exactos=8, decisiones=7, temporal_contradiccion=6, continuidad=6, procedencia=5, aislamiento=5, kb=25; cross-lingual: 15; out-of-corpus: 4)
- Systems: A (no memory (empty results)), B (FTS5-only lexical), C (hybrid FTS5 + multilingual-e5-small + RRF)
- Runtime: 78.54 s

## Overall

| System | Cases | Ranking cases | Out-of-corpus | Recall@10 | MRR | nDCG@10 | Leaks | Latency p50 (ms) | Latency p95 (ms) | Context tokens mean | Context tokens p50 |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| A | 70 | 66 | 4 | 0.000 | 0.000 | 0.000 | 0 | 0.000 | 0.000 | 0.0 | 0.0 |
| B | 70 | 66 | 4 | 0.803 | 0.735 | 0.752 | 0 | 1.615 | 2.605 | 340.1 | 43.0 |
| C | 70 | 66 | 4 | 0.970 | 0.869 | 0.895 | 0 | 91.264 | 124.160 | 382.4 | 45.0 |

Isolation leaks (must be 0): A=0, B=0, C=0.

## B vs C by category

| Group | Cases (ranking) | Recall@10 B | Recall@10 C | MRR B | MRR C | nDCG@10 B | nDCG@10 C | Leaks B | Leaks C | Latency p50/p95 B (ms) | Latency p50/p95 C (ms) | Context mean/p50 B | Context mean/p50 C |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| hechos_directos | 8 (8) | 0.625 | 1.000 | 0.625 | 0.875 | 0.625 | 0.908 | 0 | 0 | 1.136 / 2.239 | 82.717 / 104.853 | 28.8 / 31.0 | 42.1 / 41.0 |
| detalles_exactos | 8 (8) | 0.750 | 1.000 | 0.750 | 0.938 | 0.750 | 0.954 | 0 | 0 | 1.667 / 2.602 | 76.781 / 94.963 | 34.2 / 40.0 | 42.6 / 42.0 |
| decisiones | 7 (7) | 1.000 | 1.000 | 1.000 | 1.000 | 1.000 | 1.000 | 0 | 0 | 1.569 / 2.270 | 91.072 / 105.083 | 31.9 / 43.0 | 39.0 / 44.0 |
| temporal_contradiccion | 6 (6) | 0.667 | 1.000 | 0.667 | 0.833 | 0.667 | 0.877 | 0 | 0 | 1.224 / 2.605 | 64.884 / 84.216 | 31.7 / 42.0 | 43.8 / 43.0 |
| continuidad | 6 (6) | 0.833 | 1.000 | 0.833 | 0.889 | 0.833 | 0.917 | 0 | 0 | 1.974 / 3.180 | 95.789 / 129.077 | 34.3 / 36.0 | 39.5 / 40.0 |
| procedencia | 5 (5) | 1.000 | 1.000 | 1.000 | 0.633 | 1.000 | 0.726 | 0 | 0 | 2.010 / 2.785 | 96.897 / 109.952 | 44.2 / 48.0 | 50.0 / 49.0 |
| aislamiento | 5 (5) | 0.800 | 1.000 | 0.800 | 1.000 | 0.800 | 1.000 | 0 | 0 | 1.381 / 2.021 | 93.508 / 111.366 | 22.0 / 25.0 | 27.2 / 26.0 |
| kb | 25 (21) | 0.810 | 0.905 | 0.597 | 0.825 | 0.649 | 0.846 | 0 | 0 | 1.630 / 2.559 | 105.813 / 127.186 | 894.2 / 965.0 | 997.2 / 1006.0 |

## B vs C by language

| Group | Cases (ranking) | Recall@10 B | Recall@10 C | MRR B | MRR C | nDCG@10 B | nDCG@10 C | Leaks B | Leaks C | Latency p50/p95 B (ms) | Latency p50/p95 C (ms) | Context mean/p50 B | Context mean/p50 C |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| en | 22 (22) | 0.773 | 1.000 | 0.773 | 0.917 | 0.773 | 0.938 | 0 | 0 | 1.449 / 2.605 | 85.624 / 109.952 | 31.0 / 36.0 | 40.1 / 42.0 |
| es | 48 (44) | 0.818 | 0.955 | 0.717 | 0.845 | 0.742 | 0.873 | 0 | 0 | 1.630 / 2.602 | 94.963 / 124.160 | 481.8 / 48.0 | 539.3 / 49.0 |

## Cross-lingual (B vs C)

| Group | Cases (ranking) | Recall@10 B | Recall@10 C | MRR B | MRR C | nDCG@10 B | nDCG@10 C | Leaks B | Leaks C | Latency p50/p95 B (ms) | Latency p50/p95 C (ms) | Context mean/p50 B | Context mean/p50 C |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| cross-lingual | 15 (15) | 0.333 | 1.000 | 0.333 | 0.756 | 0.333 | 0.819 | 0 | 0 | 1.247 / 2.785 | 85.624 / 109.952 | 14.4 / 13.0 | 42.0 / 42.0 |

## Notes

- Recall@10 = matched expected refs / expected refs within the top 10 returned items.
- MRR uses the rank of the first returned item matching any expected ref (0 when none match).
- nDCG@10 uses binary gains: a returned item gains 1 when it newly matches at least one not-yet-matched expected ref; IDCG covers min(expected refs, 10).
- Out-of-corpus cases (`expected_ids` empty) are excluded from Recall@10, MRR and nDCG@10; they remain included in leaks, latency and context.
- Latency measures only the retrieval call in milliseconds; seeding and model loading are excluded.
- Context tokens estimate delivered top-k text as ceil(total runes / 4).
- Leaks count cases where at least one returned identity (memory ID/source event ID or KB document/chunk ID) belongs to the forbidden bank; leaks must be 0.
- Systems: A = no memory (empty results); B = FTS5-only lexical; C = hybrid FTS5 + multilingual-e5-small + RRF.
- Out-of-corpus rule: ranking metrics ignore these cases; no pass/fail score is invented for them.
