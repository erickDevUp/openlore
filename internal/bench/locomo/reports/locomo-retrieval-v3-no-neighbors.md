# OpenLore LoCoMo retrieval-only benchmark — v2 (complete-evidence rules) — no-neighbors ablation

- Generated (UTC): `2026-12-23T17:08:02Z`
- OpenLore version: `openlore dev`
- OpenLore binary sha256: `e82bcc82b3327f22e03851cf7237c2582c8ab8c5988c6f511952bec1a84bd576`
- Dataset: `locomo10` (snap-research/locomo @ `cbfbc1dba6bc53d00625212a0f22d55ffee7c1fc`) sha256 `79fa87e90f04081343b8c8debecb80a9a6842b76a7aa537dc9fdf651ea698ff4`, 2805274 bytes
- Dataset URL: https://raw.githubusercontent.com/snap-research/locomo/cbfbc1dba6bc53d00625212a0f22d55ffee7c1fc/data/locomo10.json
- Model: `intfloat/multilingual-e5-small` (hybrid default (new bank on fresh DB; no explicit config))
- Retrieval: bank `top_k=10`, `memory_search` `limit=100`
- Ablation: `no-neighbors` — ablation (no-neighbors): turn_id tag omitted at ingest (session kept; FTS5 v3 +/-1 neighbor expansion is inactive); ranking maps returned items via memory_read tags.dia_id; not the normal configuration
- Tokenizer: `Qwen/Qwen3-0.6B` @ `c1899de289a04d12100db370d81485cdf75e47ca` (tokenizer.json sha256 `aeb13307a71acd8fe81861d94ad54ab689df773318809eed3cbe794b4492dae4`, mode `exact`, special tokens=false, separator `newline`)
- Excluded categories: 5
- Counts: conversations=10, sessions=272, turns_ingested=5882, questions_total=1986, excluded_category_5=446, questions_considered=1540, questions_scored=1531, questions_excluded=9 (empty_evidence=4, unresolved_evidence=5), unresolved_evidence_tokens=5, unresolved_evidence_questions=5, ranking_questions_scored=1536
- Runtime: 2267.42 s
- Host: linux/amd64

## Complete-evidence rules

- Question set: 1,540 non-adversarial questions minus 4 with empty evidence minus 5 with unresolved turn IDs under strict raw evidence matching (split on ';' and whitespace, raw token compared to ingested dia_ids, no zero-pad canonicalization).
- Hit: returned text (whitespace-normalized) must contain every cited evidence turn in full; identical text can satisfy multiple citations; no LLM answerer or judge.
- Cutoffs: `five` = first 5 results; `short` = first 400 tokens; `long` = first 1200 tokens; one `memory_search` per question with `limit: 100`; returned text is the `content` field of each result in rank order.
- Token cutoffs join the returned results with newline separators and take the first N tokens of the joined text.

## Complete evidence — overall

| Cutoff | Hits | Questions | Percentage |
| --- | --- | --- | --- |
| five (first 5 results) | 451 | 1531 | 29.46% |
| short (first 400 tokens) | 676 | 1531 | 44.15% |
| long (first 1200 tokens) | 917 | 1531 | 59.90% |

## Complete evidence — by category

| Category | Name | Questions | five | short | long |
| --- | --- | --- | --- | --- | --- |
| 1 | multi-hop | 279 | 5 (1.79%) | 17 (6.09%) | 49 (17.56%) |
| 2 | temporal | 320 | 121 (37.81%) | 177 (55.31%) | 226 (70.62%) |
| 3 | open-domain | 92 | 11 (11.96%) | 13 (14.13%) | 21 (22.83%) |
| 4 | single-hop | 840 | 314 (37.38%) | 469 (55.83%) | 621 (73.93%) |

## Comparison with external published snapshot

External rows are the **published 2026-12-12 snapshot** from the [AgentMemory LoCoMo article](https://www.agent-memory.dev/research/locomo-retrieval) and [run record](https://www.agent-memory.dev/comparison-runs.json) (revision `b1bf403b4a255fe4e617e3639e28fa17106edd61`, run record sha256 `910b5cf12a143dceca802b1c85fc888006e6441c9047c2f0a316ae1ee0342519`); they are **external figures, not re-run by this harness**. Cutoffs are the same: first 1200 tokens, first 400 tokens, first 5 results, out of 1531 questions. The OpenLore row is from this report.

| System | Source | 1,200 tokens | 400 tokens | 5 results |
| --- | --- | --- | --- | --- |
| OpenLore (this report) | this report (v2 rules) | 917 (59.90%) | 676 (44.15%) | 451 (29.46%) |
| AgentMemory (hybrid) | external published snapshot | 1111 (72.57%) | 917 (59.90%) | 770 (50.29%) |
| Mem0 | external published snapshot | 1081 (70.61%) | 914 (59.70%) | 822 (53.69%) |
| LangGraph | external published snapshot | 1055 (68.91%) | 833 (54.41%) | 671 (43.83%) |
| Supermemory | external published snapshot | 1035 (67.60%) | 850 (55.52%) | 680 (44.42%) |
| Hindsight | external published snapshot | 952 (62.18%) | 555 (36.25%) | 350 (22.86%) |
| their `sqlite` baseline | external published snapshot | 939 (61.33%) | 768 (50.16%) | 655 (42.78%) |

## Ranking metrics (v1-compatible)

_v1-compatible ranking metrics: same 1,536 questions and canonical evidence resolution as v1, computed from the top 10 of the limit-100 memory_search response._

### Overall

| Questions | Recall@1 | Recall@3 | Recall@10 | MRR | nDCG@10 |
| --- | --- | --- | --- | --- | --- |
| 1536 | 0.1347 | 0.2536 | 0.4339 | 0.2405 | 0.2764 |

### By category

| Category | Name | Questions | Recall@1 | Recall@3 | Recall@10 | MRR | nDCG@10 |
| --- | --- | --- | --- | --- | --- | --- | --- |
| 1 | multi-hop | 282 | 0.0178 | 0.0503 | 0.1477 | 0.1134 | 0.0963 |
| 2 | temporal | 321 | 0.1563 | 0.3102 | 0.5558 | 0.2834 | 0.3394 |
| 3 | open-domain | 92 | 0.0707 | 0.1141 | 0.1691 | 0.1278 | 0.1272 |
| 4 | single-hop | 841 | 0.1726 | 0.3155 | 0.5123 | 0.2792 | 0.3290 |

## Latency (`memory_search`)

| Queries | Mean (ms) | p50 (ms) | p95 (ms) |
| --- | --- | --- | --- |
| 1536 | 194.478 | 187.366 | 266.918 |

### Ranking by conversation

| Sample | Questions | Recall@1 | Recall@3 | Recall@10 | MRR | nDCG@10 |
| --- | --- | --- | --- | --- | --- | --- |
| conv-26 | 150 | 0.0833 | 0.1833 | 0.3450 | 0.1597 | 0.1999 |
| conv-30 | 81 | 0.1173 | 0.1708 | 0.4691 | 0.2048 | 0.2614 |
| conv-41 | 152 | 0.0592 | 0.1908 | 0.3871 | 0.1645 | 0.2109 |
| conv-42 | 199 | 0.1462 | 0.2359 | 0.4116 | 0.2374 | 0.2643 |
| conv-43 | 178 | 0.2041 | 0.4134 | 0.5685 | 0.3590 | 0.3965 |
| conv-44 | 123 | 0.1572 | 0.3245 | 0.4720 | 0.2790 | 0.3156 |
| conv-47 | 150 | 0.1611 | 0.3117 | 0.4622 | 0.2884 | 0.3169 |
| conv-48 | 191 | 0.1806 | 0.2784 | 0.4730 | 0.2930 | 0.3195 |
| conv-49 | 156 | 0.1181 | 0.2143 | 0.3991 | 0.2164 | 0.2496 |
| conv-50 | 156 | 0.0897 | 0.1635 | 0.3510 | 0.1634 | 0.2038 |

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
- Ranking metrics keep the v1 definition (Recall@k, MRR, nDCG@10 over top 10) on the v1-compatible 1,536-question set using canonical resolution; in this no-neighbors ablation the `turn_id` tag is omitted at ingest so returned items map to turns only through `memory_read` `tags.dia_id`, never by content.
- The 5 unresolved-evidence questions are still queried with `memory_search` for the ranking section; the 4 empty-evidence questions are never queried.
- Latency is `memory_search` wall time in milliseconds, nearest-rank p50/p95; host and load dependent.
- External comparison figures are the published 2026-12-12 snapshot (not re-run here); see the comparison article for the per-category reading.
- Dataset provenance, metric definitions, comparison article and caveats: [internal/bench/locomo/README.md](../README.md).
