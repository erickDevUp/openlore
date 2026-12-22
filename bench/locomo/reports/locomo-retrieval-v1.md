# OpenLore LoCoMo retrieval-only benchmark

- Generated (UTC): `2026-12-22T03:50:25Z`
- OpenLore version: `openlore dev`
- OpenLore binary sha256: `87e3e13858bc5da7aedab61deb8210eed0e446c0207046d4f4fd91f13fd07a1c`
- Dataset: `locomo10` (snap-research/locomo @ `cbfbc1dba6bc53d00625212a0f22d55ffee7c1fc`) sha256 `79fa87e90f04081343b8c8debecb80a9a6842b76a7aa537dc9fdf651ea698ff4`, 2805274 bytes
- Dataset URL: https://raw.githubusercontent.com/snap-research/locomo/cbfbc1dba6bc53d00625212a0f22d55ffee7c1fc/data/locomo10.json
- Model: `intfloat/multilingual-e5-small` (hybrid default (new bank on fresh DB; no explicit config))
- Retrieval: bank `top_k=10`, `memory_search` `limit=10`
- Excluded categories: 5
- Counts: conversations=10, sessions=272, turns_ingested=5882, questions_total=1986, excluded_category_5=446, questions_considered=1540, questions_scored=1536, questions_excluded=4, unresolved_evidence_tokens=4, unresolved_evidence_questions=4
- Runtime: 1258.82 s
- Host: linux/amd64

## Overall

| Questions | Recall@1 | Recall@3 | Recall@10 | MRR | nDCG@10 |
| --- | --- | --- | --- | --- | --- |
| 1536 | 0.1340 | 0.2606 | 0.4241 | 0.2399 | 0.2737 |

## By category

| Category | Name | Questions | Recall@1 | Recall@3 | Recall@10 | MRR | nDCG@10 |
| --- | --- | --- | --- | --- | --- | --- | --- |
| 1 | multi-hop | 282 | 0.0179 | 0.0490 | 0.1350 | 0.1075 | 0.0888 |
| 2 | temporal | 321 | 0.1578 | 0.3245 | 0.5511 | 0.2890 | 0.3421 |
| 3 | open-domain | 92 | 0.0815 | 0.1033 | 0.1582 | 0.1256 | 0.1218 |
| 4 | single-hop | 841 | 0.1696 | 0.3244 | 0.5016 | 0.2781 | 0.3262 |

## Latency (`memory_search`)

| Queries | Mean (ms) | p50 (ms) | p95 (ms) |
| --- | --- | --- | --- |
| 1536 | 108.652 | 105.651 | 145.336 |

## By conversation

| Sample | Questions | Recall@1 | Recall@3 | Recall@10 | MRR | nDCG@10 |
| --- | --- | --- | --- | --- | --- | --- |
| conv-26 | 150 | 0.0767 | 0.1767 | 0.3500 | 0.1547 | 0.1974 |
| conv-30 | 81 | 0.1111 | 0.1609 | 0.4716 | 0.1955 | 0.2542 |
| conv-41 | 152 | 0.0888 | 0.2007 | 0.3492 | 0.1803 | 0.2130 |
| conv-42 | 199 | 0.1457 | 0.2610 | 0.4222 | 0.2438 | 0.2745 |
| conv-43 | 178 | 0.1929 | 0.3670 | 0.5273 | 0.3269 | 0.3639 |
| conv-44 | 123 | 0.1575 | 0.3058 | 0.4991 | 0.2896 | 0.3270 |
| conv-47 | 150 | 0.1494 | 0.3433 | 0.4322 | 0.2830 | 0.3056 |
| conv-48 | 191 | 0.1878 | 0.3056 | 0.4736 | 0.3034 | 0.3257 |
| conv-49 | 156 | 0.1117 | 0.2405 | 0.4018 | 0.2207 | 0.2548 |
| conv-50 | 156 | 0.0865 | 0.1795 | 0.3226 | 0.1599 | 0.1946 |

## Excluded questions

| Sample | Category | Question | Raw evidence | Reason |
| --- | --- | --- | --- | --- |
| conv-26 | 3 | Would Melanie be considered a member of the LGBTQ community? | [] | evidence is empty |
| conv-26 | 3 | Would Melanie be considered an ally to the transgender community? | [] | evidence is empty |
| conv-50 | 3 | Would Dave prefer working on a Dodge Charger or a Subaru Forester? | [] | evidence is empty |
| conv-50 | 3 | Based on the conversation, did Calvin and Dave have a meeting in Boston between August and November 2023? Answer in yes or no. | [] | evidence is empty |

## Unresolved evidence

| Sample | Category | Question | Token | Reason |
| --- | --- | --- | --- | --- |
| conv-42 | 1 | What things has Nate reccomended to Joanna? | `D10:19` | not found in conversation turns |
| conv-42 | 4 | What is one of Joanna's favorite movies? | `D` | malformed token |
| conv-43 | 1 | What authors has Tim read books from? | `D:11:26` | malformed token |
| conv-47 | 1 | What happened to John's job situation in 2022? | `D4:36` | not found in conversation turns |

## Notes

- Category 5 (adversarial) is excluded from scoring and never queried; the benchmark is retrieval-only (no LLM answerer or judge) and is not LoCoMo QA F1 or vendor "J".
- Recall@k = fraction of expected evidence refs matched within the top k returned turn identities (k = 1, 3, 10).
- MRR = 1 / rank of the first returned item matching any expected ref (0 when none match).
- nDCG@10 = binary gains over top-10 (a returned item gains 1 when it newly matches at least one not-yet-matched expected ref); IDCG covers min(expected refs, 10).
- Returned items map to turns only through `memory_read` `tags.turn_id`, never by content.
- Latency is `memory_search` wall time in milliseconds, nearest-rank p50/p95; host and load dependent.
- Dataset provenance, metric definitions and caveats: [bench/locomo/README.md](../README.md).
