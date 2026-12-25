# OpenLore LoCoMo retrieval-only benchmark — v3 (complete-evidence rules)

- Generated (UTC): `2026-12-24T23:50:05Z`
- OpenLore version: `openlore dev`
- OpenLore binary sha256: `98b95c2ef6a4f3f9b9ce72e1132c4ab6bc005a4ca0d3d3349e285705b1fecdd8`
- Dataset: `locomo10` (snap-research/locomo @ `cbfbc1dba6bc53d00625212a0f22d55ffee7c1fc`) sha256 `79fa87e90f04081343b8c8debecb80a9a6842b76a7aa537dc9fdf651ea698ff4`, 2805274 bytes
- Dataset URL: https://raw.githubusercontent.com/snap-research/locomo/cbfbc1dba6bc53d00625212a0f22d55ffee7c1fc/data/locomo10.json
- Model: `ibm-granite/granite-embedding-97m-multilingual-r2` (hybrid configured via 'bank set-embedding --db <tmp> --bank default --model ibm-granite/granite-embedding-97m-multilingual-r2' on fresh DB)
- Model artifact: repo `ibm-granite/granite-embedding-97m-multilingual-r2` revision `d0638e6c9b1f30388df3fd3187951b547c422883` ONNX `onnx/model_quint8_avx2.onnx` sha256 `a6022dd8220ea6f6595562a1328ee216f4a94faa55362f2f4747c80f1e78772e` (98247878 bytes, 93.70 MiB), model disk 123564810 bytes (117.84 MiB), dims 384
- Resources: peak RSS 738.11 MiB (max VmHWM from /proc/<pid>/status across conversation openlore mcp server processes, sampled before shutdown), ingest 5728.92 s (1.03 turns/s)
- Retrieval: bank `top_k=10`, `memory_search` `limit=100`
- Tokenizer: `Qwen/Qwen3-0.6B` @ `c1899de289a04d12100db370d81485cdf75e47ca` (tokenizer.json sha256 `aeb13307a71acd8fe81861d94ad54ab689df773318809eed3cbe794b4492dae4`, mode `exact`, special tokens=false, separator `newline`)
- Excluded categories: 5
- Counts: conversations=10, sessions=272, turns_ingested=5882, questions_total=1986, excluded_category_5=446, questions_considered=1540, questions_scored=1531, questions_excluded=9 (empty_evidence=4, unresolved_evidence=5), unresolved_evidence_tokens=5, unresolved_evidence_questions=5, ranking_questions_scored=1536
- Runtime: 6510.12 s
- Host: linux/amd64

## Complete-evidence rules

- Question set: 1,540 non-adversarial questions minus 4 with empty evidence minus 5 with unresolved turn IDs under strict raw evidence matching (split on ';' and whitespace, raw token compared to ingested dia_ids, no zero-pad canonicalization).
- Hit: returned text (whitespace-normalized) must contain every cited evidence turn in full; identical text can satisfy multiple citations; no LLM answerer or judge.
- Cutoffs: `five` = first 5 results; `short` = first 400 tokens; `long` = first 1200 tokens; one `memory_search` per question with `limit: 100`; returned text is the `content` field of each result in rank order.
- Token cutoffs join the returned results with newline separators and take the first N tokens of the joined text.

## Complete evidence — overall

| Cutoff | Hits | Questions | Percentage |
| --- | --- | --- | --- |
| five (first 5 results) | 632 | 1531 | 41.28% |
| short (first 400 tokens) | 825 | 1531 | 53.89% |
| long (first 1200 tokens) | 1055 | 1531 | 68.91% |

## Complete evidence — by category

| Category | Name | Questions | five | short | long |
| --- | --- | --- | --- | --- | --- |
| 1 | multi-hop | 279 | 7 (2.51%) | 19 (6.81%) | 59 (21.15%) |
| 2 | temporal | 320 | 153 (47.81%) | 195 (60.94%) | 246 (76.88%) |
| 3 | open-domain | 92 | 10 (10.87%) | 18 (19.57%) | 27 (29.35%) |
| 4 | single-hop | 840 | 462 (55.00%) | 593 (70.60%) | 723 (86.07%) |

## Comparison with external published snapshot

External rows are the **published 2026-12-12 snapshot** from the [AgentMemory LoCoMo article](https://www.agent-memory.dev/research/locomo-retrieval) and [run record](https://www.agent-memory.dev/comparison-runs.json) (revision `b1bf403b4a255fe4e617e3639e28fa17106edd61`, run record sha256 `910b5cf12a143dceca802b1c85fc888006e6441c9047c2f0a316ae1ee0342519`); they are **external figures, not re-run by this harness**. Cutoffs are the same: first 1200 tokens, first 400 tokens, first 5 results, out of 1531 questions. The OpenLore row is from this report.

| System | Source | 1,200 tokens | 400 tokens | 5 results |
| --- | --- | --- | --- | --- |
| OpenLore (this report) | this report (v3 rules) | 1055 (68.91%) | 825 (53.89%) | 632 (41.28%) |
| Mem0 | external published snapshot | 1081 (70.61%) | 914 (59.70%) | 822 (53.69%) |
| LangGraph InMemoryStore | external published snapshot | 1055 (68.91%) | 833 (54.41%) | 671 (43.83%) |
| Supermemory | external published snapshot | 1035 (67.60%) | 850 (55.52%) | 680 (44.42%) |
| Hindsight | external published snapshot | 952 (62.18%) | 555 (36.25%) | 350 (22.86%) |
| SQLite FTS5 (keyword baseline) | external published snapshot | 939 (61.33%) | 768 (50.16%) | 655 (42.78%) |

## Ranking metrics (v1-compatible)

_v1-compatible ranking metrics: same 1,536 questions and canonical evidence resolution as v1, computed from the top 10 of the limit-100 memory_search response._

### Overall

| Questions | Recall@1 | Recall@3 | Recall@10 | MRR | nDCG@10 |
| --- | --- | --- | --- | --- | --- |
| 1536 | 0.1782 | 0.3716 | 0.5567 | 0.3242 | 0.3655 |

### By category

| Category | Name | Questions | Recall@1 | Recall@3 | Recall@10 | MRR | nDCG@10 |
| --- | --- | --- | --- | --- | --- | --- | --- |
| 1 | multi-hop | 282 | 0.0363 | 0.1099 | 0.2307 | 0.2079 | 0.1641 |
| 2 | temporal | 321 | 0.2726 | 0.4050 | 0.6145 | 0.3947 | 0.4382 |
| 3 | open-domain | 92 | 0.0743 | 0.1605 | 0.2517 | 0.1775 | 0.1741 |
| 4 | single-hop | 841 | 0.2011 | 0.4697 | 0.6774 | 0.3524 | 0.4262 |

## Latency (`memory_search`)

| Queries | Mean (ms) | p50 (ms) | p95 (ms) |
| --- | --- | --- | --- |
| 1536 | 497.246 | 469.232 | 778.246 |

### Ranking by conversation

| Sample | Questions | Recall@1 | Recall@3 | Recall@10 | MRR | nDCG@10 |
| --- | --- | --- | --- | --- | --- | --- |
| conv-26 | 150 | 0.1550 | 0.3767 | 0.5833 | 0.3010 | 0.3573 |
| conv-30 | 81 | 0.2165 | 0.4165 | 0.5944 | 0.3654 | 0.4069 |
| conv-41 | 152 | 0.2086 | 0.4098 | 0.5402 | 0.3440 | 0.3756 |
| conv-42 | 199 | 0.1523 | 0.3058 | 0.4917 | 0.2760 | 0.3153 |
| conv-43 | 178 | 0.2626 | 0.4994 | 0.6925 | 0.4432 | 0.4818 |
| conv-44 | 123 | 0.1531 | 0.3584 | 0.5087 | 0.2863 | 0.3298 |
| conv-47 | 150 | 0.2217 | 0.4472 | 0.6617 | 0.3927 | 0.4424 |
| conv-48 | 191 | 0.1616 | 0.3412 | 0.5808 | 0.3218 | 0.3642 |
| conv-49 | 156 | 0.1564 | 0.2713 | 0.4236 | 0.2723 | 0.2934 |
| conv-50 | 156 | 0.1079 | 0.3194 | 0.4963 | 0.2508 | 0.3013 |

## Excluded questions (empty evidence)

| Sample | Category | Question | Raw evidence | Reason |
| --- | --- | --- | --- | --- |
| conv-26 | 3 | Would Melanie be considered a member of the LGBTQ community? | [] | evidence is empty |
| conv-26 | 3 | Would Melanie be considered an ally to the transgender community? | [] | evidence is empty |
| conv-50 | 3 | Would Dave prefer working on a Dodge Charger or a Subaru Forester? | [] | evidence is empty |
| conv-50 | 3 | Based on the conversation, did Calvin and Dave have a meeting in Boston between August and November 2023? Answer in yes or no. | [] | evidence is empty |

## Unresolved evidence (strict raw token matching)

| Sample | Category | Question | Token | Reason |
| --- | --- | --- | --- | --- |
| conv-42 | 1 | What things has Nate reccomended to Joanna? | `D10:19` | not found in conversation turns |
| conv-42 | 4 | What is one of Joanna's favorite movies? | `D` | malformed token |
| conv-43 | 1 | What authors has Tim read books from? | `D:11:26` | malformed token |
| conv-47 | 1 | What happened to John's job situation in 2022? | `D4:36` | not found in conversation turns |
| conv-50 | 2 | When did Dave buy a vintage camera? | `D30:05` | not found in conversation turns |

## Notes

- Category 5 (adversarial) is excluded from scoring and never queried; this is retrieval-only (no LLM answerer or judge) and is not LoCoMo QA F1 or vendor "J".
- Complete-evidence hit: whitespace-normalized returned text must contain every cited evidence turn in full; identical text can satisfy multiple citations.
- Strict raw evidence matching: tokens are split on ';' and whitespace and compared verbatim to ingested `dia_id`s, with no zero-pad canonicalization (so `D30:05` is unresolved). Any unresolved token excludes the question from the 1,531-question set; 4 empty-evidence questions are also excluded (9 exclusions listed above).
- Ranking metrics keep the v1 definition (Recall@k, MRR, nDCG@10 over top 10) on the v1-compatible 1,536-question set using canonical resolution; returned items map to turns only through `memory_read` `tags.turn_id`.
- The 5 unresolved-evidence questions are still queried with `memory_search` for the ranking section; the 4 empty-evidence questions are never queried.
- Latency is `memory_search` wall time in milliseconds, nearest-rank p50/p95; host and load dependent.
- External comparison figures are the published 2026-12-12 snapshot (not re-run here); see the comparison article for the per-category reading.
- Dataset provenance, metric definitions, comparison article and caveats: [internal/bench/locomo/README.md](../README.md).
