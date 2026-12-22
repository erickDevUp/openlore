# OpenLore V1 evals — retrieval-only

- Generated (UTC): `2026-12-21T21:13:16Z`
- OpenLore commit: `d1d36d8fd056b64fcd43f1e9062ab4f7b41acf85` (dirty: false)
- Model: `intfloat/multilingual-e5-small` (dim 384, file `onnx/model.onnx`)
- Dataset: `evals/datasets/v1/cases.jsonl` sha256 `824dd500a9bbba18f8574b145b4c9d4f75ce0b3302c26d7334625e9580e327fa` — 70 cases (origin: beauty=20, own=50; language: en=22, es=48; category: hechos_directos=8, detalles_exactos=8, decisiones=7, temporal_contradiccion=6, continuidad=6, procedencia=5, aislamiento=5, kb=25; cross-lingual: 15; out-of-corpus: 4)
- Systems: A (no memory (empty results)), B (FTS5-only lexical), C (hybrid FTS5 + multilingual-e5-small + RRF)
- Retrieval config (B/C main banks): top_k=10, context_tokens=800 (identical for B and C; only C configures embeddings)
- Runtime: 89.05 s

## Overall

| System | Cases | Ranking cases | Out-of-corpus | Recall@10 | MRR | nDCG@10 | Leaks | Latency p50 (ms) | Latency p95 (ms) | Context tokens mean | Context tokens p50 |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| A | 70 | 66 | 4 | 0.000 | 0.000 | 0.000 | 0 | 0.000 | 0.000 | 0.0 | 0.0 |
| B | 70 | 66 | 4 | 0.803 | 0.735 | 0.752 | 0 | 1.575 | 3.161 | 340.1 | 43.0 |
| C | 70 | 66 | 4 | 0.970 | 0.869 | 0.895 | 0 | 94.866 | 132.094 | 382.4 | 45.0 |

Isolation leaks (must be 0): A=0, B=0, C=0.

## B vs C by category

| Group | Cases (ranking) | Recall@10 B | Recall@10 C | MRR B | MRR C | nDCG@10 B | nDCG@10 C | Leaks B | Leaks C | Latency p50/p95 B (ms) | Latency p50/p95 C (ms) | Context mean/p50 B | Context mean/p50 C |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| hechos_directos | 8 (8) | 0.625 | 1.000 | 0.625 | 0.875 | 0.625 | 0.908 | 0 | 0 | 1.074 / 1.446 | 87.172 / 115.155 | 28.8 / 31.0 | 42.1 / 41.0 |
| detalles_exactos | 8 (8) | 0.750 | 1.000 | 0.750 | 0.938 | 0.750 | 0.954 | 0 | 0 | 1.165 / 1.877 | 84.198 / 130.343 | 34.2 / 40.0 | 42.6 / 42.0 |
| decisiones | 7 (7) | 1.000 | 1.000 | 1.000 | 1.000 | 1.000 | 1.000 | 0 | 0 | 1.884 / 2.902 | 97.934 / 132.094 | 31.9 / 43.0 | 39.0 / 44.0 |
| temporal_contradiccion | 6 (6) | 0.667 | 1.000 | 0.667 | 0.833 | 0.667 | 0.877 | 0 | 0 | 1.671 / 2.549 | 84.333 / 121.248 | 31.7 / 42.0 | 43.8 / 43.0 |
| continuidad | 6 (6) | 0.833 | 1.000 | 0.833 | 0.889 | 0.833 | 0.917 | 0 | 0 | 1.890 / 3.310 | 84.240 / 104.507 | 34.3 / 36.0 | 39.5 / 40.0 |
| procedencia | 5 (5) | 1.000 | 1.000 | 1.000 | 0.633 | 1.000 | 0.726 | 0 | 0 | 2.952 / 3.983 | 92.764 / 164.627 | 44.2 / 48.0 | 50.0 / 49.0 |
| aislamiento | 5 (5) | 0.800 | 1.000 | 0.800 | 1.000 | 0.800 | 1.000 | 0 | 0 | 1.916 / 2.703 | 89.124 / 179.614 | 22.0 / 25.0 | 27.2 / 26.0 |
| kb | 25 (21) | 0.810 | 0.905 | 0.597 | 0.825 | 0.649 | 0.846 | 0 | 0 | 1.554 / 2.406 | 106.316 / 129.914 | 894.2 / 965.0 | 997.2 / 1006.0 |

## B vs C by language

| Group | Cases (ranking) | Recall@10 B | Recall@10 C | MRR B | MRR C | nDCG@10 B | nDCG@10 C | Leaks B | Leaks C | Latency p50/p95 B (ms) | Latency p50/p95 C (ms) | Context mean/p50 B | Context mean/p50 C |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| en | 22 (22) | 0.773 | 1.000 | 0.773 | 0.917 | 0.773 | 0.938 | 0 | 0 | 1.497 / 3.312 | 84.240 / 132.094 | 31.0 / 36.0 | 40.1 / 42.0 |
| es | 48 (44) | 0.818 | 0.955 | 0.717 | 0.845 | 0.742 | 0.873 | 0 | 0 | 1.635 / 2.902 | 98.341 / 129.914 | 481.8 / 48.0 | 539.3 / 49.0 |

## Cross-lingual (B vs C)

| Group | Cases (ranking) | Recall@10 B | Recall@10 C | MRR B | MRR C | nDCG@10 B | nDCG@10 C | Leaks B | Leaks C | Latency p50/p95 B (ms) | Latency p50/p95 C (ms) | Context mean/p50 B | Context mean/p50 C |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| cross-lingual | 15 (15) | 0.333 | 1.000 | 0.333 | 0.756 | 0.333 | 0.819 | 0 | 0 | 1.408 / 3.983 | 98.341 / 164.627 | 14.4 / 13.0 | 42.0 / 42.0 |

## Per-system language x category

### System A

| Language | Category | Cases (ranking) | Recall@10 | MRR | nDCG@10 | Leaks | Latency p50/p95 (ms) | Context mean/p50 |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| en | hechos_directos | 3 (3) | 0.000 | 0.000 | 0.000 | 0 | 0.000 / 0.000 | 0.0 / 0.0 |
| en | detalles_exactos | 4 (4) | 0.000 | 0.000 | 0.000 | 0 | 0.000 / 0.000 | 0.0 / 0.0 |
| en | decisiones | 3 (3) | 0.000 | 0.000 | 0.000 | 0 | 0.000 / 0.000 | 0.0 / 0.0 |
| en | temporal_contradiccion | 3 (3) | 0.000 | 0.000 | 0.000 | 0 | 0.000 / 0.000 | 0.0 / 0.0 |
| en | continuidad | 3 (3) | 0.000 | 0.000 | 0.000 | 0 | 0.000 / 0.000 | 0.0 / 0.0 |
| en | procedencia | 2 (2) | 0.000 | 0.000 | 0.000 | 0 | 0.000 / 0.000 | 0.0 / 0.0 |
| en | aislamiento | 3 (3) | 0.000 | 0.000 | 0.000 | 0 | 0.000 / 0.000 | 0.0 / 0.0 |
| en | kb | 1 (1) | 0.000 | 0.000 | 0.000 | 0 | 0.000 / 0.000 | 0.0 / 0.0 |
| es | hechos_directos | 5 (5) | 0.000 | 0.000 | 0.000 | 0 | 0.000 / 0.000 | 0.0 / 0.0 |
| es | detalles_exactos | 4 (4) | 0.000 | 0.000 | 0.000 | 0 | 0.000 / 0.000 | 0.0 / 0.0 |
| es | decisiones | 4 (4) | 0.000 | 0.000 | 0.000 | 0 | 0.000 / 0.000 | 0.0 / 0.0 |
| es | temporal_contradiccion | 3 (3) | 0.000 | 0.000 | 0.000 | 0 | 0.000 / 0.000 | 0.0 / 0.0 |
| es | continuidad | 3 (3) | 0.000 | 0.000 | 0.000 | 0 | 0.000 / 0.000 | 0.0 / 0.0 |
| es | procedencia | 3 (3) | 0.000 | 0.000 | 0.000 | 0 | 0.000 / 0.000 | 0.0 / 0.0 |
| es | aislamiento | 2 (2) | 0.000 | 0.000 | 0.000 | 0 | 0.000 / 0.000 | 0.0 / 0.0 |
| es | kb | 24 (20) | 0.000 | 0.000 | 0.000 | 0 | 0.000 / 0.000 | 0.0 / 0.0 |
| cross-lingual | hechos_directos | 3 (3) | 0.000 | 0.000 | 0.000 | 0 | 0.000 / 0.000 | 0.0 / 0.0 |
| cross-lingual | detalles_exactos | 3 (3) | 0.000 | 0.000 | 0.000 | 0 | 0.000 / 0.000 | 0.0 / 0.0 |
| cross-lingual | decisiones | 2 (2) | 0.000 | 0.000 | 0.000 | 0 | 0.000 / 0.000 | 0.0 / 0.0 |
| cross-lingual | temporal_contradiccion | 2 (2) | 0.000 | 0.000 | 0.000 | 0 | 0.000 / 0.000 | 0.0 / 0.0 |
| cross-lingual | continuidad | 1 (1) | 0.000 | 0.000 | 0.000 | 0 | 0.000 / 0.000 | 0.0 / 0.0 |
| cross-lingual | procedencia | 2 (2) | 0.000 | 0.000 | 0.000 | 0 | 0.000 / 0.000 | 0.0 / 0.0 |
| cross-lingual | aislamiento | 1 (1) | 0.000 | 0.000 | 0.000 | 0 | 0.000 / 0.000 | 0.0 / 0.0 |
| cross-lingual | kb | 1 (1) | 0.000 | 0.000 | 0.000 | 0 | 0.000 / 0.000 | 0.0 / 0.0 |

### System B

| Language | Category | Cases (ranking) | Recall@10 | MRR | nDCG@10 | Leaks | Latency p50/p95 (ms) | Context mean/p50 |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| en | hechos_directos | 3 (3) | 0.667 | 0.667 | 0.667 | 0 | 0.505 / 1.109 | 25.7 / 34.0 |
| en | detalles_exactos | 4 (4) | 0.750 | 0.750 | 0.750 | 0 | 0.878 / 1.165 | 33.5 / 42.0 |
| en | decisiones | 3 (3) | 1.000 | 1.000 | 1.000 | 0 | 1.499 / 1.575 | 33.7 / 43.0 |
| en | temporal_contradiccion | 3 (3) | 0.667 | 0.667 | 0.667 | 0 | 1.671 / 1.741 | 32.0 / 42.0 |
| en | continuidad | 3 (3) | 0.667 | 0.667 | 0.667 | 0 | 2.632 / 3.310 | 30.7 / 36.0 |
| en | procedencia | 2 (2) | 1.000 | 1.000 | 1.000 | 0 | 3.312 / 3.983 | 51.0 / 43.0 |
| en | aislamiento | 3 (3) | 0.667 | 0.667 | 0.667 | 0 | 0.920 / 1.916 | 17.7 / 25.0 |
| en | kb | 1 (1) | 1.000 | 1.000 | 1.000 | 0 | 1.516 / 1.516 | 27.0 / 27.0 |
| es | hechos_directos | 5 (5) | 0.600 | 0.600 | 0.600 | 0 | 1.196 / 1.446 | 30.6 / 31.0 |
| es | detalles_exactos | 4 (4) | 0.750 | 0.750 | 0.750 | 0 | 1.675 / 1.877 | 35.0 / 39.0 |
| es | decisiones | 4 (4) | 1.000 | 1.000 | 1.000 | 0 | 2.460 / 2.902 | 30.5 / 18.0 |
| es | temporal_contradiccion | 3 (3) | 0.667 | 0.667 | 0.667 | 0 | 1.924 / 2.549 | 31.3 / 46.0 |
| es | continuidad | 3 (3) | 1.000 | 1.000 | 1.000 | 0 | 1.697 / 1.890 | 38.0 / 40.0 |
| es | procedencia | 3 (3) | 1.000 | 1.000 | 1.000 | 0 | 2.522 / 2.952 | 39.7 / 48.0 |
| es | aislamiento | 2 (2) | 1.000 | 1.000 | 1.000 | 0 | 2.609 / 2.703 | 28.5 / 25.0 |
| es | kb | 24 (20) | 0.800 | 0.577 | 0.632 | 0 | 1.554 / 2.406 | 930.4 / 965.0 |
| cross-lingual | hechos_directos | 3 (3) | 0.000 | 0.000 | 0.000 | 0 | 1.431 / 1.446 | 9.0 / 11.0 |
| cross-lingual | detalles_exactos | 3 (3) | 0.333 | 0.333 | 0.333 | 0 | 0.878 / 1.408 | 18.3 / 13.0 |
| cross-lingual | decisiones | 2 (2) | 1.000 | 1.000 | 1.000 | 0 | 1.499 / 1.884 | 15.5 / 13.0 |
| cross-lingual | temporal_contradiccion | 2 (2) | 0.000 | 0.000 | 0.000 | 0 | 1.027 / 1.032 | 5.5 / 0.0 |
| cross-lingual | continuidad | 1 (1) | 0.000 | 0.000 | 0.000 | 0 | 3.310 / 3.310 | 13.0 / 13.0 |
| cross-lingual | procedencia | 2 (2) | 1.000 | 1.000 | 1.000 | 0 | 2.522 / 3.983 | 39.5 / 20.0 |
| cross-lingual | aislamiento | 1 (1) | 0.000 | 0.000 | 0.000 | 0 | 0.920 / 0.920 | 0.0 / 0.0 |
| cross-lingual | kb | 1 (1) | 0.000 | 0.000 | 0.000 | 0 | 0.855 / 0.855 | 0.0 / 0.0 |

### System C

| Language | Category | Cases (ranking) | Recall@10 | MRR | nDCG@10 | Leaks | Latency p50/p95 (ms) | Context mean/p50 |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| en | hechos_directos | 3 (3) | 1.000 | 1.000 | 1.000 | 0 | 87.172 / 90.371 | 38.3 / 38.0 |
| en | detalles_exactos | 4 (4) | 1.000 | 1.000 | 1.000 | 0 | 64.855 / 130.343 | 44.8 / 42.0 |
| en | decisiones | 3 (3) | 1.000 | 1.000 | 1.000 | 0 | 104.784 / 132.094 | 40.7 / 43.0 |
| en | temporal_contradiccion | 3 (3) | 1.000 | 0.833 | 0.877 | 0 | 63.061 / 98.318 | 41.0 / 42.0 |
| en | continuidad | 3 (3) | 1.000 | 0.778 | 0.833 | 0 | 83.918 / 84.240 | 41.0 / 43.0 |
| en | procedencia | 2 (2) | 1.000 | 0.667 | 0.750 | 0 | 88.497 / 164.627 | 51.0 / 43.0 |
| en | aislamiento | 3 (3) | 1.000 | 1.000 | 1.000 | 0 | 81.163 / 115.743 | 26.3 / 26.0 |
| en | kb | 1 (1) | 1.000 | 1.000 | 1.000 | 0 | 100.800 / 100.800 | 39.0 / 39.0 |
| es | hechos_directos | 5 (5) | 1.000 | 0.800 | 0.852 | 0 | 99.030 / 115.155 | 44.4 / 45.0 |
| es | detalles_exactos | 4 (4) | 1.000 | 0.875 | 0.908 | 0 | 87.625 / 94.716 | 40.5 / 39.0 |
| es | decisiones | 4 (4) | 1.000 | 1.000 | 1.000 | 0 | 96.526 / 98.341 | 37.8 / 44.0 |
| es | temporal_contradiccion | 3 (3) | 1.000 | 0.833 | 0.877 | 0 | 107.818 / 121.248 | 46.7 / 46.0 |
| es | continuidad | 3 (3) | 1.000 | 1.000 | 1.000 | 0 | 98.602 / 104.507 | 38.0 / 40.0 |
| es | procedencia | 3 (3) | 1.000 | 0.611 | 0.710 | 0 | 92.764 / 101.651 | 49.3 / 49.0 |
| es | aislamiento | 2 (2) | 1.000 | 1.000 | 1.000 | 0 | 89.124 / 179.614 | 28.5 / 25.0 |
| es | kb | 24 (20) | 0.900 | 0.817 | 0.838 | 0 | 106.316 / 129.914 | 1037.2 / 1006.0 |
| cross-lingual | hechos_directos | 3 (3) | 1.000 | 0.667 | 0.754 | 0 | 99.030 / 110.509 | 44.7 / 41.0 |
| cross-lingual | detalles_exactos | 3 (3) | 1.000 | 0.833 | 0.877 | 0 | 84.198 / 130.343 | 40.7 / 42.0 |
| cross-lingual | decisiones | 2 (2) | 1.000 | 1.000 | 1.000 | 0 | 98.341 / 132.094 | 40.5 / 34.0 |
| cross-lingual | temporal_contradiccion | 2 (2) | 1.000 | 0.500 | 0.631 | 0 | 57.681 / 107.818 | 42.0 / 38.0 |
| cross-lingual | continuidad | 1 (1) | 1.000 | 0.333 | 0.500 | 0 | 84.240 / 84.240 | 44.0 / 44.0 |
| cross-lingual | procedencia | 2 (2) | 1.000 | 0.750 | 0.815 | 0 | 101.651 / 164.627 | 54.0 / 49.0 |
| cross-lingual | aislamiento | 1 (1) | 1.000 | 1.000 | 1.000 | 0 | 81.163 / 81.163 | 26.0 / 26.0 |
| cross-lingual | kb | 1 (1) | 1.000 | 1.000 | 1.000 | 0 | 76.264 / 76.264 | 31.0 / 31.0 |

## Notes

- Recall@10 = matched expected refs / expected refs within the top 10 returned items.
- MRR uses the rank of the first returned item matching any expected ref (0 when none match).
- nDCG@10 uses binary gains: a returned item gains 1 when it newly matches at least one not-yet-matched expected ref; IDCG covers min(expected refs, 10).
- Out-of-corpus cases (`expected_ids` empty) are excluded from Recall@10, MRR and nDCG@10; they remain included in leaks, latency and context.
- Latency measures only the retrieval call in milliseconds; seeding and model loading are excluded.
- Context tokens estimate delivered top-k text as ceil(total runes / 4).
- Leaks count cases where at least one returned identity (memory ID/source event ID or KB document/chunk ID) belongs to the forbidden bank; leaks must be 0.
- Systems: A = no memory (empty results); B = FTS5-only lexical; C = hybrid FTS5 + multilingual-e5-small + RRF.
- B and C use identical bank retrieval config (same top_k and context_tokens); only C configures an embedding model.
- Out-of-corpus rule: ranking metrics ignore these cases; no pass/fail score is invented for them.
